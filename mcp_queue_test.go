package flint_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"

	"github.com/assurrussa/flint"
)

func mcpWorkerFixture(t *testing.T, dir, key string) *mcpProposalFixture {
	t.Helper()
	return queueTestApp(t, dir, key, "", nil, nil)
}

func queueTestApp(t *testing.T, dir, key, dsn string, driver db.Driver, scope flint.OperationScope) *mcpProposalFixture {
	t.Helper()
	ops := flint.BackgroundOperations(flint.OperationsConfig{Connection: "database", Scope: scope})
	f := proposalPanelModules(nil, []flint.Module{ops})
	opts := appearanceAppOptions(t, f.p, bootstrapGuardPrefix)
	if dsn == "" {
		dsn = "sqlite:" + filepath.Join(dir, "queue.sqlite")
	} else {
		opts.Drivers = []db.Driver{driver}
	}
	opts.Env = opts.Env.With(map[string]string{
		"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4", "APP_KEY": key,
		"DATABASE_URL": dsn, "QUEUE_CONNECTION": "database",
	})
	opts.Migrations = append(f.journal.Migrations(), db.Migration{
		Name: "0001_01_01_000002_create_jobs_table", Run: queue.CreateTables,
	})
	opts.Configure = func(c *config.Config, _ *config.Env) {
		c.Filesystems.Disks["local"] = config.LocalDisk{Root: filepath.Join(dir, "disk")}
	}
	f.app = laraveltest.New(t, opts)
	return f
}

func TestMCPQueueRestart(t *testing.T) {
	const root = "FLINT_TEST_MCP_QUEUE_ROOT"
	const workerKeyEnv = "FLINT_TEST_MCP_QUEUE_KEY"
	if dir := os.Getenv(root); dir != "" {
		f := mcpWorkerFixture(t, dir, os.Getenv(workerKeyEnv))
		f.app.Command("queue:work --stop-when-empty --max-jobs=1").AssertSuccessful()
		return
	}
	for _, mode := range []string{"finish", "revoke", "stop", "security"} {
		t.Run(mode, func(t *testing.T) {
			checkQueueRestart(t, mode, root, workerKeyEnv)
		})
	}
}

func checkQueueRestart(t *testing.T, mode, root, workerKeyEnv string) {
	t.Helper()
	dir, key := t.TempDir(), crypt.GenerateKey(crypt.AES256CBC)
	f := mcpWorkerFixture(t, dir, key).bootstrapProposal(t, nil)
	ctx := f.app.Context()
	reader := f.commandReader(t, true)
	var changes []flint.MCPChange
	if err := db.Transaction(ctx, func(tx context.Context) error {
		for i := 1; i <= 250; i++ {
			err := db.Table("history_products").Insert(tx, db.Values{
				"id": i, "name": fmt.Sprintf("old%03d", i),
				"price": 1, "revision": 1, "team": "north", "secret": "",
			})
			if err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 250; i++ {
		changes = append(changes, f.commandChange(t, reader, strconv.Itoa(i), fmt.Sprintf("new%03d", i)))
	}
	p, err := reader.Update(ctx, exportKey, "inventory", changes, true)
	if err != nil || p.Status != "queued" || p.OperationID == "" {
		t.Fatal("not queued", p.Status, err)
	}
	verify := func(status string, done int) {
		t.Helper()
		op, e := f.p.ReadOperation(flint.WithPrincipal(ctx, f.member), p.OperationID)
		if e != nil || op.Status != status || op.Total == nil || *op.Total != 250 || op.Processed != done || op.Rows != done {
			t.Fatal("wrong progress", op, e)
		}
		count, e := db.Table("history_products").WhereEq("revision", 2).Count(ctx)
		if e != nil || count != done {
			t.Fatal("wrong committed count", count, done, e)
		}
		dup, e := db.Table("history_products").WhereGt("revision", 2).Count(ctx)
		if e != nil || dup != 0 {
			t.Fatal("duplicate update", dup, e)
		}
	}
	f.reader = reader
	verify("queued", 0)
	f.status(t, p, "queued")
	run := func() {
		t.Helper()
		binary, e := os.Executable()
		if e != nil {
			t.Fatal(e)
		}
		worker, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(worker, binary, "-test.run=^TestMCPQueueRestart$")
		cmd.Env = append(os.Environ(), root+"="+dir, workerKeyEnv+"="+key)
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("MCP worker failed: %v\n%s", e, out)
		}
	}
	run()
	verify("queued", 100)
	switch mode {
	case "finish":
		run()
		verify("queued", 200)
		run()
		verify("ready", 250)
		f.status(t, p, "applied")
		f.card(t, f.cookie, p, "applied")
	case "revoke":
		f.permissions(t, flint.MCPUse, flint.MCPPropose)
		run()
		verify("failed", 100)
		f.permissions(t, flint.MCPUse, flint.MCPPropose, flint.MCPWrite, flint.MCPBulk)
		f.status(t, p, "failed")
	case "security":
		const rotate = "UPDATE guard_admin_accounts SET security_version = security_version + 1 WHERE id = ?"
		if _, e := db.Exec(ctx, rotate, f.member.Subject); e != nil {
			t.Fatal(e)
		}
		run()
		verify("failed", 100)
		if got, e := reader.ProposalStatus(ctx, p.ProposalID); e == nil || got.Status != "" {
			t.Fatal("released status to expired credential", got, e)
		}
	case "stop":
		f.post(t, f.cookie, "/panel/operations/"+p.OperationID+"/stop", "{}").AssertOK()
		run()
		verify("failed", 100)
		f.status(t, p, "stopped")
		f.card(t, f.cookie, p, "stopped")
	}
}

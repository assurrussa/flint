package e2etest_test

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
	"github.com/assurrussa/flint/mcp"
	"github.com/assurrussa/flint/operations"
)

func mcpWorkerFixture(t *testing.T, dir, key string) *mcpProposalFixture {
	t.Helper()
	return queueTestApp(t, dir, key, "", nil, nil)
}

func queueTestApp(t *testing.T, dir, key, dsn string, driver db.Driver, scope operations.Scope) *mcpProposalFixture {
	t.Helper()
	ops := operations.Module(operations.Config{Connection: "database", Scope: scope})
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
	for _, mode := range []string{"finish", "revoke", "stop", "security", "expired", "mixed"} {
		t.Run(mode, func(t *testing.T) {
			checkQueueRestart(t, mode, root, workerKeyEnv)
		})
	}
}

func (f *mcpProposalFixture) queueInventory(t *testing.T, reader *mcp.Reader, mode string) mcp.Proposal {
	t.Helper()
	ctx := f.app.Context()
	var changes []mcp.Change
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
	if mode == "mixed" {
		changes[129].Values["price"] = "73"
	}
	p, err := reader.Update(ctx, exportKey, "inventory", changes, true)
	if mode == "mixed" {
		if err != nil || p.Status != "pending" || len(p.Changes) != 251 {
			t.Fatal("mixed batch must be reviewed once", p.Status, err)
		}
		if n, e := db.Table("history_products").WhereEq("revision", 2).Count(ctx); e != nil || n != 0 {
			t.Fatal("mixed batch wrote before review", e)
		}
		card := f.card(t, f.cookie, p, "pending")
		f.post(t, f.cookie, card.ApplyURL, card.decision()).AssertOK()
		p, err = reader.Update(ctx, exportKey, "inventory", changes, true)
	}
	if err != nil || p.Status != "queued" || p.OperationID == "" {
		t.Fatal("not queued", p.Status, err)
	}
	return p
}

func (f *mcpProposalFixture) verifyInventoryProgress(t *testing.T, id, status string, done int) {
	t.Helper()
	ctx := f.app.Context()
	op, e := f.p.Operations().Read(flint.WithPrincipal(ctx, f.member), id)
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

func runMCPWorker(t *testing.T, env ...string) {
	t.Helper()
	binary, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	worker, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(worker, binary, "-test.run=^TestMCPQueueRestart$")
	cmd.Env = append(os.Environ(), env...)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("MCP worker failed: %v\n%s", e, out)
	}
}

func checkQueueRestart(t *testing.T, mode, root, workerKeyEnv string) {
	t.Helper()
	dir, key := t.TempDir(), crypt.GenerateKey(crypt.AES256CBC)
	f := mcpWorkerFixture(t, dir, key).bootstrapProposal(t, nil)
	ctx := f.app.Context()
	reader := f.commandReader(t, true)
	p := f.queueInventory(t, reader, mode)
	verify := func(status string, done int) {
		t.Helper()
		f.verifyInventoryProgress(t, p.OperationID, status, done)
	}
	f.reader = reader
	verify("queued", 0)
	f.status(t, p, "queued")
	run := func() {
		t.Helper()
		runMCPWorker(t, root+"="+dir, workerKeyEnv+"="+key)
	}
	run()
	verify("queued", 100)
	switch mode {
	case "expired":
		if _, e := db.Exec(ctx, "UPDATE guard_mcp_keys SET expires_at = 1 WHERE name = ?", "Commands"); e != nil {
			t.Fatal(e)
		}
		run()
		verify("failed", 100)
	case "mixed", "finish":
		if e := db.Table("history_products").Insert(ctx, db.Values{
			"id": 251, "name": "old251", "price": 1, "revision": 1, "team": "north", "secret": "",
		}); e != nil {
			t.Fatal(e)
		}
		run()
		verify("queued", 200)
		run()
		if e := (operations.BackgroundJob{ID: p.OperationID}).Handle(ctx); e != nil {
			t.Fatal("duplicate job delivery", e)
		}
		verify("ready", 250)
		if mode == "mixed" {
			count, e := db.Table("history_products").WhereEq("id", 130).WhereEq("price", 73).Count(ctx)
			if e != nil || count != 1 {
				t.Fatal("missing reviewed change", e)
			}
		}
		if n, e := db.Table("guard_admin_audit").WhereEq("action", "mcp_batch_applied").Count(ctx); e != nil || n != 3 {
			t.Fatal("batch audit count", n, e)
		}
		f.status(t, p, "applied")
		f.card(t, f.cookie, p, "applied")
	case "revoke":
		f.permissions(t, mcp.Use, mcp.Propose)
		run()
		verify("failed", 100)
		f.permissions(t, mcp.Use, mcp.Propose, mcp.Write, mcp.Bulk)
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

package e2etest_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	audit "github.com/assurrussa/laravel-go-audit"
	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/operations"
)

const (
	restartWorker = "FLINT_TEST_EXPORT_WORKER"
	restartRoot   = "FLINT_TEST_EXPORT_ROOT"
	restartKey    = "FLINT_TEST_EXPORT_KEY"
	stagedSignal  = "flint-export-object-staged"
)

func restartObjects(root string) string {
	return filepath.Join(root, "private", "flint-operations", "restart_operations")
}

func restartExportFixture(t *testing.T, root, key, disk string, interrupt bool) historyFixture {
	t.Helper()
	journal := audit.New(audit.Config{Authorize: func(context.Context, audit.Entry) error { return nil }})
	def, opts := reportDefinition(10_000, nil, func(ctx context.Context) error {
		if !interrupt {
			return nil
		}
		// Publication reauthorizes the actor after WriteStream and before commit.
		files, err := os.ReadDir(restartObjects(root))
		if errors.Is(err, os.ErrNotExist) || err == nil && len(files) == 0 {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintln(os.Stdout, stagedSignal); err != nil {
			return err
		}
		<-ctx.Done()
		return ctx.Err()
	})
	opts.AccessScopes, opts.AccessScopeQuery = nil, nil
	opts.Export.Scope(nil).AllowQueue()
	panel := flint.New(flint.Config{
		Journal: journal, Authorize: func(context.Context, flint.Principal) error { return nil },
	}, flint.Dashboard(), flint.CRUD(flint.Model(withOptions(def, opts))), operations.Module(operations.Config{
		Connection: "database", Disk: disk,
	}))
	app := appearanceAppOptions(t, panel, "restart_")
	app.Env = app.Env.With(map[string]string{
		"APP_KEY": key, "DATABASE_URL": "sqlite:" + filepath.Join(root, "jobs.sqlite"), "QUEUE_CONNECTION": "database",
	})
	app.Configure = func(c *config.Config, _ *config.Env) {
		c.Filesystems.Disks["local"] = config.LocalDisk{Root: filepath.Join(root, "private")}
		c.Filesystems.Disks["next"] = config.LocalDisk{Root: filepath.Join(root, "next")}
	}
	app.Migrations = append(journal.Migrations(), db.Migration{Name: "0001_01_01_000002_create_jobs_table", Run: queue.CreateTables})
	return historyFixture{client: laraveltest.New(t, app), panel: panel, journal: journal}
}

func runExportWorker(t *testing.T, root, key, mode string) {
	t.Helper()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "-test.run=^TestBackgroundExportWorkerRestart$")
	cmd.Env = append(os.Environ(), restartRoot+"="+root, restartKey+"="+key, restartWorker+"="+mode, "TMPDIR="+root)
	if mode == "recover" {
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("replacement worker failed: %v\n%s", err, out)
		}
		return
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewScanner(output)
	for lines.Scan() {
		if lines.Text() == stagedSignal {
			killErr := cmd.Process.Kill()
			waitErr := cmd.Wait()
			if killErr != nil || waitErr == nil || ctx.Err() != nil {
				t.Fatalf("expected a forced stop after staging: kill %v, wait %v, context %v", killErr, waitErr, ctx.Err())
			}
			return
		}
		t.Log(lines.Text())
	}
	t.Fatalf("worker exited before staging: %v, %v\n%s", cmd.Wait(), lines.Err(), stderr.String())
}

func TestBackgroundExportWorkerRestart(t *testing.T) {
	t.Parallel()
	if mode := os.Getenv(restartWorker); mode != "" {
		h := restartExportFixture(t, os.Getenv(restartRoot), os.Getenv(restartKey), "local", mode == "interrupt")
		h.client.Command("queue:work --stop-when-empty").AssertSuccessful()
		return
	}
	root, key := t.TempDir(), crypt.GenerateKey(crypt.AES256CBC)
	h := restartExportFixture(t, root, key, "local", false)
	h.client.Command("migrate --force").AssertSuccessful()
	seedReports(t, h.client.Context())
	ctx := h.actor()
	req := operations.QueueExportRequest{
		IdempotencyKey: "restart", Request: operations.ExportRequest{Format: excel.CSV, RecordIDs: []string{"1"}},
	}
	op, err := h.panel.Operations().QueueExport(ctx, exportKey, req)
	if err != nil {
		t.Fatal(err)
	}
	runExportWorker(t, root, key, "interrupt")
	if runtime.GOOS != "windows" {
		if scratch, err := filepath.Glob(filepath.Join(root, "flint-export-*")); err != nil || len(scratch) != 0 {
			t.Fatalf("worker left export scratch files after termination: %v, %v", scratch, err)
		}
	}
	files, err := os.ReadDir(restartObjects(root))
	if err != nil || len(files) != 1 {
		t.Fatalf("expected one unpublished file, got %v: %v", files, err)
	}
	if info, err := os.Stat(filepath.Join(restartObjects(root), files[0].Name(), "data")); err != nil || info.Size() == 0 {
		t.Fatalf("worker did not finish the private PUT: %v", err)
	}
	if _, err := h.panel.Operations().OpenExport(ctx, op.ID); !errors.Is(err, operations.ErrPending) {
		t.Fatalf("released an uncommitted file: %v", err)
	}
	// Move only the operation lease. The original queue reservation stays live.
	if n, err := db.Table("restart_operations").WhereEq("id", op.ID).WhereEq("status", operations.Running).
		Update(ctx, db.Values{"next_at": 0}); err != nil || n != 1 {
		t.Fatalf("missing running lease: %d, %v", n, err)
	}
	if _, err := db.Table("history_products").WhereEq("id", 1).Update(ctx, db.Values{"price": 11}); err != nil {
		t.Fatal(err)
	}
	if err := h.client.Tick("flint.operations"); err != nil {
		t.Fatal(err)
	}
	runExportWorker(t, root, key, "recover")
	result, err := h.panel.Operations().QueueExport(ctx, exportKey, req)
	if err != nil || result.ID != op.ID || result.Attempt != 2 || result.Status != operations.Ready {
		t.Fatalf("expected one recovered operation, got %+v: %v", result, err)
	}
	// A new configuration must still open and clean up the original disk.
	rotated := restartExportFixture(t, root, key, "next", false)
	checkRecoveredExport(t, rotated, result.ID, root, files[0].Name())
}

func checkRecoveredExport(t *testing.T, h historyFixture, id, root, orphan string) {
	t.Helper()
	h.client.Travel(2 * time.Hour)
	if err := h.client.Tick("flint.operations"); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(restartObjects(root))
	if err != nil || len(files) != 1 || files[0].Name() == orphan {
		t.Fatalf("cleanup must keep only the replacement file: %v, %v", files, err)
	}
	file, err := h.panel.Operations().OpenExport(h.actor(), id)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(file)
	if closeErr := file.Close(); err != nil || closeErr != nil || string(body) != "id,name,price\n1,One,11\n" {
		t.Fatalf("recovered result %q: %v, %v", body, err, closeErr)
	}
	log, err := h.journal.List(h.actor(), audit.Filter{Resource: exportKey})
	if err != nil || len(log.Entries) != 1 || log.Entries[0].Kind != "resource.export" || log.Entries[0].Outcome != audit.Success {
		t.Fatalf("expected one successful export event: %+v, %v", log, err)
	}
}

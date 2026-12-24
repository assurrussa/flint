package e2etest_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/internal/commands"
	"github.com/assurrussa/flint/resource"
)

type rbacSample struct {
	ID     int64
	Active bool
}

func TestConcurrencyHelpers(t *testing.T) {
	t.Parallel()
	if got := flint.Revision("rev"); got.RevisionColumn != "rev" || got.Snapshot || got.LastWriteWins {
		t.Fatalf("unexpected Revision helper result: %+v", got)
	}
	if got := flint.SnapshotConcurrency(); !got.Snapshot || got.RevisionColumn != "" || got.LastWriteWins {
		t.Fatalf("unexpected SnapshotConcurrency helper result: %+v", got)
	}
	if got := flint.LastWriteWins(); !got.LastWriteWins || got.RevisionColumn != "" || got.Snapshot {
		t.Fatalf("unexpected LastWriteWins helper result: %+v", got)
	}
}

func TestAuthorizeRBACHelperFailsClosedWithoutPrincipalOrGrant(t *testing.T) {
	t.Parallel()
	check := flint.AuthorizeRBAC[rbacSample]("products",
		flint.DenyOperationWhen(resource.Delete, func(_ context.Context, row rbacSample) bool {
			return row.Active
		}),
	)

	// Missing principal fails closed.
	if err := check(t.Context(), resource.List, nil); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("expected ErrForbidden without principal, got %v", err)
	}
	// Principal without Access decision fails closed.
	ctx := flint.WithPrincipal(t.Context(), flint.Principal{Namespace: "app", Subject: "1"})
	if err := check(ctx, resource.List, nil); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("expected ErrForbidden without RBAC decision, got %v", err)
	}
	// Unknown operation fails closed.
	if err := check(ctx, resource.Operation("unknown"), nil); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("expected ErrForbidden on unknown operation, got %v", err)
	}
}

func TestCLIScaffoldingRunsBeforeClientBundleIsBuilt(t *testing.T) {
	t.Parallel()
	origArgs := os.Args
	t.Cleanup(func() { os.Args = origArgs })
	os.Args = []string{"app", "flint:doctor"}

	panel := flint.New(flint.Config{
		Client:   flint.React,
		ClientFS: fstest.MapFS{}, // Unbuilt dist directory with no flint-manifest.json
		Authorize: func(context.Context, flint.Principal) error {
			return nil
		},
	}, flint.Shell()...)

	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{panel},
	})

	// Scaffolding commands must succeed even before npm run build generates dist/.
	outDir := filepath.Join(t.TempDir(), "panelpages")
	uiDir := filepath.Join(t.TempDir(), "ui")
	client.Command("flint:make:page --auth=host --dir=" + outDir + " --ui-dir=" + uiDir + " --client=react Sales").
		AssertSuccessful()

	// flint:doctor must run and explicitly report client.bundle as FAIL (exit 1).
	res := client.Command("flint:doctor --json").AssertFailed()
	var report commands.DoctorReport
	if err := json.Unmarshal([]byte(res.Stdout), &report); err != nil {
		t.Fatalf("decode doctor JSON: %v\n%s", err, res.Stdout)
	}
	foundFail := false
	for _, chk := range report.Checks {
		if chk.ID == "client.bundle" && chk.Status == "fail" {
			foundFail = true
			break
		}
	}
	if !foundFail {
		t.Fatalf("expected client.bundle fail check in doctor report, got %+v", report.Checks)
	}
}

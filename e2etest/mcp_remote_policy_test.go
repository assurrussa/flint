package e2etest_test

import (
	"errors"
	"sync"
	"testing"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/ext"
	"github.com/assurrussa/flint/mcp"
	"github.com/assurrussa/flint/resource"
)

func remotePolicyReader(t *testing.T) (mcpFixture, *mcp.Reader) {
	t.Helper()
	f, _ := setupMCPTransports(t, "", nil, remoteConfig())
	f.permissions(t, mcp.Use, mcp.Remote, "reports.related")
	_, token := f.remoteIssue(t)
	reader, err := ext.MCP(f.p).OpenRemote(f.app.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	return f, reader
}

// The host policy can change independently of the built-in Access generation.
func TestRemoteMCPPolicyDuringRead(t *testing.T) {
	t.Parallel()
	f, reader := remotePolicyReader(t)
	ctx := f.app.Context()
	deny := func() { f.scope.listErr = flint.ErrAccessDenied }
	f.scope.beforeRow = deny
	if page, err := reader.List(ctx, exportKey, resource.Query{}); !errors.Is(err, flint.ErrAccessDenied) || len(page.Items) != 0 {
		t.Errorf("list released %d rows after policy change, error %v", len(page.Items), err)
	}
	f.scope.listErr, f.scope.beforeRow = nil, deny
	if row, err := reader.Read(ctx, exportKey, "1"); !errors.Is(err, flint.ErrAccessDenied) || row != nil {
		t.Errorf("detail released after policy change, error %v", err)
	}
}

func TestRemoteMCPPolicyBeforeResponse(t *testing.T) {
	for _, method := range []string{"catalog", "list", "read"} {
		t.Run(method, func(t *testing.T) {
			f, reader := remotePolicyReader(t)
			ctx := f.app.Context()
			var err error
			switch method {
			case "catalog":
				_, err = reader.Catalog(ctx)
			case "list":
				_, err = reader.List(ctx, exportKey, resource.Query{})
			case "read":
				_, err = reader.Read(ctx, exportKey, "1")
			}
			if err != nil {
				t.Fatal(err)
			}
			f.scope.listErr = flint.ErrAccessDenied
			if err = reader.CheckRemote(ctx); !errors.Is(err, flint.ErrAccessDenied) {
				t.Fatal("released buffered response after policy change", err)
			}
		})
	}
}

func TestRemoteMCPPolicyExcludesHiddenResources(t *testing.T) {
	t.Parallel()
	f, reader := remotePolicyReader(t)
	ctx := f.app.Context()
	f.scope.listErr = flint.ErrAccessDenied
	if catalog, err := reader.Catalog(ctx); err != nil || len(catalog) != 0 {
		t.Fatal("hidden resource affected catalog", err)
	}
	if err := reader.CheckRemote(ctx); err != nil {
		t.Fatal("hidden resource blocked empty catalog", err)
	}
}

func TestRemoteMCPPolicyConcurrent(t *testing.T) {
	t.Parallel()
	f, reader := remotePolicyReader(t)
	ctx := f.app.Context()
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if _, err := reader.Catalog(ctx); err != nil {
				t.Error(err)
			}
			if err := reader.CheckRemote(ctx); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
}

package laravelmodel_test

import (
	"context"
	"errors"
	"testing"

	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func checkScopedOrderCount(t *testing.T, ctx context.Context) {
	t.Helper()
	for _, strategy := range []string{datagrid.Counted, datagrid.Simple, datagrid.Cursor} {
		t.Run(strategy, func(t *testing.T) {
			def, _ := exportDefinition()
			def.Pagination.Strategy = strategy
			def.Fields = []resource.Field{fields.Text("status", "Status", fields.DisplayUsing(func(exportOrder) string {
				t.Fatal("count formatted a list row")
				return ""
			}))}
			opts := orgExportOptions("org/a")
			opts.Export = nil
			allowed := true
			opts.Authorize = func(_ context.Context, op resource.Operation, row *exportOrder) error {
				if op != resource.List || row != nil {
					t.Fatalf("unexpected count policy check: %s, %+v", op, row)
				}
				if !allowed {
					return resource.ErrForbidden
				}
				return nil
			}
			source, err := laravelmodel.Compile(def, opts)
			if err != nil {
				t.Fatal(err)
			}
			// The first organization has four active rows, one hidden by
			// the host scope and one in the trash. The second has one row.
			for org, want := range map[string]int{"a": 4, "b": 1, "absent": 0} {
				grants := exportGrants{"resource.orders.list": {{Kind: "org", ID: org}}}
				if n, err := source.Count(accesscheck.Bind(ctx, grants)); err != nil || n != want {
					t.Fatalf("count for %s = %d, %v, want %d", org, n, err, want)
				}
			}
			allowed = false
			if _, err := source.Count(ctx); !errors.Is(err, resource.ErrForbidden) {
				t.Fatalf("count ignored the host's list policy: %v", err)
			}
		})
	}
}

package benchmarks_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
)

type orderPlan struct {
	SQL  string `json:"sql"`
	Args []any  `json:"fixtureArgs"`
	Plan string `json:"plan"`
}

// The listener deliberately omits bound values. Supply the fixture constants
// and replay every SELECT before explaining it. No production SQL or logs.
func (c orderCase) plans(t *testing.T, ctx context.Context, queries []db.ExecutedQuery) map[string]orderPlan {
	t.Helper()
	args := append([]any{1, "paid"}, c.extra...)
	plans := make(map[string]orderPlan)
	limit := orderPageSize
	if c.total != 0 {
		plans["count"] = explainOrders(t, ctx, queries[0].SQL, args, []int{c.total}, false)
		queries = queries[1:]
	} else {
		limit++ // The simple and cursor paginators read one extra row.
	}
	page := c.want[:min(len(c.want), limit)]
	ids := make([]int, 0, len(page))
	var sellers []int
	var related []any
	for _, o := range page {
		ids = append(ids, o.ID)
		if !slices.Contains(sellers, o.SellerID) {
			sellers = append(sellers, o.SellerID)
			related = append(related, o.SellerID)
		}
	}
	plans["page"] = explainOrders(t, ctx, queries[0].SQL, args, ids, false)
	plans["sellers"] = explainOrders(t, ctx, queries[1].SQL, related, sellers, true)
	return plans
}

func explainOrders(t *testing.T, ctx context.Context, sql string, args []any, want []int, unordered bool) orderPlan {
	t.Helper()
	if !strings.HasPrefix(sql, "select ") {
		t.Fatalf("expected a list SELECT, got %s", sql)
	}
	got := replayOrderQuery(t, ctx, sql, args)
	if unordered {
		slices.Sort(want)
		slices.Sort(got)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("replay of %s returned %v, expected %v", sql, got, want)
	}
	var plan orderPlan
	conn := db.From(ctx)
	if conn.Dialect() == db.SQLite {
		return plan
	}
	prefix := "EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) "
	if conn.Dialect() == db.MySQL {
		prefix = "EXPLAIN ANALYZE FORMAT=TREE "
	}
	plan.SQL, plan.Args = sql, args
	if err := conn.QueryRowContext(ctx, prefix+sql, args...).Scan(&plan.Plan); err != nil {
		t.Fatal(err)
	}
	return plan
}

func replayOrderQuery(t *testing.T, ctx context.Context, sql string, args []any) []int {
	t.Helper()
	rows, err := db.From(ctx).QueryContext(ctx, sql, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	cols, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	// The first column is either COUNT(*) or the primary key.
	var id int
	dest := make([]any, len(cols))
	dest[0] = &id
	for i := 1; i < len(dest); i++ {
		dest[i] = new(any)
	}
	var ids []int
	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return ids
}

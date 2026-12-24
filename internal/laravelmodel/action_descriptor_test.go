package laravelmodel_test

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type deskTicket struct {
	ID       int64
	Revision int64
	Status   string
}

func (deskTicket) TableName() string { return "desk_tickets" }

type deskPolicy struct {
	denySecond, failLast, unavailable bool
	calls, writes                     int
}

func (p *deskPolicy) authorize(_ context.Context, row deskTicket) error {
	if p.unavailable {
		return errors.Join(resource.ErrForbidden, rbac.ErrUnavailable)
	}
	if row.ID == 4 || p.denySecond && row.ID == 2 {
		return resource.ErrForbidden
	}
	return nil
}

func (p *deskPolicy) compile(t *testing.T) laravelmodel.ActionExecutable {
	t.Helper()
	move := laravelmodel.Action[deskTicket]("move", "Move").
		Authorize(p.authorize).Writes("status").AllowBulk().
		Available(func(_ context.Context, row deskTicket) string {
			if row.Status == "closed" {
				return "Closed"
			}
			return ""
		}).DisabledLabels(map[string]map[string]string{"Closed": {"ru": "Закрыто"}}).
		Handle(func(context.Context, deskTicket) (map[string]any, error) {
			p.calls++
			return map[string]any{"status": "moved"}, nil
		})
	compiled, err := laravelmodel.Compile(resource.Definition[deskTicket]{
		Key: "desk-tickets", Title: "Tickets", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{fields.Text("status", "Status")},
	}, laravelmodel.Options[deskTicket]{
		Scope: func(_ context.Context, q *model.Builder[deskTicket]) *model.Builder[deskTicket] {
			return q.WhereGt("id", 0)
		},
		Authorize:     func(context.Context, resource.Operation, *deskTicket) error { return nil },
		AuthorizeEdit: func(context.Context, deskTicket) error { return resource.ErrForbidden },
		Actions:       []laravelmodel.RecordAction[deskTicket]{move},
		AfterWrite: func(ctx context.Context, _ resource.Operation, row deskTicket) error {
			if !db.InTransaction(ctx) {
				return errors.New("missing transaction")
			}
			p.writes++
			if p.failLast && row.ID == 2 {
				return errInventoryAudit
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return asCap[laravelmodel.ActionExecutable](t, compiled)
}

func TestActionDescriptorDatabases(t *testing.T) {
	resourceDatabases(t, func(t *testing.T, dsn string, driver db.Driver) {
		t.Helper()
		var queries atomic.Int32
		conn, err := db.Open(db.Config{URL: dsn, Listener: func(context.Context, db.ExecutedQuery) { queries.Add(1) }}, driver)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		ctx := conn.Context(t.Context())
		for _, sql := range []string{
			"CREATE TABLE desk_tickets (id BIGINT PRIMARY KEY, revision BIGINT, status VARCHAR(32))",
			"INSERT INTO desk_tickets VALUES (0,1,'open'),(1,1,'open'),(2,1,'open'),(3,1,'closed'),(4,1,'open'),(5,2,'open')",
		} {
			if _, err := db.Exec(ctx, sql); err != nil {
				t.Fatal(err)
			}
		}
		p := &deskPolicy{}
		c := p.compile(t)
		refs := []resource.RevisionedID{{ID: "2", Revision: "1"}, {ID: "1", Revision: "1"}}
		assertDeskTargets(t, ctx, c, &queries, refs)
		assertDeskRollback(t, ctx, c, p, refs)
		assertOverlappingActions(t, ctx, refs)
	})
}

func assertDeskTargets(
	t *testing.T, ctx context.Context, c laravelmodel.ActionExecutable, queries *atomic.Int32, refs []resource.RevisionedID,
) {
	t.Helper()
	page := append([]resource.RevisionedID{}, refs...)
	for i := 0; i < 100; i++ {
		if i != 1 && i != 2 {
			page = append(page, resource.RevisionedID{ID: strconv.Itoa(i), Revision: "1"})
		}
	}
	queries.Store(0)
	d, err := c.DescribeAction(ctx, "move", page)
	if err != nil || d == nil || len(d.Rows) != 4 || !d.Action.Bulk || queries.Load() != 1 {
		t.Fatalf("descriptor %+v, queries %d, err %v", d, queries.Load(), err)
	}
	if d.Rows[0].RevisionedID != refs[0] || d.Rows[1].RevisionedID != refs[1] || d.Rows[2].ID != "3" ||
		d.Rows[2].DisabledLabels["ru"] != "Закрыто" || d.Rows[3].ID != "5" || !d.Rows[3].Stale || d.Rows[3].Revision != "1" {
		t.Fatalf("wrong order, policy or revision: %+v", d.Rows)
	}
	for _, bad := range [][]resource.RevisionedID{
		{refs[0], refs[0]},
		append(page, resource.RevisionedID{ID: "100", Revision: "1"}),
		{{ID: "01", Revision: "1"}},
		{{ID: "1", Revision: "01"}},
		{{ID: "1", Revision: "-1"}},
	} {
		if _, err := c.DescribeAction(ctx, "move", bad); !errors.Is(err, resource.ErrInvalidQuery) {
			t.Fatalf("invalid page: %v", err)
		}
	}
	if empty, err := c.DescribeAction(ctx, "move", nil); err != nil || empty != nil || queries.Load() != 1 {
		t.Fatalf("unexpected read on invalid/empty input: %+v %v", empty, err)
	}
}

func assertOverlappingActions(t *testing.T, ctx context.Context, refs []resource.RevisionedID) {
	t.Helper()
	p := &deskPolicy{}
	c := p.compile(t)
	// Both operators reviewed #2. Only the winner may also change its other row.
	batches := [][]resource.RevisionedID{refs, {refs[0], {ID: "5", Revision: "2"}}}
	var wg sync.WaitGroup
	var results [2]resource.ActionOutcome
	var errs [2]error
	for i, batch := range batches {
		wg.Go(func() {
			results[i], errs[i] = c.ExecuteAction(ctx, laravelmodel.ActionRequest{
				Key: "move", Confirmed: true, Bulk: true, Records: batch,
			})
		})
	}
	wg.Wait()
	winner := 0
	if errs[0] != nil {
		winner = 1
	}
	if _, ok := errors.AsType[*resource.ConflictError](errs[1-winner]); !ok || errs[winner] != nil ||
		results[winner].Changed != 2 || results[1-winner].Changed != 0 || p.calls != 2 || p.writes != 2 {
		t.Fatalf("overlapping actions: %+v %v", results, errs)
	}
	for id, rev := range map[int64]int64{1: 1, 2: 1, 5: 2} {
		want := "open"
		if id == 2 || strconv.FormatInt(id, 10) == batches[winner][1].ID {
			want = "moved"
			rev++
		}
		got, err := model.Query[deskTicket]().Find(ctx, id)
		if err != nil || got.Status != want || got.Revision != rev {
			t.Fatalf("winner %d, stored row %+v, %v", winner, got, err)
		}
	}
}

func TestActionDescriptorPermission(t *testing.T) {
	t.Parallel()
	ctx := accesscheck.Bind(relationDB(t).Context(t.Context()), invoiceDecision{})
	for _, sql := range []string{
		"CREATE TABLE action_invoices (id INTEGER PRIMARY KEY, team TEXT, settled BOOLEAN, revision INTEGER)",
		"INSERT INTO action_invoices VALUES (1, 'first', 0, 1), (2, 'second', 0, 1)",
	} {
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	compiled := asCap[laravelmodel.ActionExecutable](t, invoiceActions(t, nil))
	refs := []resource.RevisionedID{{ID: "1", Revision: "1"}, {ID: "2", Revision: "1"}}
	d, err := compiled.DescribeAction(ctx, "settle", refs)
	if err != nil || d == nil || len(d.Rows) != 1 || d.Rows[0].ID != "1" {
		t.Fatalf("incorrect permission scope: %+v %v", d, err)
	}
	if d, err := compiled.DescribeAction(ctx, "settle", refs[1:]); err != nil || d != nil {
		t.Fatalf("disclosed restricted action: %+v %v", d, err)
	}
}

func assertDeskRollback(
	t *testing.T, ctx context.Context, c laravelmodel.ActionExecutable, p *deskPolicy, refs []resource.RevisionedID,
) {
	t.Helper()
	request := laravelmodel.ActionRequest{Key: "move", Bulk: true, Confirmed: true, Records: refs}
	run := func(want error) {
		t.Helper()
		result, err := c.ExecuteAction(ctx, request)
		if !errors.Is(err, want) || result.Changed != 0 || len(result.Records) != 0 {
			t.Fatalf("partial action: %+v, %v", result, err)
		}
		for _, id := range []int64{1, 2} {
			row, err := model.Query[deskTicket]().Find(ctx, id)
			if err != nil || row.Status != "open" || row.Revision != 1 {
				t.Fatalf("partial write: %+v, %v", row, err)
			}
		}
	}
	p.denySecond = true
	run(resource.ErrForbidden)
	p.denySecond = false
	request.Records = []resource.RevisionedID{refs[1], {ID: "4", Revision: "1"}}
	run(resource.ErrForbidden)
	if p.calls != 0 || p.writes != 0 {
		t.Fatal("rejected selection reached a handler")
	}
	request.Records = refs
	p.failLast = true
	run(errInventoryAudit)
	if p.calls != 2 || p.writes != 2 {
		t.Fatal("last hook did not run")
	}
	p.unavailable = true
	if _, err := c.DescribeAction(ctx, "move", refs); !errors.Is(err, rbac.ErrUnavailable) {
		t.Fatalf("lost access error: %v", err)
	}
}

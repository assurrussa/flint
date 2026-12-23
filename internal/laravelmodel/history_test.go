package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"sync/atomic"
	"testing"

	audit "github.com/assurrussa/laravel-go-audit"
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func journalFixture(t *testing.T, ctx context.Context) (context.Context, *audit.Journal) {
	t.Helper()
	j := audit.New(audit.Config{Prefix: "resource_audit_", Authorize: func(context.Context, audit.Entry) error { return nil }})
	for _, m := range j.Migrations() {
		if err := m.Run(ctx); err != nil {
			t.Fatal(err)
		}
	}
	return laravelmodel.WithJournal(ctx, j, audit.Actor{Namespace: "staff", Subject: "2", Kind: "admin"}, audit.Panel), j
}

func historyEvents(t *testing.T, ctx context.Context, j *audit.Journal, count int) []audit.Entry {
	t.Helper()
	page, err := j.List(ctx, audit.Filter{Snapshots: true})
	if err != nil || len(page.Entries) != count {
		t.Fatalf("want %d events, got %+v, %v", count, page, err)
	}
	return page.Entries
}

func TestHistoryOrdersRepeaterAndActionBatches(t *testing.T) {
	t.Parallel()
	ctx, _, p := basketFixture(t)
	ctx, j := journalFixture(t, ctx)
	def, opts := p.definition()
	opts.History = laravelmodel.History[basket]().Fields("total").Repeaters("lines").TrackActions().
		AuthorizeView(func(context.Context, basket) error { return nil })
	opts.Actions = []laravelmodel.RecordAction[basket]{
		laravelmodel.Action[basket]("rename", "Rename").Writes("name").AllowBulk().
			Authorize(func(context.Context, basket) error { return nil }).
			Handle(func(context.Context, basket) (map[string]any, error) { return map[string]any{"name": "revised"}, nil }),
	}
	compiled, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	input := basketEdit(basketItem("2", "3", "7"), basketItem("1", "1", "2"))
	if _, err = compiled.Update(ctx, "1", input); err != nil {
		t.Fatal(err)
	}
	change := historyEvents(t, ctx, j, 1)[0]
	if change.Before["total"] != "5" || change.After["total"] != "9" || change.After["name"] != nil || change.Revision != "2" {
		t.Fatalf("aggregate history: %+v", change)
	}
	want := []any{
		map[string]any{"id": "2", "position": json.Number("1"), "values": map[string]any{"quantity": "7"}},
		map[string]any{"id": "1", "position": json.Number("2"), "values": map[string]any{"quantity": "2"}},
	}
	if !reflect.DeepEqual(change.After["lines"], want) {
		t.Fatalf("positioned rows: %#v", change.After["lines"])
	}
	req := laravelmodel.ActionRequest{Key: "rename", Confirmed: true, Bulk: true, Records: []resource.RevisionedID{
		{ID: "1", Revision: "2"}, {ID: "2", Revision: "1"},
	}}
	actions := asCap[laravelmodel.ActionExecutable](t, compiled)
	if _, err = actions.ExecuteAction(ctx, req); err != nil {
		t.Fatal(err)
	}
	events := historyEvents(t, ctx, j, 3)
	if events[0].Action != "rename" || events[1].Action != "rename" ||
		events[0].GroupID == "" || events[0].GroupID != events[1].GroupID {
		t.Fatalf("batch events: %+v", events)
	}
	for _, e := range events[:2] {
		if e.HasVersion || e.Before != nil || e.After != nil {
			t.Fatalf("untracked action duplicated unchanged repeater values: %+v", e)
		}
	}
	req.Records[0].Revision = "3"
	req.Records[1].Revision = "2"
	out, err := actions.ExecuteAction(ctx, req)
	if err != nil || out.Changed != 0 {
		t.Fatalf("no-op: %+v, %v", out, err)
	}
	historyEvents(t, ctx, j, 3)
	p.deny = resource.List
	access, err := asCap[laravelmodel.Auditable](t, compiled).HistoryAccess(ctx, "1")
	if err != nil || len(access.Groups) > 0 {
		t.Fatalf("revoked child read: %+v, %v", access, err)
	}
}

func TestHistoryMaskedUpdateKeepsOnlyEvent(t *testing.T) {
	t.Parallel()
	ctx, _, p := basketFixture(t)
	ctx, j := journalFixture(t, ctx)
	def, opts := p.definition()
	opts.History = laravelmodel.History[basket]().Fields("name", "total").Mask("name").Repeaters("lines")
	c, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	cmd := resource.UpdateCommand{Revision: "1", Values: map[string]any{"name": "new private label"}}
	if _, err = c.UpdateRecord(ctx, "1", cmd); err != nil {
		t.Fatal(err)
	}
	e := historyEvents(t, ctx, j, 1)[0]
	if e.Kind != audit.Updated || e.Revision != "2" || e.HasVersion || e.Before != nil || e.After != nil {
		t.Fatalf("masked update: %+v", e)
	}
	if n, err := db.Table("resource_audit_versions").Count(ctx); err != nil || n != 0 {
		t.Fatalf("unexpected snapshots: %d, %v", n, err)
	}
}

func TestHistoryOnlyUsesCommittedResult(t *testing.T) {
	t.Parallel()
	ctx, _, p := basketFixture(t)
	ctx, j := journalFixture(t, ctx)
	def, opts := p.definition()
	opts.History = laravelmodel.History[basket]().Fields("name", "total").Mask("total").
		AuthorizeView(func(context.Context, basket) error { return nil })
	opts.AfterWrite = func(tx context.Context, _ resource.Operation, b basket) error {
		_, err := db.Exec(tx, "UPDATE baskets SET name = 'normalized' WHERE id = ?", b.ID)
		return err
	}
	c, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	command := resource.UpdateCommand{Revision: "1", Values: map[string]any{"name": "candidate"}}
	if _, err = c.UpdateRecord(ctx, "1", command); err != nil {
		t.Fatal(err)
	}
	e := historyEvents(t, ctx, j, 1)[0]
	if e.Before["name"] != "First" || e.After["name"] != "normalized" || e.After["total"] != "***" || e.Before["total"] != "***" {
		t.Fatalf("before/after: %+v", e)
	}
	var conflict *resource.ConflictError
	if _, err = c.UpdateRecord(ctx, "1", command); !errors.As(err, &conflict) {
		t.Fatalf("conflict: %v", err)
	}
	abort := errors.New("outer transaction aborted")
	err = db.Transaction(ctx, func(tx context.Context) error {
		if _, err := c.UpdateRecord(tx, "2", command); err != nil {
			return err
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal(err)
	}
	historyEvents(t, ctx, j, 1)
	if _, err = db.Exec(ctx, "DROP TABLE resource_audit_versions"); err != nil {
		t.Fatal(err)
	}
	if _, err = c.UpdateRecord(ctx, "2", command); err == nil {
		t.Fatal("missing mandatory journal did not abort update")
	}
	b, err := model.Query[basket]().Find(ctx, 2)
	if err != nil || b.Revision != 1 || b.Name != "Second" {
		t.Fatalf("failed journal changed row: %+v, %v", b, err)
	}
	if count, err := db.Table("resource_audit_events").Count(ctx); err != nil || count != 1 {
		t.Fatalf("orphan header: %v, %v", count, err)
	}
}

func TestHistoryRestoreChecksUnderLock(t *testing.T) {
	t.Parallel()
	ctx, _, p := basketFixture(t)
	ctx, j := journalFixture(t, ctx)
	def, opts := p.definition()
	allow := true
	list := true
	opts.Authorize = func(_ context.Context, op resource.Operation, _ *basket) error {
		if op == resource.List && !list {
			return resource.ErrForbidden
		}
		return nil
	}
	opts.History = laravelmodel.History[basket]().Fields("name", "total").
		AuthorizeView(func(context.Context, basket) error { return nil }).
		AllowRestore().AuthorizeRestore(func(context.Context, basket) error {
		if !allow {
			return resource.ErrForbidden
		}
		return nil
	})
	c, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	update := func(ctx context.Context, revision, value string) error {
		_, err := c.Update(ctx, "1", resource.Mutation{Revision: revision, Values: map[string]json.RawMessage{
			"name": json.RawMessage(strconv.Quote(value)),
		}})
		return err
	}
	if err = update(ctx, "1", "A"); err != nil {
		t.Fatal(err)
	}
	event := historyEvents(t, ctx, j, 1)[0]
	if err = update(ctx, "2", "B"); err != nil {
		t.Fatal(err)
	}
	access, err := asCap[laravelmodel.Auditable](t, c).HistoryAccess(ctx, "1")
	if err != nil || !reflect.DeepEqual(access.Restorable, []string{"name"}) || access.Current["name"] != "B" {
		t.Fatalf("history permission: %+v, %v", access, err)
	}
	restore := laravelmodel.WithHistoryRestore(ctx, event.ID, "")
	list = false
	if err = update(restore, "3", "A"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("revoked list access after preview: %v", err)
	}
	list = true
	allow = false
	if err = update(restore, "3", "A"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("revoked restore: %v", err)
	}
	allow = true
	if err = update(restore, "3", "C"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("substituted patch: %v", err)
	}
	if err = update(restore, "3", "A"); err != nil {
		t.Fatal(err)
	}
	e := historyEvents(t, ctx, j, 3)[0]
	if e.Kind != "record.version_restored" || e.Revision != "4" || e.After["name"] != "A" {
		t.Fatalf("restore event: %+v", e)
	}
	if err = c.Delete(ctx, "1", "4"); err != nil {
		t.Fatal(err)
	}
	e = historyEvents(t, ctx, j, 4)[0]
	if e.Kind != audit.Deleted || e.Before["name"] != "A" || e.After != nil {
		t.Fatalf("delete event: %+v", e)
	}
	if _, err = db.Exec(ctx, "INSERT INTO baskets VALUES (1, 'different', 3, 3)"); err != nil {
		t.Fatal(err)
	}
	if err = update(restore, "3", "A"); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("reused ID: %v", err)
	}
}

func TestHistoryRejectsConflictingMasksForOneColumn(t *testing.T) {
	t.Parallel()
	_, _, p := basketFixture(t)
	def, opts := p.definition()
	def.Fields = append(def.Fields, fields.Text("label", "Label", fields.Column("name")))
	for _, key := range []string{"label", "name"} {
		opts.History = laravelmodel.History[basket]().Fields("name", "label").Mask(key)
		if _, err := laravelmodel.Compile(def, opts); err == nil {
			t.Fatalf("accepted a plain alias of masked field %q", key)
		}
	}
	opts.History = laravelmodel.History[basket]().Fields("name", "label").Mask("name", "label")
	if _, err := laravelmodel.Compile(def, opts); err != nil {
		t.Fatalf("matching alias policies: %v", err)
	}
}

func TestHistoryRefusesRawValuesBehindDisplayFormatters(t *testing.T) {
	t.Parallel()
	for _, field := range []resource.Field{
		fields.Text("name", "Name", fields.DisplayUsing(func(initialProduct) string { return "private" })),
		fields.Text("title", "Title"),
		fields.Boolean("flag", "Flag"),
	} {
		def := resource.Definition[initialProduct]{
			Key: "products", Title: "Products", Fields: []resource.Field{field},
			Concurrency: resource.Concurrency{LastWriteWins: true},
		}
		opts := laravelmodel.Options[initialProduct]{
			Scope:     func(_ context.Context, q *model.Builder[initialProduct]) *model.Builder[initialProduct] { return q },
			Authorize: func(context.Context, resource.Operation, *initialProduct) error { return nil },
		}
		if _, err := laravelmodel.Compile(def, opts); err != nil {
			t.Fatal(err)
		}
		opts.History = laravelmodel.History[initialProduct]().Fields(field.Key)
		if _, err := laravelmodel.Compile(def, opts); err == nil {
			t.Errorf("history accepted the raw value behind %q", field.Key)
		}
	}
}

func TestHistoryRepeaterExcludesHiddenAndFormattedValues(t *testing.T) {
	t.Parallel()
	ctx, _, policy := basketFixture(t)
	ctx, j := journalFixture(t, ctx)
	def, opts := policy.definition()
	opts.History = laravelmodel.History[basket]().Fields("name").Repeaters("lines").
		AuthorizeView(func(context.Context, basket) error { return nil })
	opts.Repeaters = []laravelmodel.Group[basket]{policy.lines().Fields(
		fields.Integer("quantity", "Count", fields.Editable(), fields.DisplayUsing(func(basketLine) string { return "private" })),
		fields.Integer("line_revision", "Internal revision", fields.Column("revision"), fields.HideOnDetail()),
	)}
	c, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.UpdateRecord(ctx, "1", resource.UpdateCommand{
		Revision: "1", Values: map[string]any{"name": "Updated"},
	}); err != nil {
		t.Fatal(err)
	}
	event := historyEvents(t, ctx, j, 1)[0]
	want := []any{
		map[string]any{"id": "1", "position": json.Number("1"), "values": map[string]any{}},
		map[string]any{"id": "2", "position": json.Number("2"), "values": map[string]any{}},
	}
	if !reflect.DeepEqual(event.Before["lines"], want) || !reflect.DeepEqual(event.After["lines"], want) {
		t.Errorf("persisted hidden or unformatted fields: %+v", event)
	}
	access, err := asCap[laravelmodel.Auditable](t, c).HistoryAccess(ctx, "1")
	if err != nil || len(access.GroupFields["lines"]) > 0 {
		t.Fatalf("permitted a raw value from an older snapshot: %+v, %v", access.GroupFields, err)
	}
}

func TestHistoryRelationsWriteEventsWithoutVersions(t *testing.T) {
	t.Parallel()
	ctx := articleFixture(t, new(atomic.Int32))
	ctx, j := journalFixture(t, ctx)
	resources := articleResources(t, &editorialAccess{})
	grant := func(context.Context, article, articleTag) error { return nil }
	tab := laravelmodel.Related[article, articleTag]("tags", "tags").AllowAttach(grant).AllowDetach(grant)
	parent, err := laravelmodel.Compile(resource.Definition[article]{
		Key: "articles", Title: "Articles", Fields: []resource.Field{fields.Text("name", "Name")},
	}, laravelmodel.Options[article]{
		Scope:            func(_ context.Context, q *model.Builder[article]) *model.Builder[article] { return q },
		Authorize:        func(context.Context, resource.Operation, *article) error { return nil },
		RelationManagers: []laravelmodel.RelationManager[article]{tab},
		History:          laravelmodel.History[article](),
	})
	if err != nil {
		t.Fatal(err)
	}
	resources["articles"] = parent
	if err = laravelmodel.BindManagers(resources); err != nil {
		t.Fatal(err)
	}
	m := asCap[laravelmodel.ManagerHost](t, parent).Managers()[0]
	if err = m.Attach(ctx, "1", []string{"A", "B"}); err != nil {
		t.Fatal(err)
	}
	if err = m.Detach(ctx, "1", "A"); err != nil {
		t.Fatal(err)
	}
	events := historyEvents(t, ctx, j, 3)
	if events[0].Kind != "relation.detached" || events[0].Metadata["target_id"] != "A" || events[0].Action != "tags" ||
		events[0].HasVersion || events[1].Kind != "relation.attached" ||
		events[1].GroupID == "" || events[1].GroupID != events[2].GroupID {
		t.Fatalf("links: %+v", events)
	}
}

func TestHistoryCreateTrashRestoreAndScopeMove(t *testing.T) {
	resourceDatabases(t, checkHistoryTransitions)
}

func checkHistoryTransitions(t *testing.T, dsn string, driver db.Driver) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": dsn,
	}))
	ctx, j := journalFixture(t, client.Context())
	if err := schema.Create(ctx, "trash_fixtures", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("team_id")
		table.String("name")
		table.BigInteger("revision")
		table.SoftDeletes()
	}); err != nil {
		t.Fatal(err)
	}
	def := resource.Definition[trashFixture]{
		Key: "items", Title: "Items", SoftDelete: true, Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Text("name", "Name", fields.Editable()),
			fields.Integer("team", "Team", fields.Column("team_id"), fields.Editable()),
		},
	}
	opts := laravelmodel.Options[trashFixture]{
		Scope:     func(_ context.Context, q *model.Builder[trashFixture]) *model.Builder[trashFixture] { return q },
		Authorize: func(context.Context, resource.Operation, *trashFixture) error { return nil },
		History: laravelmodel.History[trashFixture]().Fields("name").
			Scope(func(_ context.Context, t trashFixture) (string, error) {
				return "team/" + strconv.FormatInt(t.TeamID, 10), nil
			}).
			AuthorizeView(func(context.Context, trashFixture) error { return nil }),
	}
	c, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	record, err := c.Create(ctx, resource.Mutation{Values: map[string]json.RawMessage{
		"name": json.RawMessage(`"old"`), "team": json.RawMessage("1"),
	}})
	if err != nil {
		t.Fatal(err)
	}
	change := resource.UpdateCommand{Revision: "1", Values: map[string]any{"team": int64(2), "name": "new"}}
	if _, err = c.UpdateRecord(ctx, record.ID, change); err != nil {
		t.Fatal(err)
	}
	if err = c.Delete(ctx, record.ID, "2"); err != nil {
		t.Fatal(err)
	}
	if _, err = asCap[laravelmodel.Auditable](t, c).HistoryAccess(ctx, record.ID); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("trash visible: %v", err)
	}
	if err = c.Restore(ctx, record.ID, "3"); err != nil {
		t.Fatal(err)
	}
	events := historyEvents(t, ctx, j, 4)
	if !events[0].HasVersion || !events[1].HasVersion {
		t.Fatalf("trash and restore must preserve snapshots: %+v", events)
	}
	if events[0].Kind != "record.restored" || events[1].Kind != "record.trashed" || events[2].Before != nil ||
		events[2].Scope != "team/2" || events[2].After["name"] != "new" ||
		events[3].Kind != audit.Created || events[3].Scope != "team/1" {
		t.Fatalf("lifecycle: %+v", events)
	}
}

func TestHistoryLogViewIsExplicitAndSeparateFromReadingHistory(t *testing.T) {
	t.Parallel()
	ctx, _, p := basketFixture(t)
	def, opts := p.definition()
	opts.History = laravelmodel.History[basket]().Fields("name").TrackViews()
	c, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.UpdateRecord(ctx, "1", resource.UpdateCommand{Revision: "1", Values: map[string]any{"name": "new"}}); err != nil {
		t.Fatal(err)
	}
	aud := asCap[laravelmodel.Auditable](t, c)
	if err := aud.LogView(ctx, "1"); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("disabled journal: %v", err)
	}
	ctx, j := journalFixture(t, ctx)
	record, err := c.FocusedRecord(ctx, "1")
	if err != nil || record.CanViewHistory {
		t.Fatalf("view event gave permission to read history: %v, %v", record, err)
	}
	historyEvents(t, ctx, j, 0)
	if err := aud.LogView(ctx, "3"); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("missing row: %v", err)
	}
	if err := aud.LogView(ctx, "1"); err != nil {
		t.Fatal(err)
	}
	event := historyEvents(t, ctx, j, 1)[0]
	if event.Kind != "record.viewed" || event.HasVersion || event.Revision != "2" {
		t.Fatalf("view: %+v", event)
	}
}

func TestHistoryRepeaterRechecksMembership(t *testing.T) {
	t.Parallel()
	ctx, _, p := basketFixture(t)
	ctx, _ = journalFixture(t, ctx)
	def, opts := p.definition()
	opts.History = laravelmodel.History[basket]().Repeaters("lines").
		AuthorizeView(func(context.Context, basket) error { return nil })
	c, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	edit := basketEdit(basketItem("1", "1", "2"))
	edit.Removed = map[string][]resource.RevisionedID{"lines": {{ID: "2", Revision: "3"}}}
	if _, err = c.Update(ctx, "1", edit); err != nil {
		t.Fatal(err)
	}
	access, err := asCap[laravelmodel.Auditable](t, c).HistoryAccess(ctx, "1")
	if err != nil || !access.CanReadRow(ctx, "lines", "1") || access.CanReadRow(ctx, "lines", "2") {
		t.Fatalf("showed an unverified old row: %+v, %v", access, err)
	}
	opts.History.AuthorizeArchivedRow(func(_ context.Context, parent basket, group, id string) error {
		if parent.ID == 1 && group == "lines" && id == "2" {
			return nil
		}
		return resource.ErrForbidden
	})
	c, err = laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	aud := asCap[laravelmodel.Auditable](t, c)
	access, err = aud.HistoryAccess(ctx, "1")
	if err != nil || !access.CanReadRow(ctx, "lines", "2") || access.CanReadRow(ctx, "lines", "3") {
		t.Fatalf("archive policy: %+v, %v", access, err)
	}
	p.deny = resource.List
	access, err = aud.HistoryAccess(ctx, "1")
	if err != nil || access.CanReadRow(ctx, "lines", "1") || access.CanReadRow(ctx, "lines", "2") {
		t.Fatalf("archive policy bypassed a revoked collection: %+v, %v", access, err)
	}
}

func TestHistoryRefusesUnknownAndUnavailableFields(t *testing.T) {
	t.Parallel()
	_, _, p := basketFixture(t)
	def, opts := p.definition()
	def.Fields[0].HideOnDetail = true
	for _, h := range []*laravelmodel.HistoryOptions[basket]{
		laravelmodel.History[basket]().Fields("name"),
		laravelmodel.History[basket]().Fields("missing"),
		laravelmodel.History[basket]().Fields("total", "total"),
		laravelmodel.History[basket]().Mask("total"),
		laravelmodel.History[basket]().Repeaters("missing"),
		laravelmodel.History[basket]().AllowRestore(),
	} {
		opts.History = h
		if _, err := laravelmodel.Compile(def, opts); err == nil {
			t.Fatalf("accepted invalid history: %+v", h)
		}
	}
}

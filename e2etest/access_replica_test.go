package e2etest_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	audit "github.com/assurrussa/laravel-go-audit"
	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

// The test controls delivery separately from publication. Each cache still
// runs its own subscription, loader, timer and immutable decision lifecycle.
type replicaBus struct {
	published atomic.Uint64
	incoming  chan uint64
	offline   chan struct{}
}

func (bus *replicaBus) Publish(_ context.Context, generation uint64) error {
	select {
	case <-bus.offline:
		return errors.New("test publisher disconnected")
	default:
		bus.published.Store(generation)
		return nil
	}
}

func (bus *replicaBus) Run(ctx context.Context, subscribed func(), changed func(uint64)) error {
	select {
	case <-bus.offline:
		return errors.New("test subscription unavailable")
	default:
		subscribed()
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-bus.offline:
			return errors.New("test subscription disconnected")
		case generation := <-bus.incoming:
			changed(generation)
		}
	}
}

func startAccessReplica(t *testing.T, root, key string, bus *replicaBus) (*queuedImportFixture, *db.DB) {
	t.Helper()
	catalog, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(root, "catalog.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = catalog.Close() })
	journal := audit.New(audit.Config{Authorize: func(context.Context, audit.Entry) error { return nil }})
	def := flint.Resource[historyProduct]{
		Key: applyKey, Title: "Catalog", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Editable(), fields.Required()),
			fields.Integer("price", "Price", fields.Editable()),
		},
	}
	opts := flint.ModelOptions[historyProduct]{
		Connection: catalog,
		Scope: func(_ context.Context, q *model.Builder[historyProduct]) *model.Builder[historyProduct] {
			return q.On(catalog.Writer())
		},
		Authorize: func(context.Context, resource.Operation, *historyProduct) error { return nil },
		History:   flint.History[historyProduct]().Fields("name", "price").TrackActions(),
		Export:    flint.Export[historyProduct]().Fields("name", "price").Formats(excel.CSV).AllowQueue(),
		Import: flint.Import[historyProduct]().Fields("name", "price").MatchBy("name").Unique("name").
			AllowCreate().AllowUpdate().AllowApply().AllowQueue(),
	}
	p := flint.New(flint.Config{
		Journal: journal,
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) {
			return flint.Principal{Namespace: "staff", Subject: "staff"}, true, nil
		},
	}, flint.Access(flint.AccessConfig{
		Bus: bus, RefreshInterval: time.Hour, VerifyBootstrapTarget: bootstrapStaff("manager"),
		Policies: &flint.AccessPolicies{Admission: bootstrapStaffAdmission("manager")},
	}), flint.Dashboard(), flint.CRUD(flint.Model(def.WithOptions(opts))),
		flint.BackgroundOperations(flint.OperationsConfig{Connection: "database"}))
	app := appearanceAppOptions(t, p, "replica_")
	app.Env = app.Env.With(map[string]string{
		"APP_KEY": key, "DATABASE_URL": "sqlite:" + filepath.Join(root, "panel.sqlite"), "QUEUE_CONNECTION": "database",
	})
	app.Configure = func(c *config.Config, _ *config.Env) {
		c.Filesystems.Disks["local"] = config.LocalDisk{Root: filepath.Join(root, "private")}
	}
	app.Migrations = append(journal.Migrations(), db.Migration{Name: "2026_12_01_120000_queue_tables", Run: queue.CreateTables})
	client := laraveltest.New(t, app).FreezeSecond()
	client.Travel(time.Minute)
	client.Command("migrate --force").AssertSuccessful()
	if err := p.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Access().Stop)
	waitForAccess(t, p)
	return &queuedImportFixture{historyFixture: historyFixture{client: client, panel: p, journal: journal}}, catalog
}

type accessReplicas struct {
	a, b    *queuedImportFixture
	catalog *db.DB
	replace func(...string) uint64
	receive func()
}

func newAccessReplicas(t *testing.T, permissions ...string) accessReplicas {
	t.Helper()
	root, key := t.TempDir(), crypt.GenerateKey(crypt.AES256CBC)
	sender := &replicaBus{}
	a, catalog := startAccessReplica(t, root, key, sender)
	business := catalog.Context(a.actor())
	migrations := append(a.journal.Migrations(), flint.ImportMigrations("replica_")...)
	migrator := db.Migrator{DB: catalog, Migrations: migrations}
	if _, err := migrator.Migrate(business); err != nil {
		t.Fatal(err)
	}
	seedQueuedProducts(t, business)
	a.client.Command("flint:admin:access:bootstrap staff manager").AssertSuccessful()
	manager := flint.WithPrincipal(a.client.Context(), flint.Principal{Namespace: "staff", Subject: "manager"})
	operator := flint.Principal{Namespace: "staff", Subject: "staff"}
	role := flint.AccessRole{ID: "operator", Name: "Operator", Permissions: permissions}
	generation := uint64(1)
	change := func(in flint.AccessChange) {
		t.Helper()
		in.ExpectedGeneration = generation
		next, err := a.panel.Access().Change(manager, in)
		if err != nil || next != generation+1 || sender.published.Load() != next {
			t.Fatalf("%s: generation %d, published %d, error %v", in.Operation, next, sender.published.Load(), err)
		}
		generation = next
	}
	change(flint.AccessChange{Operation: flint.AccessAddMember, Principal: operator})
	change(flint.AccessChange{Operation: flint.AccessCreateRole, Role: role})
	change(flint.AccessChange{Operation: flint.AccessAssignRole, Assignment: flint.AccessAssignment{
		Principal: operator, RoleID: role.ID,
	}})
	waitAccessGeneration(t, a.panel, generation)
	receiver := &replicaBus{incoming: make(chan uint64, 1)}
	b, _ := startAccessReplica(t, root, key, receiver)
	return accessReplicas{
		a: a, b: b, catalog: catalog,
		replace: func(permissions ...string) uint64 {
			t.Helper()
			role.Permissions = permissions
			change(flint.AccessChange{Operation: flint.AccessPutRole, Role: role})
			waitAccessGeneration(t, a.panel, generation)
			return generation
		},
		receive: func() {
			t.Helper()
			receiver.incoming <- sender.published.Load()
			waitAccessGeneration(t, b.panel, generation)
		},
	}
}

func TestAccessReplicaRevocation(t *testing.T) {
	t.Parallel()
	list, create := flint.ResourcePermission(applyKey, resource.List), flint.ResourcePermission(applyKey, resource.Create)
	edit, upload := flint.ResourcePermission(applyKey, resource.Update), flint.ResourcePermission(applyKey, resource.Import)
	pair := newAccessReplicas(t, list, create, edit, upload)
	a, b := pair.a, pair.b
	business := pair.catalog.Context(a.actor())
	generation := a.panel.Access().Status().Generation
	for _, replica := range []*queuedImportFixture{a, b} {
		replica.client.Get("/admin/catalog").AssertOK().AssertSee("importPreviewUrl").
			AssertProp("rows.0.editUrl", "/admin/catalog/1/edit")
		if status := replica.panel.Access().Status(); status.Generation != generation || !status.BusConnected {
			t.Fatalf("cold replica: %+v", status)
		}
	}
	apply := b.submit(t, b.preview(t))
	generation = pair.replace(list, create, edit)
	a.client.Get("/admin/catalog").AssertOK().AssertPropMissing("importPreviewUrl")
	if err := b.panel.Access().Check(b.actor(), upload); err != nil {
		t.Fatalf("replica B should still see its previous snapshot: %v", err)
	}
	// The worker needs an authoritative decision even before B gets the signal.
	op := b.run(t, apply, flint.OperationFailed)
	if op.Code != "forbidden" || op.Attempt != 1 || op.Processed != 0 || op.Rows != 0 {
		t.Fatalf("worker did not reject the revoked import: %+v", op)
	}
	if got := b.panel.Access().Status().Generation; got != generation-1 {
		t.Fatalf("B switched snapshots during the worker decision: %d", got)
	}
	pair.receive()
	b.client.Get("/admin/catalog").AssertOK().AssertPropMissing("importPreviewUrl").
		AssertProp("rows.0.editUrl", "/admin/catalog/1/edit")
	b.client.Post("/admin/catalog/import/preview", nil).AssertForbidden()
	pair.replace(list, create)
	pair.receive()
	for _, replica := range []*queuedImportFixture{a, b} {
		replica.client.Get("/admin/catalog").AssertOK().AssertPropMissing("rows.0.editUrl")
		replica.client.Get("/admin/catalog/1/edit").AssertForbidden()
		command := resource.UpdateCommand{Revision: "1", Values: map[string]any{"name": "Rejected"}}
		if _, err := replica.panel.Records().Update(replica.actor(), applyKey, "1", command); !errors.Is(err, resource.ErrForbidden) {
			t.Fatalf("update after revoke: %v", err)
		}
	}
	rows, err := model.Query[historyProduct]().OrderBy("id").Get(business)
	if err != nil || len(rows) != 3 || rows[0].Name != "One" || rows[0].Revision != 1 || rows[0].Price != 10 {
		t.Fatalf("business rows changed: %+v, %v", rows, err)
	}
	for _, table := range []string{"audit_events", "audit_versions", "replica_import_results"} {
		assertConnectionCount(t, business, table, 0)
	}
}

func TestAccessReplicaExportRevocation(t *testing.T) {
	t.Parallel()
	list := flint.ResourcePermission(applyKey, resource.List)
	download := flint.ResourcePermission(applyKey, resource.Export)
	pair := newAccessReplicas(t, list, download)
	b := pair.b
	page := b.client.Get("/admin/catalog").AssertOK()
	path := page.Prop[string]("exportQueueUrl")
	submission := url.Values{
		"format": {"csv"}, "mode": {"selected"}, "ids": {`["1"]`},
		"exportContext": {page.Prop[string]("exportContext")},
	}
	queueExport := func(key string) string {
		t.Helper()
		return b.client.WithHeader("Idempotency-Key", key).Post(path, submission).
			AssertStatus(http.StatusAccepted).AssertJSONPath("status", flint.OperationQueued).JSON[flint.Operation]().ID
	}
	ready := queueExport("ready")
	b.run(t, ready, flint.OperationReady)
	file := "/admin/operations/" + ready + "/download"
	b.client.Get(file).AssertOK().AssertSee("One")
	pending := queueExport("pending")

	// A committed the change but the page and the snapshot on B are both old.
	generation := pair.replace(list)
	pair.a.client.Get("/admin/catalog").AssertOK().AssertPropMissing("exportQueueUrl")
	if err := b.panel.Access().Check(b.actor(), download); err != nil {
		t.Fatalf("need a stale replica for this test: %v", err)
	}
	b.client.WithHeader("Idempotency-Key", "open-page").Post(path, submission).AssertForbidden()
	b.client.GetJSON(file).AssertForbidden().AssertHeaderMissing("Content-Disposition")
	op := b.run(t, pending, flint.OperationFailed)
	if op.Code != "forbidden" || op.Attempt != 1 || op.Processed != 0 || op.Rows != 0 {
		t.Fatalf("revoked export: %+v", op)
	}
	if got := b.panel.Access().Status().Generation; got != generation-1 {
		t.Fatalf("B received a new snapshot before the notification: %d", got)
	}
	pair.receive()
	b.client.Get("/admin/catalog").AssertOK().AssertPropMissing("exportQueueUrl").AssertPropMissing("exportUrl")
	b.client.GetJSON(file).AssertForbidden().AssertHeaderMissing("Content-Disposition")
}

var errReplicaOffline = errors.New("private directory error")

type replicaSource struct {
	current atomic.Pointer[flint.AccessSnapshot]
}

func (source *replicaSource) Load(context.Context) (flint.AccessSnapshot, error) {
	if snapshot := source.current.Load(); snapshot != nil {
		return *snapshot, nil
	}
	return flint.AccessSnapshot{}, errReplicaOffline
}

func awaitReplicaStatus(t *testing.T, p *flint.Panel, ready func(flint.AccessStatus) bool) flint.AccessStatus {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		status := p.Access().Status()
		if ready(status) {
			return status
		}
		select {
		case <-ctx.Done():
			t.Fatalf("replica did not reach expected status: %+v", status)
		case <-ticker.C:
		}
	}
}

func TestAccessReplicaOutage(t *testing.T) {
	t.Run("default", func(t *testing.T) { checkReplicaOutage(t, 0) })
	t.Run("bounded", func(t *testing.T) { checkReplicaOutage(t, time.Second) })
}

func checkReplicaOutage(t *testing.T, maxAge time.Duration) {
	t.Helper()
	const edit = "reports.edit"
	viewer := flint.Principal{Namespace: panel.AdminNamespace, Subject: "1"}
	source := &replicaSource{}
	store := func(generation uint64, permissions ...string) {
		source.current.Store(&flint.AccessSnapshot{
			Generation: generation, Members: []flint.Principal{viewer},
			Roles:       []flint.AccessRole{{ID: "editor", Name: "Editor", Permissions: permissions}},
			Assignments: []flint.AccessAssignment{{Principal: viewer, RoleID: "editor"}},
		})
	}
	store(1, flint.AccessManage, edit)
	bus := &replicaBus{offline: make(chan struct{})}
	p := flint.New(flint.Config{}, flint.IndependentAuth(), flint.Access(flint.AccessConfig{
		Source: source, Bus: bus, RefreshInterval: 25 * time.Millisecond, MaxAge: maxAge, Permissions: []string{edit},
	}), flint.Module{ID: "reports", Routes: []flint.Route{{
		Method: http.MethodGet, Path: "/reports/edit", Permission: edit,
		Handler: func(*web.Request) *web.Response { return web.NoContent() },
	}}})
	app := startPolicyBrowser(t, appearanceAppOptions(t, p, policyPrefix), false)
	if err := p.Access().Start(app.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Access().Stop)
	waitForAccess(t, p)
	ctx := flint.WithPrincipal(app.Context(), viewer)
	client := app.Client.WithoutRedirects()
	login := policyLogin(t, client, recoveryLogin, false).AssertRedirect("/admin")
	cookie := flintWireCookie(t, login)
	check := func(path string, status int) {
		t.Helper()
		response := sendAdminCookieRequest(t, client, http.MethodGet, path, nil, cookie).AssertStatus(status)
		if status == http.StatusServiceUnavailable {
			response.AssertDontSee(errReplicaOffline.Error())
		}
		if status == http.StatusOK && response.Request.Session().ID() != login.Request.Session().ID() {
			t.Fatal("the session changed during recovery")
		}
	}
	check("/admin", http.StatusOK)
	check("/admin/reports/edit", http.StatusNoContent)
	// A dropped broadcast must be recovered by polling, without a new login.
	close(bus.offline)
	awaitReplicaStatus(t, p, func(s flint.AccessStatus) bool { return !s.BusConnected && s.BusLastError != "" })
	store(2, flint.AccessManage)
	waitAccessGeneration(t, p, 2)
	check("/admin/reports/edit", http.StatusForbidden)
	check("/admin", http.StatusOK)

	// Fail just the permission directory. Sessions and the application DB stay up.
	source.current.Store(nil)
	last := awaitReplicaStatus(t, p, func(s flint.AccessStatus) bool { return s.LastError != "" })
	if !last.Available || last.Generation != 2 || !p.Access().Ready() || last.LastError == errReplicaOffline.Error() {
		t.Fatalf("unexpected warm snapshot after load failure: %+v", last)
	}
	check("/admin", http.StatusOK)
	check("/admin/access", http.StatusServiceUnavailable)
	if _, err := p.Access().Read(ctx); !errors.Is(err, flint.ErrAccessUnavailable) || !errors.Is(err, errReplicaOffline) {
		t.Fatalf("authoritative management read: %v", err)
	}
	if maxAge > 0 {
		expired := awaitReplicaStatus(t, p, func(s flint.AccessStatus) bool { return !s.Available })
		if expired.Age < maxAge || !expired.ObservedAt.Equal(last.ObservedAt) || p.Access().Ready() {
			t.Fatalf("wrong expiry: %+v", expired)
		}
		check("/admin", http.StatusServiceUnavailable)
		check("/admin/reports/edit", http.StatusServiceUnavailable)
		if err := p.Access().Check(ctx, edit); !errors.Is(err, flint.ErrAccessUnavailable) || errors.Is(err, resource.ErrForbidden) {
			t.Fatalf("expired permission lookup: %v", err)
		}
	} else {
		check("/admin/reports/edit", http.StatusForbidden)
	}
	store(3, flint.AccessManage, edit)
	waitAccessGeneration(t, p, 3)
	if status := p.Access().Status(); !p.Access().Ready() || status.LastError != "" || status.BusConnected {
		t.Fatalf("source failed to recover independently of the bus: %+v", status)
	}
	check("/admin", http.StatusOK)
	check("/admin/reports/edit", http.StatusNoContent)
}

package flint_test

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type ledgerAccount struct {
	ID       int64  `db:"id,pk"`
	Title    string `db:"title"`
	State    string `db:"state"`
	Revision int64  `db:"revision"`
}

func (ledgerAccount) TableName() string { return "ledger_accounts" }

type multiDBHistorySource struct {
	entries []flint.ExternalHistoryEntry
}

func (s multiDBHistorySource) List(_ context.Context, q flint.HistoryQuery) (flint.ExternalHistoryPage, error) {
	if q.Cursor == "page-2" {
		return flint.ExternalHistoryPage{Entries: s.entries[1:]}, nil
	}
	return flint.ExternalHistoryPage{Entries: s.entries[:1], Next: "page-2"}, nil
}

func (s multiDBHistorySource) Find(_ context.Context, _, _, versionID string) (flint.ExternalHistoryEntry, error) {
	for _, e := range s.entries {
		if e.ID == versionID {
			return e, nil
		}
	}
	return flint.ExternalHistoryEntry{}, resource.ErrNotFound
}

func TestExternalHistoryWithSeparateConnectionAndNoJournal(t *testing.T) {
	tmp := t.TempDir()
	ledgerDB, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(tmp, "ledger.sqlite")}, sqlite.Driver)
	if err != nil {
		t.Fatalf("open ledger db: %v", err)
	}
	t.Cleanup(func() { _ = ledgerDB.Close() })
	ledgerCtx := ledgerDB.Context(t.Context())

	if _, err := db.Exec(ledgerCtx, `CREATE TABLE ledger_accounts (
		id INTEGER PRIMARY KEY,
		title TEXT NOT NULL,
		state TEXT NOT NULL,
		revision INTEGER NOT NULL DEFAULT 1
	)`); err != nil {
		t.Fatalf("create ledger table: %v", err)
	}
	const seedSQL = `INSERT INTO ledger_accounts (id, title, state, revision) VALUES (1, 'Treasury', 'closed', 2)`
	if _, err := db.Exec(ledgerCtx, seedSQL); err != nil {
		t.Fatalf("seed ledger: %v", err)
	}

	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	src := multiDBHistorySource{
		entries: []flint.ExternalHistoryEntry{
			{
				ID:               "ext-2",
				Kind:             "record.updated",
				Actor:            "ledger/bot",
				Source:           "api",
				Outcome:          "success",
				Revision:         "2",
				CreatedAt:        now,
				Before:           map[string]any{"state": "open", "secret": "hidden"},
				After:            map[string]any{"state": "closed", "secret": "hidden2"},
				CompleteSnapshot: false,
			},
			{
				ID:               "ext-1",
				Kind:             "record.created",
				Actor:            "ledger/bot",
				Source:           "api",
				Outcome:          "success",
				Revision:         "1",
				CreatedAt:        now.Add(-time.Hour),
				After:            map[string]any{"title": "Treasury", "state": "open"},
				CompleteSnapshot: true,
			},
		},
	}

	// Config.Journal is intentionally nil; Options.Connection points to ledgerDB!
	panel := flint.New(flint.Config{
		BasePath: "/office",
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) {
			return flint.Principal{Namespace: "staff", Subject: "1"}, true, nil
		},
		Authorize: func(context.Context, flint.Principal) error { return nil },
	}, flint.CRUD(), flint.Module{
		ID: "test.external_history",
		Resources: []flint.Registration{
			flint.Model(flint.Resource[ledgerAccount]{
				Key:         "ledger-accounts",
				Title:       "Ledger accounts",
				Concurrency: flint.Concurrency{RevisionColumn: "revision"},
				Fields: []flint.Field{
					fields.Text("title", "Title", fields.Editable()),
					fields.Text("state", "State", fields.Editable()),
				},
			}, flint.ModelOptions[ledgerAccount]{
				Connection: ledgerDB,
				Scope: func(_ context.Context, q *model.Builder[ledgerAccount]) *model.Builder[ledgerAccount] {
					return q.On(ledgerDB).WhereGt("id", int64(0))
				},
				Authorize: func(context.Context, resource.Operation, *ledgerAccount) error { return nil },
				History: flint.History[ledgerAccount]().
					Fields("title", "state").
					AuthorizeView(func(context.Context, ledgerAccount) error { return nil }).
					AllowRestore().
					AuthorizeRestore(func(context.Context, ledgerAccount) error { return nil }).
					ExternalSource(src),
			}),
		},
	})

	app := laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{panel},
	}, laraveltest.Env(map[string]string{
		"APP_KEY":        crypt.GenerateKey(crypt.AES256CBC),
		"DATABASE_URL":   "sqlite:" + filepath.Join(tmp, "panel.sqlite"),
		"SESSION_DRIVER": "memory",
	}))

	// 1. Index page works and advertises historyUrl even with Config.Journal == nil.
	app.Get("/office/ledger-accounts").AssertOK()

	// 2. GET /history returns page 1 with opaque next cursor, allowlisted changes, and compareUrl + restoreUrl.
	resp := app.GetJSON("/office/ledger-accounts/1/history").AssertOK()
	var page flint.HistoryPage
	if err := json.Unmarshal([]byte(resp.Body), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Entries) != 1 || page.Entries[0].ID != "ext-2" || page.Next != "page-2" ||
		page.CompareURL == "" || page.RestoreURL == "" {
		t.Fatalf("unexpected page 1: %+v", page)
	}
	if len(page.Entries[0].Changes) != 1 || page.Entries[0].Changes[0].Key != "state" {
		t.Fatalf("expected only allowlisted state change: %+v", page.Entries[0].Changes)
	}

	// 3. Opaque string cursor works via HTTP query parameter!
	resp2 := app.GetJSON("/office/ledger-accounts/1/history?cursor=page-2").AssertOK()
	var page2 flint.HistoryPage
	if err := json.Unmarshal([]byte(resp2.Body), &page2); err != nil {
		t.Fatal(err)
	}
	if len(page2.Entries) != 1 || page2.Entries[0].ID != "ext-1" || !page2.Entries[0].Version {
		t.Fatalf("unexpected page 2: %+v", page2)
	}

	// 4. Restoring partial snapshot ext-2 is forbidden (403); restoring complete snapshot ext-1 succeeds on ledgerDB!
	app.PostJSON("/office/ledger-accounts/1/history/restore", flint.RestoreVersionCommand{
		Version: "ext-2", Revision: "2", Fields: []string{"state"},
	}).AssertStatus(http.StatusForbidden)

	app.PostJSON("/office/ledger-accounts/1/history/restore", flint.RestoreVersionCommand{
		Version: "ext-1", Revision: "2", Fields: []string{"state"},
	}).AssertOK()

	// Verify ledgerDB actually updated to state="open", revision=3!
	got, err := model.Query[ledgerAccount]().Find(ledgerCtx, int64(1))
	if err != nil {
		t.Fatal(err)
	}
	if got.State != "open" || got.Revision != 3 {
		t.Fatalf("ledgerDB after external restore: state=%q rev=%d, want open/3", got.State, got.Revision)
	}
}

type listOnlySourceStub struct{}

func (listOnlySourceStub) List(context.Context, flint.HistoryQuery) (flint.ExternalHistoryPage, error) {
	return flint.ExternalHistoryPage{}, nil
}

func TestExternalHistoryCompileValidation(t *testing.T) {
	scope := func(_ context.Context, q *model.Builder[ledgerAccount]) *model.Builder[ledgerAccount] {
		return q.WhereGt("id", int64(0))
	}
	auth := func(context.Context, resource.Operation, *ledgerAccount) error { return nil }
	def := resource.Definition[ledgerAccount]{
		Key:         "ledger",
		Title:       "Ledger",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields:      []resource.Field{fields.Text("state", "State", fields.Editable())},
	}

	for _, tc := range []struct {
		name string
		hist *flint.HistoryOptions[ledgerAccount]
		want string
	}{
		{
			name: "missing AuthorizeView",
			hist: flint.History[ledgerAccount]().Fields("state").ExternalSource(listOnlySourceStub{}),
			want: "AuthorizeView",
		},
		{
			name: "TrackViews rejected",
			hist: flint.History[ledgerAccount]().Fields("state").TrackViews().
				AuthorizeView(func(context.Context, ledgerAccount) error { return nil }).
				ExternalSource(listOnlySourceStub{}),
			want: "TrackViews",
		},
		{
			name: "TrackActions rejected",
			hist: flint.History[ledgerAccount]().Fields("state").TrackActions().
				AuthorizeView(func(context.Context, ledgerAccount) error { return nil }).
				ExternalSource(listOnlySourceStub{}),
			want: "TrackActions",
		},
		{
			name: "AllowRestore without HistoryVersionFinder rejected",
			hist: flint.History[ledgerAccount]().Fields("state").
				AuthorizeView(func(context.Context, ledgerAccount) error { return nil }).
				AllowRestore().
				AuthorizeRestore(func(context.Context, ledgerAccount) error { return nil }).
				ExternalSource(listOnlySourceStub{}),
			want: "HistoryVersionFinder",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := laravelmodel.Compile(def, laravelmodel.Options[ledgerAccount]{
				Scope:     scope,
				Authorize: auth,
				History:   tc.hist,
			})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Compile error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

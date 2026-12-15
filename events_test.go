package flint_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type eventItem struct {
	ID        int64
	Title     string
	Status    string
	Revision  int64
	DeletedAt *time.Time
}

type hardDeleteEventItem struct {
	ID       int64
	Title    string
	Revision int64
}

func TestPostCommitResourceEventsLifecycleRollbackAndListenerError(t *testing.T) {
	t.Parallel()

	dsn := "sqlite:" + filepath.Join(t.TempDir(), "events.sqlite")

	var (
		mu             sync.Mutex
		createdEvents  []flint.ResourceCreated[eventItem]
		updatedEvents  []flint.ResourceUpdated[eventItem]
		deletedEvents  []flint.ResourceDeleted[eventItem]
		restoredEvents []flint.ResourceRestored[eventItem]
		actionEvents   []flint.RecordActionExecuted[eventItem]
		hardDeleted    []flint.ResourceDeleted[hardDeleteEventItem]
		failWrite      atomic.Bool
		failListener   atomic.Bool
	)

	publishAction := flint.Action[eventItem]("publish", "Publish").
		Authorize(func(context.Context, eventItem) error { return nil }).
		Writes("status").
		Handle(func(context.Context, eventItem) (map[string]any, error) {
			return map[string]any{"status": "published"}, nil
		})

	softReg := flint.Model(flint.Resource[eventItem]{
		Key:         "articles",
		Title:       "Articles",
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		SoftDelete:  true,
		Fields: []flint.Field{
			fields.Text("title", "Title", fields.Editable(), fields.Required()),
			fields.Text("status", "Status", fields.Editable()),
		},
	}, flint.ModelOptions[eventItem]{
		Scope:     func(_ context.Context, q *model.Builder[eventItem]) *model.Builder[eventItem] { return q },
		Authorize: func(context.Context, resource.Operation, *eventItem) error { return nil },
		AfterWrite: func(context.Context, resource.Operation, eventItem) error {
			if failWrite.Load() {
				return errors.New("forced rollback")
			}
			return nil
		},
		RecordActions: []flint.RecordAction[eventItem]{publishAction},
	})

	hardReg := flint.Model(flint.Resource[hardDeleteEventItem]{
		Key:         "ephemerals",
		Title:       "Ephemerals",
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("title", "Title", fields.Editable(), fields.Required()),
		},
	}, flint.ModelOptions[hardDeleteEventItem]{
		Scope: func(_ context.Context, q *model.Builder[hardDeleteEventItem]) *model.Builder[hardDeleteEventItem] {
			return q
		},
		Authorize: func(context.Context, resource.Operation, *hardDeleteEventItem) error { return nil },
	})

	cfg := panelConfig()
	cfg.Authorize = func(context.Context, flint.Principal) error { return nil }
	panel := flint.New(cfg, flint.CRUD(softReg, hardReg))

	client := laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{panel},
		Listeners: []laravel.Listener{
			laravel.Listen(func(_ context.Context, ev flint.ResourceCreated[eventItem]) error {
				mu.Lock()
				createdEvents = append(createdEvents, ev)
				mu.Unlock()
				if failListener.Load() {
					return errors.New("listener failure must not break commit")
				}
				return nil
			}),
			laravel.Listen(func(_ context.Context, ev flint.ResourceUpdated[eventItem]) error {
				mu.Lock()
				updatedEvents = append(updatedEvents, ev)
				mu.Unlock()
				return nil
			}),
			laravel.Listen(func(_ context.Context, ev flint.ResourceDeleted[eventItem]) error {
				mu.Lock()
				deletedEvents = append(deletedEvents, ev)
				mu.Unlock()
				return nil
			}),
			laravel.Listen(func(_ context.Context, ev flint.ResourceRestored[eventItem]) error {
				mu.Lock()
				restoredEvents = append(restoredEvents, ev)
				mu.Unlock()
				return nil
			}),
			laravel.Listen(func(_ context.Context, ev flint.RecordActionExecuted[eventItem]) error {
				mu.Lock()
				actionEvents = append(actionEvents, ev)
				mu.Unlock()
				return nil
			}),
			laravel.Listen(func(_ context.Context, ev flint.ResourceDeleted[hardDeleteEventItem]) error {
				mu.Lock()
				hardDeleted = append(hardDeleted, ev)
				mu.Unlock()
				return nil
			}),
		},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": dsn}))

	if err := schema.Create(client.Context(), "event_items", func(table *schema.Blueprint) {
		table.ID()
		table.String("title")
		table.String("status")
		table.BigInteger("revision")
		table.DateTime("deleted_at").Nullable()
	}); err != nil {
		t.Fatal(err)
	}
	if err := schema.Create(client.Context(), "hard_delete_event_items", func(table *schema.Blueprint) {
		table.ID()
		table.String("title")
		table.BigInteger("revision")
	}); err != nil {
		t.Fatal(err)
	}

	user := exampleUser("42")
	staff := client.ActingAs(&user)

	// 1. Rollback: AfterWrite error must NOT dispatch ResourceCreated.
	failWrite.Store(true)
	staff.PostJSON("/admin/articles", map[string]any{
		"values": map[string]json.RawMessage{
			"title":  json.RawMessage(`"Rolled back"`),
			"status": json.RawMessage(`"draft"`),
		},
	}).AssertStatus(500)
	if len(createdEvents) != 0 {
		t.Fatalf("expected 0 events after rollback, got %d", len(createdEvents))
	}
	failWrite.Store(false)

	// 2. Listener returning an error must NOT break the committed write response.
	failListener.Store(true)
	staff.PostJSON("/admin/articles", map[string]any{
		"values": map[string]json.RawMessage{
			"title":  json.RawMessage(`"Launch"`),
			"status": json.RawMessage(`"draft"`),
		},
	}).AssertOK()
	failListener.Store(false)

	if len(createdEvents) != 1 || createdEvents[0].Resource != "articles" || createdEvents[0].Record.Title != "Launch" {
		t.Fatalf("unexpected createdEvents: %+v", createdEvents)
	}
	id := createdEvents[0].ID

	// 3. Update dispatches ResourceUpdated.
	staff.PatchJSON("/admin/articles/"+id, map[string]any{
		"revision": "1",
		"values":   map[string]json.RawMessage{"title": json.RawMessage(`"Launch v2"`)},
	}).AssertOK()
	if len(updatedEvents) != 1 || updatedEvents[0].Record.Title != "Launch v2" {
		t.Fatalf("unexpected updatedEvents: %+v", updatedEvents)
	}

	// 4. RecordAction dispatches RecordActionExecuted (not ResourceUpdated).
	staff.PostJSON("/admin/articles/"+id+"/actions/publish", map[string]any{
		"revision": "2",
	}).AssertOK()
	if len(actionEvents) != 1 || actionEvents[0].Action != "publish" || actionEvents[0].Record.Status != "published" {
		t.Fatalf("unexpected actionEvents: %+v", actionEvents)
	}
	if len(updatedEvents) != 1 {
		t.Fatalf("record action should not double-fire ResourceUpdated, got %d", len(updatedEvents))
	}

	// 5. Soft delete dispatches ResourceDeleted{Soft: true}, Restore dispatches ResourceRestored.
	staff.DeleteJSON("/admin/articles/"+id, map[string]string{"revision": "3"}).AssertOK()
	if len(deletedEvents) != 1 || !deletedEvents[0].Soft || deletedEvents[0].ID != id {
		t.Fatalf("unexpected soft deletedEvents: %+v", deletedEvents)
	}
	staff.PatchJSON("/admin/articles/"+id+"/restore", map[string]string{"revision": "4"}).AssertOK()
	if len(restoredEvents) != 1 || restoredEvents[0].ID != id {
		t.Fatalf("unexpected restoredEvents: %+v", restoredEvents)
	}

	// 6. Hard delete dispatches ResourceDeleted{Soft: false}.
	staff.PostJSON("/admin/ephemerals", map[string]any{
		"values": map[string]json.RawMessage{"title": json.RawMessage(`"Temp"`)},
	}).AssertOK()
	staff.DeleteJSON("/admin/ephemerals/1", map[string]string{"revision": "1"}).AssertOK()
	if len(hardDeleted) != 1 || hardDeleted[0].Soft || hardDeleted[0].Record.Title != "Temp" {
		t.Fatalf("unexpected hardDeleted events: %+v", hardDeleted)
	}
}

package main_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strconv"
	"sync"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/resource"
)

func TestStarterRecordOperationSharesTeamWithWeb(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres", "mysql"} {
		t.Run(dialect, func(t *testing.T) { checkRecordOperations(t, dialect) })
	}
}

func checkRecordOperations(t *testing.T, dialect string) {
	t.Helper()
	// Each caller uses the ordinary starter configuration and the same compiled resource.
	options, panel := bootstrap.Build(databaseEnv(t, dialect, "memory"), bootstrap.DemoVideo{})
	client := laraveltest.New(t, options)
	client.Command("migrate --force").AssertSuccessful()
	fixture := newFixture(t, client)
	ctx := client.Context()

	user := models.User{Email: fmt.Sprintf("record-operations-%d@example.test", fixture.team), TeamID: fixture.team, Admin: true}
	if err := model.Create(ctx, &user); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := model.Delete(context.WithoutCancel(ctx), &user); err != nil {
			t.Error(err)
		}
	})

	const key = "categories"
	actor := flint.WithPrincipal(ctx, flint.Principal{Namespace: "laravel", Subject: strconv.FormatInt(user.ID, 10)})
	otherID := strconv.FormatInt(fixture.other.ID, 10)
	const detailURL = "/admin/navigation/records/categories/"
	pages := client.ActingAs(&user)
	pages.Get(detailURL + otherID).AssertStatus(http.StatusNotFound)
	if _, err := panel.Records().Read(actor, key, otherID); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("cross-team detail: %v", err)
	}
	if _, err := panel.Records().ReadForUpdate(actor, key, otherID); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("cross-team edit form: %v", err)
	}
	id := strconv.FormatInt(fixture.locked.ID, 10)
	before, err := panel.Records().ReadForUpdate(actor, key, id)
	if err != nil {
		t.Fatal(err)
	}
	saved := raceRecordUpdate(t, actor, panel, before)
	detail, err := panel.Records().Read(actor, key, id)
	want := map[string]any{
		"name": fixture.locked.Name, "description": saved.Values["description"], "enabled": fixture.locked.Enabled,
		"locked": fixture.locked.Locked,
	}
	if err != nil || detail.ID != id || !maps.Equal(detail.Values, want) {
		t.Fatalf("category detail = %+v, %v, want id %s with values %v", detail, err, id, want)
	}
	pages.Get(detailURL+id).AssertOK().AssertInertia("Flint/Resources/Index").
		AssertProp("openRecord.id", detail.ID).AssertProp("openRecord.values", detail.Values).
		AssertProp("openRecord.editUrl", categoryURL(fixture.locked.ID)+"/edit").AssertPropMissing("openRecord.deleteUrl")

	request := changes(before.Revision, map[string]any{"description": saved.Values["description"]})
	pages.PatchJSON(categoryURL(fixture.locked.ID), request).
		AssertStatus(http.StatusConflict).AssertJSONPath("record.revision", saved.Revision).
		AssertJSONPath("record.values.description", saved.Values["description"])
}

func raceRecordUpdate(t *testing.T, ctx context.Context, panel *flint.Panel, before resource.Record) resource.Record {
	t.Helper()
	var results [2]struct {
		out resource.UpdateOutcome
		err error
	}
	var workers sync.WaitGroup
	start := make(chan struct{})
	for i, description := range []string{"first caller", "second caller"} {
		workers.Go(func() {
			<-start
			results[i].out, results[i].err = panel.Records().Update(ctx, "categories", before.ID, resource.UpdateCommand{
				Revision: before.Revision,
				Values:   map[string]any{"description": description},
			})
		})
	}
	close(start)
	workers.Wait()

	var saved resource.Record
	var conflict *resource.ConflictError
	for _, result := range results {
		switch {
		case result.err == nil && result.out.Changed && saved.Revision == "":
			saved = result.out.Record
		case conflict == nil && errors.As(result.err, &conflict):
		default:
			t.Fatalf("unexpected update result: %+v, %v", result.out, result.err)
		}
	}
	if conflict == nil || saved.Revision == before.Revision || saved.Revision != conflict.Current.Revision ||
		saved.Values["description"] != conflict.Current.Values["description"] {
		t.Fatalf("update result %+v, conflict %+v", saved, conflict)
	}
	return saved
}

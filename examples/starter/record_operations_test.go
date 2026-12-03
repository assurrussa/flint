package main_test

import (
	"errors"
	"net/http"
	"strconv"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/resource"
)

func TestStarterRecordOperationSharesTeamWithWeb(t *testing.T) {
	const key = "categories"
	options := databaseOptions(t, "sqlite")
	panel, ok := options.Packages[0].(*flint.Panel)
	if !ok {
		t.Fatal("starter did not install Flint")
	}
	client := laraveltest.New(t, options)
	client.Command("migrate --force").AssertSuccessful()
	ctx := client.Context()

	user := models.User{Email: "staff@example.test", TeamID: 42, Admin: true}
	if err := model.Create(ctx, &user); err != nil {
		t.Fatal(err)
	}
	own := models.Category{TeamID: user.TeamID, Name: "Own team", Enabled: true, Revision: 1}
	other := models.Category{TeamID: 99, Name: "Other team", Enabled: true, Revision: 1}
	for _, row := range []*models.Category{&own, &other} {
		if err := model.Create(ctx, row); err != nil {
			t.Fatal(err)
		}
	}

	ctx = flint.WithPrincipal(ctx, flint.Principal{Namespace: "laravel", Subject: strconv.FormatInt(user.ID, 10)})
	if _, err := panel.ReadRecordForUpdate(ctx, key, strconv.FormatInt(other.ID, 10)); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("cross-team read: %v", err)
	}
	id := strconv.FormatInt(own.ID, 10)
	before, err := panel.ReadRecordForUpdate(ctx, key, id)
	if err != nil {
		t.Fatal(err)
	}
	outcome, err := panel.UpdateRecord(ctx, key, id, resource.UpdateCommand{
		Revision: before.Revision,
		Values:   map[string]any{"enabled": false},
	})
	enabled, boolean := outcome.Record.Values["enabled"].(bool)
	if err != nil || !outcome.Changed || !boolean || enabled {
		t.Fatalf("update result %+v, err %v", outcome, err)
	}
	client.ActingAs(&user).PatchJSON(categoryURL(own.ID), changes(before.Revision, map[string]any{"enabled": false})).
		AssertStatus(http.StatusConflict).AssertJSONPath("record.revision", outcome.Record.Revision).
		AssertJSONPath("record.values.enabled", false)
}

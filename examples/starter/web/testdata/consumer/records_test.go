package main

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"example.test/flint-consumer/database/migrations"
	"example.test/flint-consumer/models"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

func TestConsumerUpdateRecord(t *testing.T) {
	t.Parallel()
	panel := flint.New(flint.Config{ClientFS: consumerClientFS(flint.React), Authorize: allowPanel}, flint.CRUD(consumerCategories()))
	ctx := openConsumer(t, panel, migrations.All).Context()
	owner := asAccount(ctx, "owner")
	viewer := asAccount(ctx, "editor")
	const key = "categories"
	ownID := addCategory(t, ctx, 1)
	otherID := addCategory(t, ctx, 2)

	_, err := panel.Records().ReadForUpdate(ctx, key, ownID)
	requireError(t, err, flint.ErrUnauthenticated)
	_, err = panel.Records().ReadForUpdate(asAccount(ctx, "blocked"), key, ownID)
	requireError(t, err, resource.ErrForbidden)
	_, err = panel.Records().ReadForUpdate(owner, "unregistered", ownID)
	requireError(t, err, flint.ErrOperationUnavailable)
	_, err = panel.Records().ReadForUpdate(owner, key, otherID)
	requireError(t, err, resource.ErrNotFound)
	_, err = panel.Records().ReadForUpdate(viewer, key, ownID)
	requireError(t, err, resource.ErrForbidden)

	current, err := panel.Records().ReadForUpdate(owner, key, ownID)
	if err != nil || current.Values["name"] != "Initial" {
		t.Fatalf("read = %#v, %v", current, err)
	}
	command := resource.UpdateCommand{
		Revision: current.Revision,
		Values:   map[string]any{"name": "Edited by Go", "enabled": false},
	}
	_, err = panel.Records().Update(owner, key, otherID, command)
	requireError(t, err, resource.ErrNotFound)
	_, err = panel.Records().Update(viewer, key, ownID, command)
	requireError(t, err, resource.ErrForbidden)

	saved, err := panel.Records().Update(owner, key, ownID, command)
	if err != nil || !saved.Changed || saved.Record.Revision == current.Revision ||
		saved.Record.Values["name"] != "Edited by Go" || saved.Record.Values["enabled"] != false ||
		saved.Record.Values["description"] != "Keep this field" {
		t.Fatalf("update = %#v, %v", saved, err)
	}
	_, err = panel.Records().Update(owner, key, ownID, command)
	var conflict *resource.ConflictError
	if !errors.As(err, &conflict) || conflict.Current.Revision != saved.Record.Revision {
		t.Fatalf("update with stale revision = %v", err)
	}

	command.Revision = saved.Record.Revision
	unchanged, err := panel.Records().Update(owner, key, ownID, command)
	if err != nil || unchanged.Changed || unchanged.Record.Revision != saved.Record.Revision {
		t.Fatalf("unchanged update = %#v, %v", unchanged, err)
	}
}

func consumerCategories() flint.Registration {
	return flint.Model(flint.Resource[models.Category]{
		Key:   "categories",
		Title: "Categories",
		Fields: []flint.Field{
			{Key: "name", Column: "display_name", Label: "Name", Kind: "text", Read: true, Update: true},
			{Key: "description", Label: "Description", Kind: "textarea", Read: true},
			{Key: "enabled", Label: "Enabled", Kind: "boolean", Read: true, Update: true},
		},
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},

		Scope: func(ctx context.Context, query *model.Builder[models.Category]) *model.Builder[models.Category] {
			principal, ok := flint.PrincipalFrom(ctx)
			if !ok || principal.Namespace != "consumer" {
				return query.WhereEq("team_id", 0)
			}

			return query.WhereEq("team_id", 1)
		},
		Authorize: func(ctx context.Context, _ resource.Operation, _ *models.Category) error {
			principal, ok := flint.PrincipalFrom(ctx)
			if !ok || principal.Subject != "owner" {
				return resource.ErrForbidden
			}

			return nil
		},
	},
	)
}

func addCategory(t *testing.T, ctx context.Context, team int64) string {
	t.Helper()

	row := models.Category{TeamID: team, Name: "Initial", Enabled: true, Revision: 1, Description: "Keep this field"}
	if err := model.Create(ctx, &row); err != nil {
		t.Fatal(err)
	}

	return strconv.FormatInt(row.ID, 10)
}

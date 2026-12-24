package crud_test

import (
	"context"
	"net/http"
	"testing"

	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestFormRulesInlineAndCopy(t *testing.T) {
	const path = "/office/articles"
	var denyUpdate, denyCreate bool
	enabled := &resource.When{Field: "active", Equals: "true"}
	definition := flint.Resource[article]{
		Key: "articles", Title: "Articles", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Boolean("active", "Active", fields.Editable()),
			fields.Text("title", "Title", fields.Column("name"), fields.Editable(),
				fields.DisplayUsing(func(row article) string { return "Article: " + row.Name })),
			fields.Integer("team_id", "Team", fields.Editable()),
		},
		Presentation: resource.Presentation{
			CreateLayout: &resource.FormLayout{Size: "lg", Tabs: []resource.FormTab{{
				Key: "main", Title: "Main", Fields: []string{"active"},
				Sections: []resource.FormSection{{
					Title: "Metadata", Fields: []string{"title", "team_id"}, Columns: 2, Collapsible: true,
				}},
			}}},
			Rules: map[string]resource.FieldRules{
				"title": {VisibleWhen: enabled, RequiredWhen: enabled},
			},
			Inline: []string{"title"}, Duplicate: []string{"active", "title"},
		},
	}
	client := articleClient(t, flint.Model(definition.WithOptions(flint.ModelOptions[article]{
		Scope: func(_ context.Context, q *model.Builder[article]) *model.Builder[article] {
			return q.WhereEq("team_id", 1)
		},
		Authorize: func(_ context.Context, op resource.Operation, _ *article) error {
			if op == resource.Create && denyCreate || op == resource.Update && denyUpdate {
				return resource.ErrForbidden
			}
			return nil
		},
	})))
	for _, row := range []article{
		{TeamID: 1, Name: "Original", Active: true, Revision: 1},
		{TeamID: 1, Name: "", Revision: 1},
		{TeamID: 2, Name: "Outside scope", Revision: 1},
	} {
		if err := model.Create(client.Context(), &row); err != nil {
			t.Fatal(err)
		}
	}
	client.Get(path).AssertOK().AssertProp("rows.0.values.title", "Article: Original").
		AssertProp("rows.0.inlineValues.title", "Original").AssertProp("rows.0.inlineUrl", path+"/1").
		AssertProp("rows.0.revision", "1").AssertPropMissing("rows.1.inlineValues").
		AssertProp("rows.0.duplicateUrl", path+"/create?copyFrom=1")
	client.Get(path+"/create").AssertOK().AssertProp("resource.presentation.createLayout.tabs.0.sections.0.columns", 2)
	client.PostJSON(path, map[string]any{"values": map[string]any{"title": "Hidden", "active": false}}).
		AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("errorCodes.title", "field_readonly")
	client.PostJSON(path, map[string]any{"values": map[string]any{"active": true}}).
		AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("errorCodes.title", "field_required")
	client.PatchJSON(path+"/2", map[string]any{"revision": "1", "values": map[string]any{"active": true}}).
		AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("errorCodes.title", "field_required")
	client.PatchJSON(path+"/1", map[string]any{"revision": "1", "values": map[string]any{"active": false, "title": "Hidden"}}).
		AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("errorCodes.title", "field_readonly")
	client.PatchJSON(path+"/1", map[string]any{"revision": "1", "values": map[string]string{"title": "Renamed"}}).AssertOK()
	client.PatchJSON(path+"/1", map[string]any{"revision": "1", "values": map[string]string{"title": "Stale"}}).
		AssertStatus(http.StatusConflict)
	denyUpdate = true
	client.Get(path).AssertOK().AssertPropMissing("rows.0.inlineValues").AssertPropMissing("rows.0.inlineUrl")
	client.Get(path+"/create?copyFrom=1").AssertOK().AssertProp("initialValues.title", "Renamed").
		AssertPropMissing("initialValues.team_id").AssertPropMissing("record")
	client.Get(path + "/create?copyFrom=3").AssertStatus(http.StatusNotFound)
	denyCreate = true
	client.Get(path + "/create?copyFrom=1").AssertStatus(http.StatusForbidden)
	client.Get(path).AssertOK().AssertPropMissing("rows.0.duplicateUrl")
}

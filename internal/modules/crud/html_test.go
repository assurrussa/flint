package crud_test

import (
	"context"
	"net/http"
	"testing"

	"go.laravel.com/model"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestHTMLFieldRoundTripsThroughResource(t *testing.T) {
	const path = "/office/articles"
	const body = "\n  <p id=\"raw-source-fixture\">Привет &amp; мир</p>\r\n"
	const updated = "\t <p>Новое описание</p>\n  "
	const rejected = "<p>Rejected by the host</p>"
	var validated string
	validate := func(_ context.Context, row article) (validation.Errors, error) {
		validated = row.Name
		if row.Name == rejected {
			return validation.Errors{{Field: "body", Messages: []string{"This source is rejected by the host."}}}, nil
		}
		return nil, nil
	}
	client := articleClient(t, flint.Model(flint.Resource[article]{
		Key: "articles", Title: "Articles", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.HTML("body", "HTML", fields.Column("name"), fields.Editable(), fields.Initial(body)),
		},
	}, flint.ModelOptions[article]{
		Scope:          func(_ context.Context, query *model.Builder[article]) *model.Builder[article] { return query },
		Authorize:      func(context.Context, resource.Operation, *article) error { return nil },
		ValidateCreate: validate,
		ValidateUpdate: validate,
	}))

	client.Get(path+"/create").AssertOK().AssertInertia("Flint/Resources/Form").
		AssertProp("resource.fields.0.kind", "html").AssertProp("initialValues.body", body)
	client.PostJSON(path, map[string]any{"values": map[string]string{"body": body}}).
		AssertOK().AssertJSONPath("recordId", "1")
	if validated != body {
		t.Fatalf("host create validator got %q, want %q", validated, body)
	}
	client.Get(path).AssertOK().AssertProp("rows.0.values.body", body)
	editURL := path + "/1/edit"
	client.Get(editURL).AssertOK().AssertInertia("Flint/Resources/Form").
		AssertProp("resource.fields.0.kind", "html").AssertProp("record.values.body", body).
		AssertDontSeeHTML("<p id=\"raw-source-fixture\">")

	client.PatchJSON(path+"/1", map[string]any{"revision": "1", "values": map[string]any{"body": 42}}).
		AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("errorCodes.body", "invalid_html")
	client.PatchJSON(path+"/1", map[string]any{"revision": "1", "values": map[string]string{"body": rejected}}).
		AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("errors.body", "This source is rejected by the host.")
	client.PatchJSON(path+"/1", map[string]any{"revision": "1", "values": map[string]string{"body": updated}}).
		AssertOK()
	if validated != updated {
		t.Fatalf("host update validator got %q, want %q", validated, updated)
	}
	client.Get(editURL).AssertOK().AssertProp("record.values.body", updated)
	stored, err := model.Query[article]().Find(client.Context(), 1)
	if err != nil || stored.Name != updated || stored.Revision != 2 {
		t.Fatalf("Laravel model round trip = %+v, %v, want exact HTML and revision 2", stored, err)
	}
}

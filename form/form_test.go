package form_test

import (
	"testing"

	"github.com/assurrussa/flint/form"
)

func TestPrepareKeepsHostValuesAndDefaultsPrivate(t *testing.T) {
	values := map[string]any{"revision": "9007199254740993", "title": "Weekly notes"}
	entry := form.Form{Values: values, Fields: []form.Field{
		form.Text("title", "Title"), form.Textarea("body", "Body"),
		form.Checkbox("public", "Published"), form.Select("lang", "Language", form.Choice{Value: "en", Label: "English"}),
	}}
	view, err := entry.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	published, ok := view.Values["public"].(bool)
	if !ok || published || view.Values["title"] != "Weekly notes" || view.Values["revision"] != values["revision"] ||
		view.Values["body"] != "" || view.Values["lang"] != "" {
		t.Fatalf("unexpected initial values: %#v", view.Values)
	}
	view.Values["title"] = "Changed"
	if len(values) != 2 || values["title"] != "Weekly notes" {
		t.Fatalf("caller values changed: %#v", values)
	}
}

func TestPrepareRejectsMalformedDeclarations(t *testing.T) {
	title := form.Text("title", "Title")
	option := form.Choice{Value: "blog", Label: "Blog"}
	for _, entry := range []form.Form{
		{Fields: []form.Field{title, title}},
		{Fields: []form.Field{form.Select("type", "Type")}},
		{Fields: []form.Field{form.Select("type", "Type", option, option)}},
		{Fields: []form.Field{form.Select("type", "Type", form.Choice{Value: "x", Label: " "})}},
		{Fields: []form.Field{form.Text("__proto__", "Key")}},
		{Fields: []form.Field{{Kind: "unknown", Key: "body", Label: "Body"}}},
		{Fields: []form.Field{title}, Values: map[string]any{"title": true}},
		{Fields: []form.Field{form.Checkbox("public", "Public")}, Values: map[string]any{"public": "yes"}},
		{Fields: []form.Field{title}, Values: map[string]any{"private": struct{}{}}},
	} {
		if _, err := entry.Prepare(); err == nil {
			t.Errorf("accepted invalid declaration: %+v", entry)
		}
	}
}

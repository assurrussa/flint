package form_test

import (
	"encoding/json"
	"maps"
	"strings"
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
		{Fields: []form.Field{{Kind: "text", InputType: "file", Key: "image", Label: "Image"}}},
		{Fields: []form.Field{{Kind: "checkbox", InputType: "email", Key: "public", Label: "Public"}}},
		{Fields: []form.Field{title}, Values: map[string]any{"title": true}},
		{Fields: []form.Field{title.Default(1)}, Values: map[string]any{"title": ""}},
		{Fields: []form.Field{form.Checkbox("public", "Public")}, Values: map[string]any{"public": "yes"}},
		{Fields: []form.Field{title}, Values: map[string]any{"private": struct{}{}}},
	} {
		if _, err := entry.Prepare(); err == nil {
			t.Errorf("accepted invalid declaration: %+v", entry)
		}
	}
}

func TestNativeControlsKeepStringsAndExplicitValues(t *testing.T) {
	price := form.Number("price", "Price")
	spec := form.Form{Fields: []form.Field{
		price.Hint("In dollars").Default("12.00"),
		form.Date("day", "Day").Default("2026-10-01"),
		form.Time("at", "Time").Default("14:30:15"),
		form.Email("email", "Email").Default("unused@example.test").ReadOnly(),
		form.Checkbox("public", "Published").Default(true),
	}, Values: map[string]any{"public": false, "email": ""}}
	prepared, err := spec.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"price": "12.00", "day": "2026-10-01", "at": "14:30:15", "public": false, "email": ""}
	if !maps.Equal(prepared.Values, want) || len(spec.Values) != 2 {
		t.Fatalf("wrong defaults: %+v", prepared.Values)
	}
	for i, inputType := range []string{"number", "date", "time", "email"} {
		field := prepared.Fields[i]
		if field.Kind != "text" || field.InputType != inputType {
			t.Fatalf("native control must preserve the text contract: %+v", field)
		}
	}
	data, err := json.Marshal(prepared)
	if err != nil || strings.Contains(string(data), "unused@example.test") || !strings.Contains(string(data), `"readOnly":true`) ||
		!strings.Contains(string(data), `"hint":"In dollars"`) || price.HintText != "" {
		t.Fatalf("unexpected projection: %s %v", data, err)
	}
	for _, field := range []form.Field{
		price.Default(1), form.Date("day", "Date").Default(true),
		form.Checkbox("public", "Published").Default("true"),
	} {
		if _, err := (form.Form{Fields: []form.Field{field}}).Prepare(); err == nil {
			t.Fatalf("accepted %q", field.Key)
		}
	}
	empty, err := (form.Form{}).Prepare()
	if err != nil || empty.Fields == nil || empty.Values == nil {
		t.Fatalf("action-only SDK form: %+v %v", empty, err)
	}
}

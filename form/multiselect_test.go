package form_test

import (
	"slices"
	"testing"

	"github.com/assurrussa/flint/form"
)

func TestMultiSelectContract(t *testing.T) {
	defaults := []string{"1"}
	choices := form.MultiSelect("tags", "Tags", form.Choice{Value: "1", Label: "Winter"})
	for _, field := range []form.Field{
		choices, choices.LocalChoices().CreateTags("save", "", ""),
		choices.SearchChoicesAt("/staff/tags").CreateTags("temporary", "/staff/drafts", "draft"),
	} {
		prepared, err := (form.Form{Fields: []form.Field{field.Default(defaults)}}).Prepare()
		if err != nil {
			t.Fatal(err)
		}
		ids, ok := prepared.Values["tags"].([]string)
		if !ok {
			t.Fatal("missing selection")
		}
		if !slices.Equal(ids, defaults) {
			t.Fatal(ids)
		}
		ids[0] = "2"
		if defaults[0] != "1" {
			t.Fatal("shared initial selection")
		}
	}
	for _, field := range []form.Field{
		choices.Default("1"), choices.CreateTags("save", "", ""), choices.SearchChoicesAt("//offsite.test"),
		choices.LocalChoices().CreateTags("temporary", "/drafts", ""),
		choices.LocalChoices().CreateTags("enter", "https://external.test/tags", ""),
	} {
		if _, err := (form.Form{Fields: []form.Field{field}}).Prepare(); err == nil {
			t.Fatal("invalid choice declaration was accepted", field)
		}
	}
}

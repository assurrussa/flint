package mcp

import (
	"context"
	"testing"

	"github.com/assurrussa/flint/resource"
)

func TestSectionValidationCannotChangeUpdate(t *testing.T) {
	fields := []string{"name", "price"}
	spec := Resource{Detail: fields, ProposeUpdate: fields}
	host := Section{
		Authorize: func(context.Context, resource.Operation) error { return nil },
		Read: func(context.Context, string) (SectionRecord, error) {
			return SectionRecord{ID: "1", Revision: "2", Values: map[string]any{"name": "Table", "price": "120"}}, nil
		},
		Validate: func(_ context.Context, record SectionRecord, values map[string]any) error {
			record.Values["name"] = "Misleading old name"
			values["name"] = "Other name"
			values["price"] = "1"
			return nil
		},
	}
	writer := sectionWriter{sectionPlan{host, spec}}
	values := map[string]any{"name": "Desk"}
	candidate, record, err := writer.prepare(t.Context(), resource.Update, "1", values)
	if err != nil || len(candidate.Changes) != 1 || len(values) != 1 {
		t.Fatal("validator changed the field selection", candidate, values, err)
	}
	change := candidate.Changes[0]
	if change.Field != "name" || change.Before != "Table" || change.After != "Desk" ||
		record.Values["name"] != "Table" || values["name"] != "Desk" {
		t.Fatal("validator changed the approved values", change, record, values)
	}
}

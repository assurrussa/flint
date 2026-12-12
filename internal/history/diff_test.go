package history //nolint:testpackage // Exercise partial projections directly, including typed and decoded selections.

import (
	"encoding/json"
	"testing"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

func TestHistoryPartialProjections(t *testing.T) {
	v := View{access: laravelmodel.HistoryAccess{
		Fields: []string{"price", "name", "labels"},
		FieldsInfo: []resource.Field{
			{Key: "price", Kind: resource.Integer, Read: true},
			{Key: "name", Kind: resource.Text, Read: true},
			{Key: "labels", Kind: resource.MultiSelect, Read: true},
		},
	}}
	before := map[string]any{"price": "5", "name": "Product", "labels": []string{"a, b"}}
	after := map[string]any{"price": json.Number("5"), "labels": []any{"a", "b"}}
	changes := v.diff(t.Context(), before, after)
	if len(changes) != 1 || changes[0].Key != "labels" || changes[0].After == changes[0].Before {
		t.Fatalf("partial record: %+v", changes)
	}
	after["labels"] = []any{"a", map[string]any{"hidden": "secret"}}
	after["name"] = nil
	changes = v.diff(t.Context(), before, after)
	if len(changes) != 1 || changes[0].Key != "name" || changes[0].After != "—" {
		t.Fatalf("explicit null and incompatible selection: %+v", changes)
	}
	if len(v.diff(t.Context(), nil, before)) != 3 || len(v.diff(t.Context(), before, nil)) != 3 {
		t.Fatal("creation and deletion must keep the full permitted projection")
	}
}

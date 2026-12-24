package fields_test

import (
	"testing"

	"github.com/assurrussa/flint/resource/fields"
)

func TestCreateOnlyAndUpdateOnly(t *testing.T) {
	t.Parallel()
	sku := fields.Text("sku", "SKU", fields.CreateOnly())
	if !sku.Create || sku.Update {
		t.Fatalf("CreateOnly flags = (create=%v, update=%v), want (true, false)", sku.Create, sku.Update)
	}
	note := fields.Text("note", "Note", fields.UpdateOnly())
	if note.Create || !note.Update {
		t.Fatalf("UpdateOnly flags = (create=%v, update=%v), want (false, true)", note.Create, note.Update)
	}
	// Last option wins when composed with Editable.
	overridden := fields.Text("code", "Code", fields.Editable(), fields.CreateOnly())
	if !overridden.Create || overridden.Update {
		t.Fatalf("Editable+CreateOnly flags = (create=%v, update=%v), want (true, false)", overridden.Create, overridden.Update)
	}
}

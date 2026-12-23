package profile_test

import (
	"testing"

	"github.com/assurrussa/flint/form"
	"github.com/assurrussa/flint/profile"
)

func TestModuleAndFormConversion(t *testing.T) {
	t.Parallel()
	mod := profile.Module(profile.Options{})
	if mod.ID == "" {
		t.Fatal("expected non-empty profile module ID")
	}
	staffMod := profile.StaffModule(profile.StaffOptions{})
	if staffMod.ID == "" {
		t.Fatal("expected non-empty staff profile module ID")
	}
	sec, err := profile.SectionFromForm(
		"contact",
		"Contact",
		form.Text("display_name", "Display name"),
		form.Textarea("bio", "Bio"),
		form.Checkbox("newsletter", "Newsletter"),
		form.Date("birthday", "Birthday"),
		form.Select("team", "Team", form.Choice{Value: "core", Label: "Core"}),
	)
	if err != nil {
		t.Fatalf("SectionFromForm failed: %v", err)
	}
	if len(sec.Fields) != 5 {
		t.Fatalf("got %d fields, want 5", len(sec.Fields))
	}
	wantKinds := []profile.FieldKind{profile.Text, profile.Textarea, profile.Boolean, profile.Date, profile.Select}
	for i, want := range wantKinds {
		if sec.Fields[i].Kind != want {
			t.Errorf("field %d kind = %v, want %v", i, sec.Fields[i].Kind, want)
		}
	}
	ro := form.Text("id", "ID")
	ro.IsReadOnly = true
	if _, err := profile.FieldFromForm(ro); err == nil {
		t.Fatal("expected read-only form field conversion to fail")
	}
}

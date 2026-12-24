package resource_test

import (
	"slices"
	"testing"

	"github.com/assurrussa/flint/resource"
)

func TestFieldPolicyZeroAndConstructors(t *testing.T) {
	var zero resource.FieldPolicy
	if got := zero.Access("cost"); got != (resource.FieldAccess{}) {
		t.Fatalf("zero.Access(cost) = %+v, want deny-all", got)
	}
	if zero.Keys() != nil {
		t.Fatalf("zero.Keys() = %v, want nil", zero.Keys())
	}

	closed := resource.NoFields()
	if got := closed.Access("cost"); got != (resource.FieldAccess{}) {
		t.Fatalf("NoFields.Access(cost) = %+v, want deny-all", got)
	}

	open := resource.AllFields()
	wantAll := resource.FieldAccess{Read: true, Create: true, Update: true}
	if got := open.Access("cost"); got != wantAll {
		t.Fatalf("AllFields.Access(cost) = %+v, want %+v", got, wantAll)
	}
	if open.Keys() != nil {
		t.Fatalf("AllFields.Keys() = %v, want nil", open.Keys())
	}
}

func TestFieldPolicyBuildersAndImmutability(t *testing.T) {
	base := resource.NoFields().Read("id", "customer")
	derived := base.
		Create("customer").
		Update("note").
		Edit("status").
		Allow("secret", resource.FieldAccess{Read: false, Create: true, Update: false})

	// Receiver must remain unchanged.
	if got := base.Access("customer"); got != (resource.FieldAccess{Read: true}) {
		t.Fatalf("base mutated: customer = %+v", got)
	}
	if got := base.Access("status"); got != (resource.FieldAccess{}) {
		t.Fatalf("base mutated: status = %+v", got)
	}

	cases := map[string]resource.FieldAccess{
		"id":       {Read: true},
		"customer": {Read: true, Create: true},
		"note":     {Update: true},
		"status":   {Read: true, Create: true, Update: true},
		"secret":   {Create: true},
		"other":    {},
	}
	for key, want := range cases {
		if got := derived.Access(key); got != want {
			t.Fatalf("derived.Access(%q) = %+v, want %+v", key, got, want)
		}
	}

	wantKeys := []string{"customer", "id", "note", "secret", "status"}
	if got := derived.Keys(); !slices.Equal(got, wantKeys) {
		t.Fatalf("derived.Keys() = %v, want %v", got, wantKeys)
	}
}

func TestFieldPolicyNarrowingHelpers(t *testing.T) {
	base := resource.AllFields()
	p := base.
		Hide("cost", "margin").
		ReadOnly("number").
		DenyCreate("approved_at").
		DenyUpdate("sku")

	if got := base.Access("cost"); !got.Read || !got.Create || !got.Update {
		t.Fatalf("AllFields mutated: %+v", got)
	}

	// ReadOnly on a hidden field must NOT widen Read.
	stillHidden := p.ReadOnly("cost")
	if got := stillHidden.Access("cost"); got != (resource.FieldAccess{}) {
		t.Fatalf("ReadOnly widened hidden field: %+v", got)
	}

	cases := map[string]resource.FieldAccess{
		"cost":        {},
		"margin":      {},
		"number":      {Read: true},
		"approved_at": {Read: true, Update: true},
		"sku":         {Read: true, Create: true},
		"note":        {Read: true, Create: true, Update: true},
	}
	for key, want := range cases {
		if got := p.Access(key); got != want {
			t.Fatalf("p.Access(%q) = %+v, want %+v", key, got, want)
		}
	}
}

func TestFieldPolicyIntersect(t *testing.T) {
	role := resource.AllFields().Hide("margin").DenyCreate("settled_at")
	record := resource.AllFields().ReadOnly("cost").Hide("internal_note")
	allowlist := resource.NoFields().Edit("cost", "note").Read("margin")

	combined := role.Intersect(record)
	swapped := record.Intersect(role)
	keys := []string{"cost", "margin", "settled_at", "internal_note", "note"}
	for _, key := range keys {
		if combined.Access(key) != swapped.Access(key) {
			t.Fatalf("Intersect not commutative for %q: %+v vs %+v", key, combined.Access(key), swapped.Access(key))
		}
	}

	want := map[string]resource.FieldAccess{
		"cost":          {Read: true},
		"margin":        {},
		"settled_at":    {Read: true, Update: true},
		"internal_note": {},
		"note":          {Read: true, Create: true, Update: true},
	}
	for key, exp := range want {
		if got := combined.Access(key); got != exp {
			t.Fatalf("combined.Access(%q) = %+v, want %+v", key, got, exp)
		}
	}

	// Associativity and identity/absorbing laws.
	left := role.Intersect(record).Intersect(allowlist)
	right := role.Intersect(record.Intersect(allowlist))
	for _, key := range keys {
		if left.Access(key) != right.Access(key) {
			t.Fatalf("Intersect not associative for %q: %+v vs %+v", key, left.Access(key), right.Access(key))
		}
		if got := role.Intersect(resource.AllFields()).Access(key); got != role.Access(key) {
			t.Fatalf("AllFields identity failed for %q: %+v vs %+v", key, got, role.Access(key))
		}
		if got := role.Intersect(resource.NoFields()).Access(key); got != (resource.FieldAccess{}) {
			t.Fatalf("NoFields absorbing failed for %q: %+v", key, got)
		}
	}
}

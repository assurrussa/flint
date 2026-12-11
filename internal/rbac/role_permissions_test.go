package rbac_test

import (
	"slices"
	"testing"

	"github.com/assurrussa/flint/internal/rbac"
)

func TestPrepareRoleChangeRetainsOnlyTheEditedRolesDormantGrants(t *testing.T) {
	t.Parallel()

	current := rbac.Snapshot{Generation: 3, Roles: []rbac.Role{
		{ID: "other", Permissions: []string{"private.read"}},
		{ID: "editor", Permissions: []string{"posts.read", "reports.read", "reports.write", "images.read"}},
	}}
	// The caller might retain additional values in the same backing array.
	input := []string{"posts.write", "reports.write", "untouched"}
	change := rbac.Change{
		Operation: rbac.PutRole, ExpectedGeneration: current.Generation,
		Role:                     rbac.Role{ID: "editor", Permissions: input[:2]},
		RemoveDormantPermissions: []string{"images.read"},
	}
	got, err := rbac.PrepareRoleChange(change, map[string]bool{"posts.read": true, "posts.write": true}, current)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"posts.write", "reports.write", "reports.read"}
	if !slices.Equal(got.Role.Permissions, want) || got.RemoveDormantPermissions != nil {
		t.Fatalf("manager received an incomplete or unconsumed change: %+v", got)
	}
	if input[2] != "untouched" {
		t.Fatal("retaining inactive permissions modified the caller's backing array")
	}
}

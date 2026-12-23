package e2etest_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/assurrussa/flint/internal/modules/access"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/rbac"
)

func TestDirectoryProjectsOnlyExactLocalIdentityAndPublicFields(t *testing.T) {
	t.Parallel()
	owner := panel.Principal{Namespace: panel.AdminNamespace, Subject: "1"}
	host := panel.Principal{Namespace: "host", Subject: "2"}
	snapshot := rbac.Snapshot{
		Members:    []panel.Principal{owner, host},
		Superusers: []panel.Principal{owner},
		Roles:      []rbac.Role{{ID: "editor", Name: "Editor"}},
		Assignments: []rbac.Assignment{
			{Principal: owner, RoleID: "editor", Scope: rbac.ScopeRef{Kind: "team", ID: "42"}},
			{Principal: host, RoleID: "editor"},
		},
	}
	projected := access.ProjectDirectory([]access.DirectoryAccount{
		{ID: 1, Email: "owner@example.test", DisplayName: "Owner"},
		{ID: 2, Email: "separate@example.test"},
	}, snapshot)
	if !projected[0].Owner || !projected[0].Member || len(projected[0].Roles) != 1 ||
		projected[0].Roles[0].Name != "Editor" || projected[0].Roles[0].Scope.ID != "42" {
		t.Fatalf("incorrect owner projection: %+v", projected[0])
	}
	if projected[1].Owner || projected[1].Member || len(projected[1].Roles) != 0 {
		t.Fatalf("matched a different identity source: %+v", projected[1])
	}
	encoded, err := json.Marshal(projected)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"id":"1"`, `"email":"owner@example.test"`, `"displayName":"Owner"`} {
		if !strings.Contains(string(encoded), field) {
			t.Fatalf("missing field %s in %s", field, encoded)
		}
	}
	if strings.Contains(string(encoded), "password") || strings.Contains(string(encoded), "securityVersion") {
		t.Fatalf("secret fields projected: %s", encoded)
	}
}

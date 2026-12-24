package e2etest_test

import (
	"context"
	"net/http"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
)

func TestAccessMutationRequiresAnExplicitGeneration(t *testing.T) {
	t.Parallel()
	const path = "/admin/access"
	manager := flint.Principal{Namespace: "staff", Subject: "manager"}
	source := &zeroGenerationManager{snapshot: flint.AccessSnapshot{
		Members: []flint.Principal{manager},
		Roles: []flint.AccessRole{{
			ID: "manager", Name: "Manager",
			Permissions: []string{flint.AccessManage, "reports.review", "reports.retired"},
		}},
		Assignments: []flint.AccessAssignment{{Principal: manager, RoleID: "manager"}},
	}}
	cfg := panelConfig()
	cfg.ClientFS = nil
	cfg.ResolvePrincipal = func(*web.Request) (flint.Principal, bool, error) { return manager, true, nil }
	panel := flint.New(cfg, flint.Access(flint.AccessConfig{
		Source:      source,
		Permissions: []string{"reports.review"},
		Policies: &flint.AccessPolicies{
			ByPermission: map[string]flint.BusinessAccessPolicy{
				"reports.review": func(context.Context, flint.AccessRequest, flint.SnapshotView) (flint.AccessDecision, error) {
					return flint.AccessDecision{}, nil
				},
			},
		},
	}))
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "rights_"))
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)

	client.GetJSON(path).AssertOK().
		AssertJSONPath("registeredPermissions", []string{"access.manage", "reports.review"}).
		AssertJSONPath("permissions", []string{"access.manage", "reports.review"}).
		AssertJSONPath("snapshot.roles.0.permissions", []string{"access.manage", "reports.review", "reports.retired"})

	payload := map[string]any{"operation": flint.AccessAddMember, "principal": manager}
	client.PostJSON(path, payload).AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("code", "access_invalid")
	payload["expectedGeneration"] = nil
	client.PostJSON(path, payload).AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("code", "access_invalid")
	payload["expectedGeneration"] = "0"
	client.PostJSON(path, payload).AssertOK().AssertJSONPath("generation", "1")
}

type zeroGenerationManager struct {
	snapshot flint.AccessSnapshot
}

func (source *zeroGenerationManager) Load(context.Context) (flint.AccessSnapshot, error) {
	return source.snapshot, nil
}

func (source *zeroGenerationManager) Apply(_ context.Context, _ flint.Principal, change flint.AccessChange) (uint64, error) {
	if change.ExpectedGeneration != 0 {
		return 0, flint.ErrAccessConflict
	}
	return 1, nil
}

package e2etest_test

import (
	"context"
	"net/http"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
)

func TestAccessMutationRequiresAnExplicitGeneration(t *testing.T) {
	t.Parallel()
	const path = "/admin/access"
	manager := flint.Principal{Namespace: "staff", Subject: "manager"}
	source := &zeroGenerationManager{snapshot: access.Snapshot{
		Members: []flint.Principal{manager},
		Roles: []access.Role{{
			ID: "manager", Name: "Manager",
			Permissions: []string{access.Manage, "reports.review", "reports.retired"},
		}},
		Assignments: []access.Assignment{{Principal: manager, RoleID: "manager"}},
	}}
	cfg := panelConfig()
	cfg.ClientFS = nil
	cfg.ResolvePrincipal = func(*web.Request) (flint.Principal, bool, error) { return manager, true, nil }
	panel := flint.New(cfg, access.Module(access.Config{
		Source:      source,
		Permissions: []string{"reports.review"},
		Policies: &access.Policies{
			ByPermission: map[string]access.BusinessPolicy{
				"reports.review": func(context.Context, access.Request, access.SnapshotView) (access.Decision, error) {
					return access.Decision{}, nil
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

	payload := map[string]any{"operation": access.AddMember, "principal": manager}
	client.PostJSON(path, payload).AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("code", "access_invalid")
	payload["expectedGeneration"] = nil
	client.PostJSON(path, payload).AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("code", "access_invalid")
	payload["expectedGeneration"] = "0"
	client.PostJSON(path, payload).AssertOK().AssertJSONPath("generation", "1")
}

type zeroGenerationManager struct {
	snapshot access.Snapshot
}

func (source *zeroGenerationManager) Load(context.Context) (access.Snapshot, error) {
	return source.snapshot, nil
}

func (source *zeroGenerationManager) Apply(_ context.Context, _ flint.Principal, change access.Change) (uint64, error) {
	if change.ExpectedGeneration != 0 {
		return 0, access.ErrConflict
	}
	return 1, nil
}

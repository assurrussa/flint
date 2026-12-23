package main_test

import (
	"context"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
)

// Keep access to the post itself identical. Only the local provider grant
// differs between these two staff members.
func TestPersonalAssistantFieldPermission(t *testing.T) {
	t.Parallel()
	env := databaseEnv(t, "sqlite", "memory").With(map[string]string{
		"APP_ENV": "local", "FLINT_DEMO_AI": "true", "FLINT_DEMO_POSTS": "true",
		"FLINT_INDEPENDENT_AUTH": "true", "FLINT_DEMO_CATALOG": "false",
	})
	var assistant flint.Module
	bootstrap.BuildWithModules(env, func(modules []flint.Module) []flint.Module {
		for _, m := range modules {
			if m.ID == "flint.ai" {
				assistant = m
			}
		}
		return modules
	})
	actor := func(name string) flint.Principal { return flint.Principal{Namespace: "staff", Subject: name} }
	writer, limited := actor("writer"), actor("limited")
	source := postAccess{flint.AccessSnapshot{
		Generation: 1, Members: []flint.Principal{writer, limited},
		Roles: []flint.AccessRole{
			{ID: "editor", Name: "Editor", Permissions: []string{"posts.view", "posts.create", "posts.update", "ai.use"}},
			{ID: "local", Name: "Local drafts", Permissions: []string{"ai.local.post-body"}},
		},
		Assignments: []flint.AccessAssignment{
			{Principal: writer, RoleID: "editor"}, {Principal: limited, RoleID: "editor"}, {Principal: writer, RoleID: "local"},
		},
	}}
	panel := flint.New(flint.Config{
		BasePath: "/office",
		ResolvePrincipal: func(r *web.Request) (flint.Principal, bool, error) {
			name := r.Header.Get("X-Test-Viewer")
			return actor(name), name != "", nil
		},
	}, flint.Access(flint.AccessConfig{Headless: true, Source: source}), bootstrap.Posts(), assistant)
	options := databaseOptions(t, "sqlite")
	replaceStarterPanel(t, &options, panel)
	app := laraveltest.New(t, options)
	app.Command("migrate --force").AssertSuccessful()
	if err := panel.Access().Start(app.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	ctx, cancel := context.WithTimeout(app.Context(), 3*time.Second)
	defer cancel()
	if err := panel.Access().WaitReady(ctx); err != nil {
		t.Fatal(err)
	}
	const posts = "/office/posts"
	const draft = "/office/ai/draft"
	tool := map[string]string{"resource": "my-posts", "field": "body", "task": "summarize"}
	for _, who := range []string{"limited", "writer"} {
		staff := app.WithHeader("X-Test-Viewer", who)
		staff.PostJSON(posts, map[string]string{"title": who, "body": "Original"}).AssertNoContent()
		id := staff.Get(posts).AssertOK().Prop[string]("grid.rows.0.id")
		form := staff.Get(posts + "/" + id + "/edit").AssertOK()
		payload := map[string]any{"tool": tool, "id": id}
		if who == "limited" {
			form.AssertPropMissing("assistant").AssertPropMissing("assistantDrafts")
			staff.PostJSON(draft, payload).AssertForbidden()
			continue
		}
		form.AssertProp("assistantDrafts.0.record", id).AssertProp("assistantDrafts.0.target", "summary")
		staff.PostJSON(draft, payload).AssertOK().AssertJSONPath("text", "Original")
	}
}

package bootstrap_test

import (
	"slices"
	"testing"

	"go.laravel.com/config"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
)

func TestPersonalAssistantRequiresExplicitLocalOptIn(t *testing.T) {
	for _, tc := range []struct {
		app, enabled, posts string
		want                bool
	}{
		{"", "true", "true", false},
		{"production", "true", "true", false},
		{"local", "", "true", false},
		{"local", "true", "false", false},
		{"local", "true", "true", true},
	} {
		env := config.NewEnv(map[string]string{
			"APP_ENV": tc.app, "FLINT_DEMO_AI": tc.enabled, "FLINT_DEMO_POSTS": tc.posts,
			"FLINT_DEMO_CATALOG": "false",
		})
		found := false
		bootstrap.BuildWithModules(env, func(modules []flint.Module) []flint.Module {
			found = slices.ContainsFunc(modules, func(m flint.Module) bool { return m.ID == "flint.ai" })
			return modules
		})
		if found != tc.want {
			t.Errorf("assistant present=%t for %+v", found, tc)
		}
	}
}

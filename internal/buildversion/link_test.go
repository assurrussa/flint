package buildversion_test

import (
	"runtime/debug"
	"testing"

	"github.com/assurrussa/flint/internal/buildversion"
)

func TestLocalDependencyDoesNotInheritHostVCS(t *testing.T) {
	info := &debug.BuildInfo{
		Main: debug.Module{Path: "example.test/app", Version: "(devel)"},
		Deps: []*debug.Module{{Path: "github.com/assurrussa/flint", Version: "v0.0.0", Replace: &debug.Module{Path: "../flint"}}},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "fedcba9876543210"},
			{Key: "vcs.modified", Value: "true"},
		},
	}
	if got := buildversion.Development(info); got != (buildversion.Source{}) {
		t.Fatalf("application revision was attributed to Flint: %+v", got)
	}
}

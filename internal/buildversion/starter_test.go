package buildversion_test

import (
	"runtime/debug"
	"testing"

	"github.com/assurrussa/flint/internal/buildversion"
)

func TestDevelopmentSourceForStarterModule(t *testing.T) {
	const root = "github.com/assurrussa/flint"
	t.Setenv("FLINT_SOURCE_BRANCH", "feature/local")
	info := &debug.BuildInfo{
		Main: debug.Module{Path: root + "/examples/starter", Version: "(devel)"},
		Deps: []*debug.Module{{Path: root, Version: "v0.0.0", Replace: &debug.Module{Path: "../.."}}},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "0123456789abcdef"},
			{Key: "vcs.modified", Value: "true"},
		},
	}
	want := buildversion.Source{Revision: "01234567", Branch: "feature/local", Modified: true}
	if got := buildversion.Development(info); got != want {
		t.Fatalf("local starter source = %+v, want %+v", got, want)
	}
	info.Main.Path = "example.test/host"
	if got := buildversion.Development(info); got != (buildversion.Source{}) {
		t.Fatalf("external host inherited starter build revision: %+v", got)
	}
}

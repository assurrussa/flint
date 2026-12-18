package buildversion_test

import (
	"runtime/debug"
	"testing"

	"github.com/assurrussa/flint/internal/buildversion"
)

func TestModuleVersionResolvesTheInstalledDependency(t *testing.T) {
	const path = "github.com/assurrussa/flint"
	const pseudo = "v0.0.0-20261203111310-b740e6e67210"
	dependency := &debug.Module{Path: path, Version: pseudo}
	info := &debug.BuildInfo{Main: debug.Module{Path: "example.test/shop", Version: "v2.0.0"}, Deps: []*debug.Module{dependency}}
	if got := buildversion.ModuleVersion(info); got != pseudo {
		t.Fatalf("missing pseudo-version: %q", got)
	}
	dependency.Replace = &debug.Module{Path: "example.com/fork", Version: "v1.2.0"}
	if got := buildversion.ModuleVersion(info); got != "v1.2.0" {
		t.Fatalf("wrong fork version: %q", got)
	}
	dependency.Replace = &debug.Module{Path: "../flint"}
	if got := buildversion.ModuleVersion(info); got != "" {
		t.Fatalf("reported version for a local replacement: %q", got)
	}
}

func TestFlintFooterVersion(t *testing.T) {
	const path = "github.com/assurrussa/flint"
	tagged := debug.Module{Path: path, Version: "v1.2.3"}
	tests := []struct {
		name string
		info *debug.BuildInfo
		want string
	}{
		{name: "no metadata"},
		{name: "using main release", info: &debug.BuildInfo{Main: tagged}, want: "v1.2.3"},
		{name: "using dependency release", info: &debug.BuildInfo{Deps: []*debug.Module{&tagged}}, want: "v1.2.3"},
		{name: "using tagged fork", info: &debug.BuildInfo{Deps: []*debug.Module{
			{Path: path, Version: "v1.0.0", Replace: &debug.Module{Path: "example.com/fork", Version: "v1.3.7"}},
		}}, want: "v1.3.7"},
		{name: "local replace", info: &debug.BuildInfo{Deps: []*debug.Module{
			{Path: path, Version: "v1.0.0", Replace: &debug.Module{Path: "../flint"}},
		}}},
		{name: "main devel", info: &debug.BuildInfo{Main: debug.Module{Path: path, Version: "(devel)"}}},
		{name: "main dirty pseudo", info: &debug.BuildInfo{
			Main: debug.Module{Path: path, Version: "v0.0.0-20261203111310-b740e6e67210+dirty"},
		}},
		{name: "clean pseudo", info: &debug.BuildInfo{
			Main: debug.Module{Path: path, Version: "v0.0.0-20261203111310-b740e6e67210"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if version := buildversion.Flint(tt.info); version != tt.want {
				t.Fatalf("footer version = %q, want %q", version, tt.want)
			}
		})
	}
}

func TestDevelopmentSource(t *testing.T) {
	const path = "github.com/assurrussa/flint"
	const revision = "b740e6e67210f2ea6aae7819037be3943b161541f"
	t.Setenv("FLINT_SOURCE_BRANCH", "feature/login")
	settings := []debug.BuildSetting{{Key: "vcs.revision", Value: revision}, {Key: "vcs.modified", Value: "true"}}
	main := &debug.BuildInfo{Main: debug.Module{Path: path}, Settings: settings}
	want := buildversion.Source{Revision: "b740e6e6", Branch: "feature/login", Modified: true}
	if source := buildversion.Development(main); source != want {
		t.Fatalf("starter build source = %+v, want %+v", source, want)
	}

	host := &debug.BuildInfo{
		Main: debug.Module{Path: "example.com/host"}, Settings: settings,
		Deps: []*debug.Module{{Path: path, Version: "v0.0.0-20261203111310-aaaaaaaaaaaa"}},
	}
	want = buildversion.Source{Revision: "aaaaaaaa"}
	if source := buildversion.Development(host); source != want {
		t.Fatalf("embedded Flint build source = %+v, want %+v", source, want)
	}
}

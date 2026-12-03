package buildversion_test

import (
	"runtime/debug"
	"testing"

	"github.com/assurrussa/flint/internal/buildversion"
)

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

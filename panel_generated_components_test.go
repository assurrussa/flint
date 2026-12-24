//go:build !flintfast

package flint_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/assurrussa/flint/access"
)

// Compile the actual Artisan output and exercise host, RBAC and panel admission.
// FLINT_TEST_GENERATED_COMPONENTS also installs the packed clients and runs Chromium.
func TestGeneratedComponentPolicies(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	t.Chdir(work)
	cli := newSettingsClient(t, access.Module(access.Config{Headless: true}))
	for _, item := range []struct{ auth, page, widget string }{
		{"host", "Insights", "Pulse"},
		{"rbac", "Forecast", "Stats"},
		{"panel", "Guide", "Welcome"},
	} {
		cli.Command(fmt.Sprintf("flint:make:page %s --auth=%s --dir=components --client both",
			item.page, item.auth)).AssertSuccessful()
		cli.Command(fmt.Sprintf("flint:make:widget %s --auth=%s --dir=components --ui-dir=flint-ui --client both",
			item.widget, item.auth)).AssertSuccessful()
	}
	if err := os.CopyFS("components", os.DirFS(filepath.Join(root, "testdata", "generated-components"))); err != nil {
		t.Fatal(err)
	}
	files := []string{
		"insights.go", "pulse.go", "forecast.go", "stats.go", "guide.go", "welcome.go", "authorization_test.go",
	}
	for i, name := range files {
		files[i] = filepath.Join(work, "components", name)
	}
	args := append([]string{"test", "-mod=readonly", "-v", "-count=1"}, files...)
	cmd := exec.CommandContext(t.Context(), "go", args...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(),
		"FLINT_REPO_ROOT="+root,
		"FLINT_GENERATED_APP="+work,
		"FLINT_GENERATED_WEB="+filepath.Join(root, "examples/starter/web"),
		"FLINT_GENERATED_UI="+filepath.Join(root, "ui"),
	)
	result, err := cmd.CombinedOutput()
	t.Logf("%s", result)
	if err != nil {
		t.Fatalf("test generated panel: %v", err)
	}
}

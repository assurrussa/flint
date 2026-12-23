package commands_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/assurrussa/flint/internal/commands"
	"github.com/assurrussa/flint/internal/panelweb"
)

func testScaffoldFS() fstest.MapFS {
	reactPkg := `{"name":"flint-react-panel","scripts":{"dev":"vite","build":"vite build"},` +
		`"dependencies":{"@assurrussa/flint-react":"^1.0.0"}}`
	vuePkg := `{"name":"flint-vue-panel","scripts":{"dev":"vite","build":"vite build"},` +
		`"dependencies":{"@assurrussa/flint-vue":"^1.0.0"}}`
	return fstest.MapFS{
		"ui/scaffold/react/package.json":   {Data: []byte(reactPkg)},
		"ui/scaffold/react/vite.config.ts": {Data: []byte("export default {}\n")},
		"ui/scaffold/vue/package.json":     {Data: []byte(vuePkg)},
		"ui/scaffold/vue/vite.config.ts":   {Data: []byte("export default {}\n")},
	}
}

func TestInstallCommandScaffoldsPanelAndOptionalUI(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	installCmd := commands.InstallCommand(panelweb.React, testScaffoldFS())
	out, err := runCommand(t, installCmd, "--client=vue", "--base-path=/office", "--ui")
	if err != nil {
		t.Fatalf("flint:install failed: %v", err)
	}
	if !strings.Contains(out, "flint-ui/vue") || !strings.Contains(out, "run dev") {
		t.Fatalf("unexpected install output:\n%s", out)
	}
	panelGo, err := os.ReadFile(filepath.Join(dir, "internal/panel/panel.go"))
	if err != nil {
		t.Fatal(err)
	}
	panelSrc := string(panelGo)
	if !strings.Contains(panelSrc, "flint.Vue") || !strings.Contains(panelSrc, `"/office"`) ||
		!strings.Contains(panelSrc, `vite.New("flint-ui/vue")`) {
		t.Fatalf("unexpected generated panel.go:\n%s", panelGo)
	}
	if _, err := os.Stat(filepath.Join(dir, "flint-ui/vue/package.json")); err != nil {
		t.Fatalf("expected flint-ui/vue/package.json: %v", err)
	}

	// Default mode (without --ui) wires github.com/assurrussa/flint-assets/<client>.
	out2, err := runCommand(t, commands.InstallCommand(panelweb.React, testScaffoldFS()), "--dir=internal/admin", "--force")
	if err != nil {
		t.Fatalf("flint:install default failed: %v", err)
	}
	if !strings.Contains(out2, "flint-assets") {
		t.Fatalf("expected flint-assets guidance:\n%s", out2)
	}
	adminGo, err := os.ReadFile(filepath.Join(dir, "internal/admin/panel.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(adminGo), `flintassets "github.com/assurrussa/flint-assets/react"`) {
		t.Fatalf("expected flint-assets import in panel.go:\n%s", adminGo)
	}
	if !strings.Contains(out2, "flint-assets@v1.0.0") {
		t.Fatalf("expected pinned v1.0.0 guidance, got:\n%s", out2)
	}
	if _, err := os.Stat(filepath.Join(dir, "flint-ui/vue/.gitignore")); err != nil {
		t.Fatalf("expected .gitignore in prepared UI dir: %v", err)
	}

	// Independent auth mode wires IndependentAuth + Access and instructs panel.Run.
	outInd, err := runCommand(t, commands.InstallCommand(panelweb.React, testScaffoldFS()),
		"--dir=internal/ind", "--auth=independent")
	if err != nil {
		t.Fatalf("flint:install --auth=independent failed: %v", err)
	}
	indGo, err := os.ReadFile(filepath.Join(dir, "internal/ind/panel.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(indGo), "flint.IndependentAuth") || !strings.Contains(outInd, ".NewPanel().Run(options)") {
		t.Fatalf("unexpected independent install output:\n%s\n%s", outInd, indGo)
	}
}

func TestUpgradeCommandDetectsAndAppliesLegacyTGZMigration(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	uiDir := filepath.Join(dir, "flint-ui/react")
	if err := os.MkdirAll(uiDir, 0o750); err != nil {
		t.Fatal(err)
	}
	legacyPkg := `{"name":"flint-react-panel","scripts":{"build":"vite build"},` +
		`"dependencies":{"@assurrussa/flint-react":"file:flint-sdk.tgz"}}`
	if err := os.WriteFile(filepath.Join(uiDir, "package.json"), []byte(legacyPkg), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(uiDir, "flint-sdk.tgz"), []byte("legacy"), 0o600); err != nil {
		t.Fatal(err)
	}

	raw, err := runCommand(t, commands.UpgradeCommand(panelweb.React, testScaffoldFS()), "--json")
	if err != nil {
		t.Fatalf("flint:upgrade --json failed: %v", err)
	}
	var report commands.UpgradeReport
	if err := json.Unmarshal([]byte(raw), &report); err != nil {
		t.Fatalf("decode report: %v\n%s", err, raw)
	}
	ids := make(map[string]bool)
	for _, f := range report.Findings {
		ids[f.ID] = true
	}
	for _, want := range []string{"ui.legacy_tgz", "ui.hmr_script", "ui.legacy_tarball_file", "ui.dist"} {
		if !ids[want] {
			t.Fatalf("expected finding %q in %+v", want, report.Findings)
		}
	}

	// Apply safe updates and verify tarball is removed + package.json upgraded.
	appliedOut, err := runCommand(t, commands.UpgradeCommand(panelweb.React, testScaffoldFS()), "--apply")
	if err != nil {
		t.Fatalf("flint:upgrade --apply failed: %v", err)
	}
	if !strings.Contains(appliedOut, "[applied]") {
		t.Fatalf("expected applied output:\n%s", appliedOut)
	}
	if _, err := os.Stat(filepath.Join(uiDir, "flint-sdk.tgz")); !os.IsNotExist(err) {
		t.Fatalf("expected flint-sdk.tgz to be removed, stat err=%v", err)
	}
	updated, err := os.ReadFile(filepath.Join(uiDir, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(updated), "file:flint-sdk.tgz") || !strings.Contains(string(updated), `"dev": "vite"`) {
		t.Fatalf("package.json not upgraded:\n%s", updated)
	}
}

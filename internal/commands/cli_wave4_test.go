package commands_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/assurrussa/flint/internal/clientbundle"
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

func TestPrepareUIChannelVersions(t *testing.T) {
	prettyReactPkg := "{\n" +
		"  \"name\": \"flint-react-panel\",\n" +
		"  \"scripts\": {\n" +
		"    \"typecheck:extensions\": \"node ./node_modules/@assurrussa/flint-react/typecheck.mjs\"\n" +
		"  },\n" +
		"  \"dependencies\": {\n" +
		"    \"@assurrussa/flint-react\": \"^1.0.0\",\n" +
		"    \"react\": \"^19.0.0\"\n" +
		"  }\n" +
		"}\n"
	prettyVuePkg := "{\n" +
		"  \"name\": \"flint-vue-panel\",\n" +
		"  \"dependencies\": {\n" +
		"    \"@assurrussa/flint-vue\": \"^1.0.0\",\n" +
		"    \"vue\": \"^3.5.0\"\n" +
		"  }\n" +
		"}\n"
	prettyFS := fstest.MapFS{
		"ui/scaffold/react/package.json": {Data: []byte(prettyReactPkg)},
		"ui/scaffold/vue/package.json":   {Data: []byte(prettyVuePkg)},
	}

	cases := []struct {
		name    string
		version string
		wantDep string
	}{
		{name: "rc", version: "v1.0.0-rc.3", wantDep: "1.0.0-rc.3"},
		{name: "stable", version: "v1.0.0", wantDep: "^1.0.0"},
		{name: "dev", version: "", wantDep: "^1.0.0"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertPrepareUIChannel(t, prettyFS, prettyReactPkg, tc.version, tc.wantDep)
		})
	}
}

func assertPrepareUIChannel(t *testing.T, prettyFS fstest.MapFS, prettyReactPkg, version, wantDep string) {
	t.Helper()
	t.Cleanup(commands.OverrideFlintVersionForTest(version))
	dir := t.TempDir()
	t.Chdir(dir)

	if err := commands.PrepareUI(t.Context(), panelweb.React, prettyFS); err != nil {
		t.Fatalf("PrepareUI react failed: %v", err)
	}
	gotPretty, err := os.ReadFile(filepath.Join(dir, "flint-ui/react/package.json"))
	if err != nil {
		t.Fatal(err)
	}
	wantPretty := strings.Replace(
		prettyReactPkg,
		`"@assurrussa/flint-react": "^1.0.0"`,
		`"@assurrussa/flint-react": "`+wantDep+`"`,
		1,
	)
	if string(gotPretty) != wantPretty {
		t.Fatalf("pretty package.json mismatch:\ngot:\n%s\nwant:\n%s", gotPretty, wantPretty)
	}

	// Existing package.json must never be overwritten on subsequent PrepareUI calls.
	customPkg := "{\"name\":\"custom-react\"}\n"
	if err := os.WriteFile(filepath.Join(dir, "flint-ui/react/package.json"), []byte(customPkg), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := commands.PrepareUI(t.Context(), panelweb.React, prettyFS); err != nil {
		t.Fatalf("second PrepareUI failed: %v", err)
	}
	afterSecond, err := os.ReadFile(filepath.Join(dir, "flint-ui/react/package.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(afterSecond) != customPkg {
		t.Fatalf("expected existing package.json preserved, got:\n%s", afterSecond)
	}

	// Also verify compact JSON via testScaffoldFS() and Vue client.
	if err := commands.PrepareUI(t.Context(), panelweb.Vue, testScaffoldFS()); err != nil {
		t.Fatalf("PrepareUI vue failed: %v", err)
	}
	gotCompact, err := os.ReadFile(filepath.Join(dir, "flint-ui/vue/package.json"))
	if err != nil {
		t.Fatal(err)
	}
	wantCompact := `{"name":"flint-vue-panel","scripts":{"dev":"vite","build":"vite build"},` +
		`"dependencies":{"@assurrussa/flint-vue":"` + wantDep + `"}}`
	if string(gotCompact) != wantCompact {
		t.Fatalf("compact package.json mismatch:\ngot:  %s\nwant: %s", gotCompact, wantCompact)
	}
}

func TestInstallCommandChannelVersions(t *testing.T) {
	cases := []struct {
		name          string
		version       string
		wantAssetsCmd string
		wantSDKDep    string
	}{
		{
			name:          "rc",
			version:       "v1.0.0-rc.3",
			wantAssetsCmd: "go get github.com/assurrussa/flint-assets@v1.0.0-rc.3",
			wantSDKDep:    "1.0.0-rc.3",
		},
		{
			name:          "stable",
			version:       "v1.0.0",
			wantAssetsCmd: "go get github.com/assurrussa/flint-assets@v1.0.0",
			wantSDKDep:    "^1.0.0",
		},
		{
			name:          "dev",
			version:       "",
			wantAssetsCmd: "go get github.com/assurrussa/flint-assets@v1.0.0",
			wantSDKDep:    "^1.0.0",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Cleanup(commands.OverrideFlintVersionForTest(tc.version))
			dir := t.TempDir()
			t.Chdir(dir)

			out, err := runCommand(t, commands.InstallCommand(panelweb.React, testScaffoldFS()), "--dir=internal/panel")
			if err != nil {
				t.Fatalf("flint:install failed: %v", err)
			}
			if !strings.Contains(out, tc.wantAssetsCmd) {
				t.Fatalf("expected %q in install output:\n%s", tc.wantAssetsCmd, out)
			}

			if _, err := runCommand(
				t,
				commands.InstallCommand(panelweb.React, testScaffoldFS()),
				"--dir=internal/custompanel",
				"--ui",
			); err != nil {
				t.Fatalf("flint:install --ui failed: %v", err)
			}
			rawPkg, err := os.ReadFile(filepath.Join(dir, "flint-ui/react/package.json"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(rawPkg), `"@assurrussa/flint-react":"`+tc.wantSDKDep+`"`) {
				t.Fatalf("expected SDK spec %q in package.json:\n%s", tc.wantSDKDep, rawPkg)
			}
		})
	}
}

func TestUpgradeCommandChannelVersions(t *testing.T) {
	cases := []struct {
		name           string
		version        string
		wantGoAction   string
		wantAppliedDep string
		wantNPMInstall string
	}{
		{
			name:           "rc",
			version:        "v1.0.0-rc.3",
			wantGoAction:   "go get github.com/assurrussa/flint@v1.0.0-rc.3 github.com/assurrussa/flint-assets@v1.0.0-rc.3",
			wantAppliedDep: "1.0.0-rc.3",
			wantNPMInstall: "npm install @assurrussa/flint-react@1.0.0-rc.3 && npm run build",
		},
		{
			name:           "stable",
			version:        "v1.0.0",
			wantGoAction:   "go get github.com/assurrussa/flint@latest github.com/assurrussa/flint-assets@latest",
			wantAppliedDep: "^1.0.0",
			wantNPMInstall: "npm install @assurrussa/flint-react@latest && npm run build",
		},
		{
			name:           "dev",
			version:        "",
			wantGoAction:   "go get github.com/assurrussa/flint@latest github.com/assurrussa/flint-assets@latest",
			wantAppliedDep: "^1.0.0",
			wantNPMInstall: "npm install @assurrussa/flint-react@latest && npm run build",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Cleanup(commands.OverrideFlintVersionForTest(tc.version))
			assertUpgradeNoUIChannel(t, tc.wantGoAction)
			assertUpgradeWorkspaceChannel(t, tc.wantAppliedDep, tc.wantNPMInstall)
		})
	}
}

func assertUpgradeNoUIChannel(t *testing.T, wantGoAction string) {
	t.Helper()
	noUIDir := t.TempDir()
	t.Chdir(noUIDir)
	rawNoUI, err := runCommand(t, commands.UpgradeCommand(panelweb.React, testScaffoldFS()), "--json")
	if err != nil {
		t.Fatalf("upgrade no-ui failed: %v", err)
	}
	var noUIReport commands.UpgradeReport
	if err := json.Unmarshal([]byte(rawNoUI), &noUIReport); err != nil {
		t.Fatalf("decode no-ui report: %v\n%s", err, rawNoUI)
	}
	if len(noUIReport.Findings) != 1 || noUIReport.Findings[0].ID != "assets.module" ||
		!strings.Contains(noUIReport.Findings[0].Action, wantGoAction) {
		t.Fatalf("unexpected assets.module finding: %+v", noUIReport.Findings)
	}
}

func assertUpgradeWorkspaceChannel(t *testing.T, wantAppliedDep, wantNPMInstall string) {
	t.Helper()
	uiDirParent := t.TempDir()
	t.Chdir(uiDirParent)
	uiDir := filepath.Join(uiDirParent, "flint-ui/react")
	distDir := filepath.Join(uiDir, "dist")
	if err := os.MkdirAll(distDir, 0o750); err != nil {
		t.Fatal(err)
	}
	legacyPkg := `{"name":"flint-react-panel","scripts":{"build":"vite build"},` +
		`"dependencies":{"@assurrussa/flint-react":"file:flint-sdk.tgz"}}`
	if err := os.WriteFile(filepath.Join(uiDir, "package.json"), []byte(legacyPkg), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runCommand(t, commands.UpgradeCommand(panelweb.React, testScaffoldFS()), "--apply"); err != nil {
		t.Fatalf("upgrade --apply failed: %v", err)
	}
	updatedRaw, err := os.ReadFile(filepath.Join(uiDir, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var updatedPkg struct {
		Dependencies map[string]string `json:"dependencies"`
	}
	if err := json.Unmarshal(updatedRaw, &updatedPkg); err != nil {
		t.Fatalf("decode updated package.json: %v\n%s", err, updatedRaw)
	}
	if got := updatedPkg.Dependencies["@assurrussa/flint-react"]; got != wantAppliedDep {
		t.Fatalf("upgraded dependency = %q, want %q\n%s", got, wantAppliedDep, updatedRaw)
	}

	writeReadyDistManifest(t, distDir)

	rawReady, err := runCommand(t, commands.UpgradeCommand(panelweb.React, testScaffoldFS()), "--json")
	if err != nil {
		t.Fatalf("upgrade ready failed: %v", err)
	}
	var readyReport commands.UpgradeReport
	if err := json.Unmarshal([]byte(rawReady), &readyReport); err != nil {
		t.Fatalf("decode ready report: %v\n%s", err, rawReady)
	}
	if len(readyReport.Findings) != 1 || readyReport.Findings[0].ID != "ui.ready" ||
		!strings.Contains(readyReport.Findings[0].Action, wantNPMInstall) {
		t.Fatalf("unexpected ui.ready finding: %+v", readyReport.Findings)
	}
}

func writeReadyDistManifest(t *testing.T, distDir string) {
	t.Helper()
	manifestBytes, err := json.Marshal(clientbundle.Manifest{
		Client:     panelweb.React,
		Contract:   clientbundle.Contract,
		Components: []string{},
		Pages:      []string{},
		Slots:      []string{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(distDir, "flint-manifest.json"), manifestBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(distDir, "app.js"), []byte("console.log('ok');\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(distDir, "style.css"), []byte("body{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

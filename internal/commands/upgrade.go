package commands

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"github.com/assurrussa/flint/internal/clientbundle"
	"github.com/assurrussa/flint/internal/panelweb"
)

type upgradeCommand struct {
	defaultClient string
	scaffoldFiles fs.FS
	client        string
	uiDir         string
	apply         bool
	jsonOut       bool
}

// UpgradeFinding describes one migration or compatibility item detected by flint:upgrade.
type UpgradeFinding struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Message string `json:"message"`
	Action  string `json:"action,omitempty"`
}

// UpgradeReport is the JSON output emitted by flint:upgrade --json.
type UpgradeReport struct {
	Client   string           `json:"client"`
	Contract int              `json:"contract"`
	UIDir    string           `json:"uiDir"`
	Applied  []string         `json:"applied,omitempty"`
	Findings []UpgradeFinding `json:"findings"`
}

// UpgradeCommand returns the flint:upgrade inspection and migration helper command.
func UpgradeCommand(defaultClient panelweb.Client, scaffoldFiles fs.FS) laravel.Command {
	return &upgradeCommand{defaultClient: string(defaultClient), scaffoldFiles: scaffoldFiles}
}

func (*upgradeCommand) Name() string { return "flint:upgrade" }

func (*upgradeCommand) Description() string {
	return "Check Flint client/SDK contract alignment and guide or apply scaffold upgrades."
}

func (c *upgradeCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.client, "client", "", "UI stack: react or vue (defaults to configured panel client)")
	flags.StringVar(&c.uiDir, "ui-dir", "", "Custom UI workspace directory (defaults to flint-ui/<client>)")
	flags.BoolVar(&c.apply, "apply", false, "Apply safe scaffold updates (add dev script, replace legacy .tgz dependency)")
	flags.BoolVar(&c.jsonOut, "json", false, "Emit a machine-readable JSON upgrade report")
}

func (c *upgradeCommand) Run(_ context.Context, output *console.Console) error {
	client, err := resolveClient(c.client, c.defaultClient)
	if err != nil {
		return err
	}
	uiDir := strings.TrimSpace(c.uiDir)
	if uiDir == "" {
		uiDir = filepath.Join(scaffoldDirectory, client)
	}

	report := UpgradeReport{
		Client:   client,
		Contract: clientbundle.Contract,
		UIDir:    filepath.ToSlash(uiDir),
		Findings: []UpgradeFinding{},
	}

	pkgPath := filepath.Join(uiDir, "package.json")
	if _, err := os.Stat(pkgPath); os.IsNotExist(err) {
		tag := goUpgradeTag(currentFlintVersion())
		report.Findings = append(report.Findings, UpgradeFinding{
			ID:      "assets.module",
			Status:  statusOK,
			Message: fmt.Sprintf("No custom %s workspace detected; using prebuilt ClientFS.", filepath.ToSlash(uiDir)),
			Action: "Keep `github.com/assurrussa/flint-assets` aligned: " +
				"go get github.com/assurrussa/flint" + tag + " github.com/assurrussa/flint-assets" + tag,
		})
		return c.render(output, report)
	}

	c.inspectUIWorkspace(client, uiDir, &report)
	return c.render(output, report)
}

const findingUIPackage = "ui.package"

func (c *upgradeCommand) inspectUIWorkspace(client, uiDir string, report *UpgradeReport) {
	pkgName := "@assurrussa/flint-" + client
	pkgPath := filepath.Join(uiDir, "package.json")
	raw, err := os.ReadFile(pkgPath)
	if err != nil {
		report.Findings = append(report.Findings, UpgradeFinding{
			ID: findingUIPackage, Status: statusWarn, Message: fmt.Sprintf("Could not read %s: %v", pkgPath, err),
		})
		return
	}

	var pkg map[string]any
	if err := json.Unmarshal(raw, &pkg); err != nil {
		report.Findings = append(report.Findings, UpgradeFinding{
			ID: findingUIPackage, Status: statusWarn, Message: fmt.Sprintf("Invalid JSON in %s: %v", pkgPath, err),
		})
		return
	}

	modified := false
	deps, _ := pkg["dependencies"].(map[string]any)
	if depVal, ok := deps[pkgName].(string); ok && strings.HasPrefix(depVal, "file:") {
		if c.apply {
			deps[pkgName] = c.upgradeSDKDependency(client)
			modified = true
			report.Applied = append(report.Applied, "replaced file:flint-sdk.tgz dependency with npm SemVer range")
		} else {
			report.Findings = append(report.Findings, UpgradeFinding{
				ID:      "ui.legacy_tgz",
				Status:  statusWarn,
				Message: fmt.Sprintf("%s still references legacy local tarball %q.", pkgName, depVal),
				Action: fmt.Sprintf(
					"Run `flint:upgrade --apply`, remove flint-sdk.tgz, and run `npm install` in %s.",
					filepath.ToSlash(uiDir),
				),
			})
		}
	}

	scripts, _ := pkg["scripts"].(map[string]any)
	if scripts == nil {
		scripts = map[string]any{}
		pkg["scripts"] = scripts
	}
	if _, hasDev := scripts["dev"]; !hasDev {
		if c.apply {
			scripts["dev"] = "vite"
			modified = true
			report.Applied = append(report.Applied, `added "dev": "vite" script`)
		} else {
			report.Findings = append(report.Findings, UpgradeFinding{
				ID:      "ui.hmr_script",
				Status:  statusWarn,
				Message: `Missing "dev": "vite" script for local HMR.`,
				Action:  `Run flint:upgrade --apply or add "dev": "vite" to package.json.`,
			})
		}
	}

	if modified {
		encoded, err := json.MarshalIndent(pkg, "", "  ")
		if err == nil {
			encoded = append(encoded, '\n')
			if writeErr := os.WriteFile(pkgPath, encoded, 0o600); writeErr != nil {
				report.Findings = append(report.Findings, UpgradeFinding{
					ID: findingUIPackage, Status: statusWarn, Message: fmt.Sprintf("Write %s failed: %v", pkgPath, writeErr),
				})
			}
		}
	}

	legacyTarball := filepath.Join(uiDir, "flint-sdk.tgz")
	if _, err := os.Stat(legacyTarball); err == nil {
		if c.apply {
			if rmErr := os.Remove(legacyTarball); rmErr == nil {
				report.Applied = append(report.Applied, "removed obsolete flint-sdk.tgz")
			}
		} else {
			report.Findings = append(report.Findings, UpgradeFinding{
				ID:      "ui.legacy_tarball_file",
				Status:  statusWarn,
				Message: "Obsolete local flint-sdk.tgz is present.",
				Action:  "Remove flint-sdk.tgz and install from npm.",
			})
		}
	}

	c.inspectManifest(client, filepath.Join(uiDir, "dist"), report)
	if len(report.Findings) == 0 {
		report.Findings = append(report.Findings, UpgradeFinding{
			ID:      "ui.ready",
			Status:  statusOK,
			Message: fmt.Sprintf("%s matches Flint contract %d.", filepath.ToSlash(uiDir), clientbundle.Contract),
			Action: fmt.Sprintf(
				"Run `npm install %s%s && npm run build` in %s and `go run . flint:doctor --strict`.",
				pkgName, npmInstallSpec(currentFlintVersion()), filepath.ToSlash(uiDir),
			),
		})
	}
}

func (c *upgradeCommand) upgradeSDKDependency(client string) string {
	if version := currentFlintVersion(); isPrerelease(version) {
		return sdkDependencySpec(version)
	}
	return c.scaffoldSDKRange(client)
}

func (c *upgradeCommand) scaffoldSDKRange(client string) string {
	const fallback = "^1.0.0"
	if c.scaffoldFiles == nil {
		return fallback
	}
	raw, err := fs.ReadFile(c.scaffoldFiles, "ui/scaffold/"+client+"/package.json")
	if err != nil {
		return fallback
	}
	var pkg struct {
		Dependencies map[string]string `json:"dependencies"`
	}
	if err := json.Unmarshal(raw, &pkg); err != nil {
		return fallback
	}
	if v := pkg.Dependencies["@assurrussa/flint-"+client]; v != "" {
		return v
	}
	return fallback
}

func (*upgradeCommand) inspectManifest(client, distDir string, report *UpgradeReport) {
	manifestPath := filepath.Join(distDir, "flint-manifest.json")
	if _, err := os.Stat(manifestPath); os.IsNotExist(err) {
		report.Findings = append(report.Findings, UpgradeFinding{
			ID:      "ui.dist",
			Status:  statusWarn,
			Message: "No built dist/flint-manifest.json found yet.",
			Action:  "Run `npm run build` before deploying to production.",
		})
		return
	}
	manifest, err := clientbundle.InspectManifest(os.DirFS(distDir), panelweb.Client(client))
	if err != nil {
		report.Findings = append(report.Findings, UpgradeFinding{
			ID:      "ui.manifest",
			Status:  statusWarn,
			Message: err.Error(),
			Action:  "Update @assurrussa/flint-" + client + " and run `npm run build`.",
		})
		return
	}
	if manifest.Contract != clientbundle.Contract {
		report.Findings = append(report.Findings, UpgradeFinding{
			ID:      "ui.contract",
			Status:  statusWarn,
			Message: fmt.Sprintf("Built manifest contract is %d, expected %d.", manifest.Contract, clientbundle.Contract),
			Action:  "Update @assurrussa/flint-" + client + " and rebuild dist/.",
		})
	}
}

func (c *upgradeCommand) render(output *console.Console, report UpgradeReport) error {
	if c.jsonOut {
		encoded, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return err
		}
		output.Line(string(encoded))
		return nil
	}
	output.Line(fmt.Sprintf(
		"Flint upgrade check (client=%s, contract=%d, workspace=%s)",
		report.Client, report.Contract, report.UIDir,
	))
	for _, change := range report.Applied {
		output.Line("  [applied] " + change)
	}
	for _, f := range report.Findings {
		output.Line(fmt.Sprintf("  [%s] %s: %s", f.Status, f.ID, f.Message))
		if f.Action != "" {
			output.Line("       -> " + f.Action)
		}
	}
	return nil
}

//go:build !flintfast

package commands_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"

	"github.com/assurrussa/flint/internal/commands"
)

// Verify the generated components against the published SDK surface, including
// type-only imports that a Vite build would otherwise discard.
func TestGeneratedComponentsWithBundledSDK(t *testing.T) {
	ui, err := filepath.Abs("../../ui")
	if err != nil {
		t.Fatal(err)
	}
	typecheck := filepath.Join(ui, "node_modules", ".bin", "vue-tsc")
	if _, err := os.Stat(typecheck); os.IsNotExist(err) {
		t.Skip("install ui dependencies to verify generated React and Vue components")
	} else if err != nil {
		t.Fatal(err)
	}
	stage := t.TempDir()
	if err := os.Symlink(filepath.Join(ui, "node_modules"), filepath.Join(stage, "node_modules")); err != nil {
		t.Fatal(err)
	}
	consumer := filepath.Join(stage, "consumer")
	if _, err := runCommand(t, commands.MakeFieldCommand(""), "--client", "both",
		"--dir", filepath.Join(consumer, "fields"), "--ui-dir", consumer, "StockCode"); err != nil {
		t.Fatal(err)
	}
	for _, client := range []string{commands.ClientReact, commands.ClientVue} {
		pkg := filepath.Join(consumer, "node_modules", "@assurrussa", "flint-"+client)
		if err := os.MkdirAll(pkg, 0o750); err != nil {
			t.Fatal(err)
		}
		archive := filepath.Join(ui, "sdk", "flint-"+client+".tgz")
		unpack := exec.CommandContext(t.Context(), "tar", "-xzf", archive, "-C", pkg, "--strip-components=1")
		if output, err := unpack.CombinedOutput(); err != nil {
			t.Fatalf("unpack %s: %v\n%s", archive, err, output)
		}
		dir := filepath.Join(consumer, client)
		for _, entry := range []struct {
			command laravel.Command
			name    string
		}{
			{commands.MakeWidgetCommand(client, false), "RevenuePulse"},
			{commands.MakePageCommand(client, false), "Reports/Overview"},
		} {
			if _, err := runCommand(t, entry.command, "--auth=host", "--dir", dir, "--ui-dir", dir, entry.name); err != nil {
				t.Fatal(err)
			}
		}
		// A consumer has no source aliases. Load each archive's declarations
		// independently so one SDK cannot supply the other's virtual modules.
		config, err := json.Marshal(map[string]any{
			"extends":         filepath.Join(ui, "tsconfig.json"),
			"compilerOptions": map[string]any{"paths": map[string]any{}},
			"include":         []string{client},
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(consumer, "tsconfig.json"), config, 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), typecheck, "--project", consumer, "--noEmit")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("type-check generated %s components: %v\n%s", client, err, output)
		}
	}
}

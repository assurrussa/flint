package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFlintCLIInstallAndPrepareUI(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	var stdout, stderr bytes.Buffer
	if err := run(context.Background(), []string{
		"install", "--client=vue", "--auth=independent", "--base-path=/office", "--ui",
	}, &stdout, &stderr); err != nil {
		t.Fatalf("install failed: %v\nstderr=%s", err, stderr.String())
	}
	panelSrc, err := os.ReadFile(filepath.Join(dir, "internal/panel/panel.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(panelSrc), "flint.IndependentAuth") ||
		!strings.Contains(string(panelSrc), "flint.Access") ||
		!strings.Contains(string(panelSrc), `vite.New("flint-ui/vue")`) {
		t.Fatalf("unexpected generated panel.go:\n%s", panelSrc)
	}
	gitignore, err := os.ReadFile(filepath.Join(dir, "flint-ui/vue/.gitignore"))
	if err != nil {
		t.Fatalf("expected flint-ui/vue/.gitignore: %v", err)
	}
	if !strings.Contains(string(gitignore), "node_modules/") || !strings.Contains(string(gitignore), "hot") {
		t.Fatalf("unexpected .gitignore:\n%s", gitignore)
	}
	viteCfg, err := os.ReadFile(filepath.Join(dir, "flint-ui/vue/vite.config.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(viteCfg), "cellsDir: './cells'") {
		t.Fatalf("expected cellsDir in scaffold vite.config.ts:\n%s", viteCfg)
	}

	// Re-running with --ui should preserve existing panel.go without failing.
	stdout.Reset()
	if err := run(context.Background(), []string{"install", "--client=vue", "--ui"}, &stdout, &stderr); err != nil {
		t.Fatalf("re-running install --ui should keep existing panel.go: %v", err)
	}
	if !strings.Contains(stdout.String(), "Kept existing internal/panel/panel.go") {
		t.Fatalf("expected kept notice, got:\n%s", stdout.String())
	}

	// Standalone prepare-ui command should scaffold react client cleanly.
	stdout.Reset()
	if err := run(context.Background(), []string{"prepare-ui", "--client=react"}, &stdout, &stderr); err != nil {
		t.Fatalf("prepare-ui failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "flint-ui/react/.gitignore")); err != nil {
		t.Fatalf("expected react .gitignore: %v", err)
	}
}

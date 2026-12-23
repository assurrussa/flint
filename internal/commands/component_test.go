package commands_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	laravel "go.laravel.com"

	"github.com/assurrussa/flint/internal/commands"
)

func TestComponentPolicyRequiredBeforeWriting(t *testing.T) {
	t.Parallel()
	for _, create := range []func(string, bool) laravel.Command{commands.MakePageCommand, commands.MakeWidgetCommand} {
		for _, tc := range []struct{ auth, want string }{
			{"", "--auth=host"}, {"--auth=invalid", "invalid"}, {"--auth=rbac", "access.Module"},
		} {
			root := t.TempDir()
			args := []string{"--dir", root, "--ui-dir", root, "--client", "both"}
			if tc.auth != "" {
				args = append(args, tc.auth)
			}
			cmd := create("", false)
			out, err := runCommand(t, cmd, append(args, "Report")...)
			if err == nil || !strings.Contains(err.Error(), tc.want) || out != "" {
				t.Fatalf("%s %q: got %q, %v", cmd.Name(), tc.auth, out, err)
			}
			if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
				t.Fatalf("invalid policy wrote files: %v, %v", entries, err)
			}
		}
	}
}

func TestComponentBothDefaultsAndCollisions(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, tc := range []struct {
		cmd      laravel.Command
		guidance []string
	}{
		{commands.MakePageCommand("vue", true), []string{"app.report.view", `pagesDir: "./pages"`}},
		{commands.MakeWidgetCommand("react", true), []string{
			"app.widget.report.view", "./widgets/ReportWidget.tsx", "./widgets/ReportWidget.vue",
		}},
	} {
		out, err := runCommand(t, tc.cmd, "--auth=rbac", "--client=both", "Report")
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range tc.guidance {
			if !strings.Contains(out, want) {
				t.Fatalf("missing %q in %s", want, out)
			}
		}
	}
	assertGeneratedSource(t, "internal/panel/pages/report.go", `Permission: "app.report.view"`)
	assertGeneratedSource(t, "internal/panel/widgets/report.go", `.Permission("app.widget.report.view")`)
	_, err := runCommand(t, commands.MakePageCommand("react", false),
		"--auth=panel", "--client=both", "--component=Report", "Other")
	if err == nil || !strings.Contains(err.Error(), "Report.tsx") {
		t.Fatalf("duplicate component was not detected: %v", err)
	}
	assertGeneratedSource(t, "flint-ui/react/pages/Report.tsx", "ReportPage")
	assertGeneratedSource(t, "flint-ui/vue/pages/Report.vue", "ReportData")
	if _, err := os.Stat("internal/panel/pages/other.go"); !os.IsNotExist(err) {
		t.Fatalf("unexpected declaration after collision: %v", err)
	}
}

func TestComponentBothPreflightAndRollback(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		cmd  laravel.Command
		stem string
	}{
		{commands.MakePageCommand("", false), "Report"},
		{commands.MakeWidgetCommand("", false), "ReportWidget"},
		{commands.MakeFieldCommand(""), "ReportField"},
	} {
		t.Run(tc.stem, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			args := []string{"--client=both", "--dir=" + root, "--ui-dir=" + root}
			if tc.cmd.Name() != "flint:make:field" {
				args = append(args, "--auth=host")
			}
			checkLastConflict(t, tc.cmd, tc.stem, root, args)
			checkLastWriteRollback(t, tc.cmd, tc.stem, root, args)
		})
	}
}

func checkLastConflict(t *testing.T, cmd laravel.Command, stem, root string, args []string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(root, "vue"), 0o700); err != nil {
		t.Fatal(err)
	}
	last := filepath.Join(root, "vue", stem+".vue")
	if err := os.WriteFile(last, []byte("custom Vue"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := runCommand(t, cmd, append(args, "Report")...)
	if err == nil || !strings.Contains(err.Error(), last) {
		t.Fatalf("last conflict: %v", err)
	}
	assertGeneratedSource(t, last, "custom Vue")
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 1 {
		t.Fatalf("failed preflight created files: %v, %v", entries, err)
	}
	if err := os.Rename(filepath.Join(root, "vue"), filepath.Join(root, "original")); err != nil {
		t.Fatal(err)
	}
}

func checkLastWriteRollback(t *testing.T, cmd laravel.Command, stem, root string, args []string) {
	t.Helper()
	// A dangling link passes preflight but cannot contain the final component.
	if err := os.Symlink("missing", filepath.Join(root, "vue")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	names := []string{filepath.Join(root, "report.go"), filepath.Join(root, "react", stem+".tsx")}
	for _, force := range []bool{false, true} {
		if force {
			args = append(args, "--force")
			if err := os.MkdirAll(filepath.Join(root, "react"), 0o700); err != nil {
				t.Fatal(err)
			}
			for _, name := range names {
				if err := os.WriteFile(name, []byte("custom "+name), 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
		out, err := runCommand(t, cmd, append(args, "Report")...)
		if err == nil || !strings.Contains(err.Error(), "vue") || out != "" {
			t.Fatalf("expected last write to fail, got %q, %v", out, err)
		}
		for _, name := range names {
			if !force {
				if _, err := os.Stat(name); !os.IsNotExist(err) {
					t.Fatalf("creation was not rolled back for %s: %v", name, err)
				}
				continue
			}
			assertGeneratedSource(t, name, "custom "+name)
			if matches, err := filepath.Glob(filepath.Join(filepath.Dir(name), ".flint-backup-*")); err != nil || len(matches) > 0 {
				t.Fatalf("left backups: %v, %v", matches, err)
			}
		}
	}
}

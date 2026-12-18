package commands_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	laravel "go.laravel.com"

	"github.com/assurrussa/flint/internal/commands"
)

func TestMakeFieldGeneratesEditorAndRegistration(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		client, ext, props, update string
	}{
		{commands.ClientReact, ".tsx", "ReactFieldProps", "onChange(event.currentTarget.value)"},
		{commands.ClientVue, ".vue", "VueFieldProps", "emit('update:modelValue'"},
	} {
		t.Run(tc.client, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			args := []string{"--dir", filepath.Join(dir, "fields"), "--ui-dir", dir, "StockCode"}
			output, err := runCommand(t, commands.MakeFieldCommand(tc.client), args...)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(output, "fields.StockCodeField()") || !strings.Contains(output, `fields: { "app.field.stock-code"`) {
				t.Fatalf("missing registration guidance: %s", output)
			}
			goName := filepath.Join(dir, "fields", "stock_code.go")
			assertGeneratedSource(t, goName, "package fields", "func StockCodeField() flint.Field",
				`StockCodeFieldFor("stock_code", "Stock code")`, `fields.Component("app.field.stock-code")`, "fields.Editable()",
				"func StockCodeFieldFor(key, label string, options ...fields.Option) flint.Field")
			editor := filepath.Join(dir, "StockCodeField"+tc.ext)
			assertGeneratedSource(t, editor, "@assurrussa/flint-"+tc.client, tc.props, tc.update,
				"disabled", "aria-required", "aria-invalid", "aria-describedby", "errorId")
			if err := os.WriteFile(editor, []byte("host customization"), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := runCommand(t, commands.MakeFieldCommand(tc.client), args...); err == nil {
				t.Fatal("overwrote a customized editor without --force")
			}
			assertGeneratedSource(t, editor, "host customization")
			force := []string{"--force", "--component", "host.sku", "--key", "sku", "--client", tc.client}
			if _, err := runCommand(t, commands.MakeFieldCommand(""), append(force, args...)...); err != nil {
				t.Fatal(err)
			}
			assertGeneratedSource(t, goName, `StockCodeFieldFor("sku"`, `fields.Component("host.sku")`)
			assertGeneratedSource(t, editor, tc.props, tc.update)
		})
	}
}

func TestMakeFieldBoth(t *testing.T) {
	t.Chdir(t.TempDir())
	args := []string{"--client", "both", "--component", "catalog.code", "StockCode"}
	out, err := runCommand(t, commands.MakeFieldCommand("react"), args...)
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedSource(t, "internal/panel/fields/stock_code.go",
		"func StockCodeFieldFor(", `fields.Component("catalog.code")`)
	assertGeneratedSource(t, "flint-ui/react/fields/StockCodeField.tsx", "ReactFieldProps")
	assertGeneratedSource(t, "flint-ui/vue/fields/StockCodeField.vue", "VueFieldProps")
	for _, want := range []string{"StockCodeFieldFor", "./fields/StockCodeField.tsx", "./fields/StockCodeField.vue"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing guidance for %s: %s", want, out)
		}
	}
}

func TestMakeFieldRejectsInvalidOptions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ flag, value string }{
		{"--key", "1invalid"},
		{"--key", "a.b"},
		{"--key", strings.Repeat("a", 65)},
		{"--component", "flint.money"},
		{"--component", "host/Money"},
		{"--client", "other"},
	} {
		dir := t.TempDir()
		_, err := runCommand(t, commands.MakeFieldCommand(""), "--dir", dir, "--ui-dir", dir, tc.flag, tc.value, "Price")
		if err == nil || !strings.Contains(err.Error(), tc.value) {
			t.Fatalf("%s %q returned %v", tc.flag, tc.value, err)
		}
	}
}

func TestMakeComponentProtectsExistingClientBeforeWritingGo(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		cmd  laravel.Command
		name string
	}{
		{commands.MakeWidgetCommand("vue", false), "SalesWidget.vue"},
		{commands.MakePageCommand("react", false), "Sales.tsx"},
		{commands.MakeFieldCommand("react"), "SalesField.tsx"},
	} {
		dir := t.TempDir()
		editor := filepath.Join(dir, tc.name)
		if err := os.WriteFile(editor, []byte("existing file"), 0o600); err != nil {
			t.Fatal(err)
		}
		args := []string{"--dir", dir, "--ui-dir", dir}
		if tc.cmd.Name() != "flint:make:field" {
			args = append(args, "--auth=host")
		}
		_, err := runCommand(t, tc.cmd, append(args, "Sales")...)
		if err == nil || !strings.Contains(err.Error(), "--force") {
			t.Fatalf("%s did not detect %s: %v", tc.cmd.Name(), editor, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "sales.go")); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s left a partial server declaration: %v", tc.cmd.Name(), err)
		}
		assertGeneratedSource(t, editor, "existing file")
	}
}

func TestMakeGoSourcesAvoidBuildConstraints(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		cmd        laravel.Command
		name, stem string
		client     bool
	}{
		{commands.MakeFieldCommand("react"), "AbTest", "ab_test", true},
		{commands.MakeWidgetCommand("vue", false), "ReportWindows", "report_windows", true},
		{commands.MakePageCommand("react", false), "UsageLinux", "usage_linux", true},
		{commands.MakeModuleCommand(false), "StockArm64", "stock_arm64", false},
		{commands.MakeResourceCommand(), "ProductTest", "product_test", false},
	} {
		dir := t.TempDir()
		args := []string{"--dir", dir}
		if tc.client {
			args = append(args, "--ui-dir", dir)
			if tc.cmd.Name() != "flint:make:field" {
				args = append(args, "--auth=host")
			}
		}
		if _, err := runCommand(t, tc.cmd, append(args, tc.name)...); err != nil {
			t.Fatal(err)
		}
		expected := []string{"func " + tc.name}
		if tc.name == "AbTest" {
			expected = append(expected, `AbTestFieldFor("ab_test",`)
			if _, err := runCommand(t, tc.cmd, append(args, "AbTestFlint")...); err != nil {
				t.Fatal(err)
			}
			assertGeneratedSource(t, filepath.Join(dir, "ab_test_flint.go"), "func AbTestFlint")
		}
		assertGeneratedSource(t, filepath.Join(dir, tc.stem+"__flint.go"), expected...)
	}
}

func TestMakeComponentRestoresOriginalOnClientError(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	goFile := filepath.Join(dir, "sales.go")
	if err := os.WriteFile(goFile, []byte("host customization"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A directory cannot be replaced even by --force.
	if err := os.Mkdir(filepath.Join(dir, "SalesField.tsx"), 0o700); err != nil {
		t.Fatal(err)
	}
	_, err := runCommand(t, commands.MakeFieldCommand("react"), "--dir", dir, "--ui-dir", dir, "--force", "Sales")
	if err == nil || !strings.Contains(err.Error(), "SalesField.tsx") {
		t.Fatalf("unexpected generation result: %v", err)
	}
	assertGeneratedSource(t, goFile, "host customization")
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 2 {
		t.Fatalf("unexpected files after rollback: %v, %v", entries, err)
	}
}

func TestMakePageUsesDiscoverableComponentPath(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, component := range []string{"../Escaped", "Dashboard/../../Escaped", "Flint/Reserved", ".hidden/Page"} {
		_, err := runCommand(t, commands.MakePageCommand("", false),
			"--auth=panel", "--dir", dir, "--ui-dir", dir, "--component", component, "Home")
		if err == nil || !strings.Contains(err.Error(), "component") {
			t.Fatalf("invalid component %q returned %v", component, err)
		}
	}
	_, err := runCommand(t, commands.MakePageCommand("", false),
		"--auth=panel", "--dir", dir, "--ui-dir", dir, "--component", "Host/Overview", "Home")
	if err != nil {
		t.Fatal(err)
	}
	assertGeneratedSource(t, filepath.Join(dir, "home.go"), `Component: "Host/Overview"`)
	assertGeneratedSource(t, filepath.Join(dir, "Host", "Overview.tsx"), "hint={data.updatedAt}")
}

func assertGeneratedSource(t *testing.T, path string, expected ...string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range expected {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("%s missing %q:\n%s", path, want, raw)
		}
	}
}

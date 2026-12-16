package flint_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/internal/commands"
)

func TestArtisanCLICommandsDiscoveryDoctorAndGeneratedCodeCompilation(t *testing.T) {
	client := newSettingsClient(t, flint.Dashboard(), flint.Settings(), flint.Locale())

	// 1. Generators and diagnostics are discoverable via Laravel's command list.
	list := client.Command("list").AssertSuccessful().Stdout
	for _, name := range []string{
		"flint:make:resource",
		"flint:make:page",
		"flint:make:module",
		"flint:make:widget",
		"flint:make:field",
		"flint:doctor",
	} {
		if !strings.Contains(list, name) {
			t.Fatalf("expected command %q in list output:\n%s", name, list)
		}
	}

	// 2. flint:doctor warns about pending migrations before migrate, then passes cleanly after migrate.
	beforeRaw := client.Command("flint:doctor --json").AssertSuccessful().Stdout
	var before commands.DoctorReport
	if err := json.Unmarshal([]byte(beforeRaw), &before); err != nil {
		t.Fatalf("decode doctor JSON before migrate: %v\n%s", err, beforeRaw)
	}
	if !before.OK || before.Summary.Warn == 0 {
		t.Fatalf("expected OK report with pending-migration warning before migrate, got %+v", before)
	}

	client.Command("migrate --force").AssertSuccessful()

	afterRaw := client.Command("flint:doctor --json").AssertSuccessful().Stdout
	var after commands.DoctorReport
	if err := json.Unmarshal([]byte(afterRaw), &after); err != nil {
		t.Fatalf("decode doctor JSON after migrate: %v\n%s", err, afterRaw)
	}
	if !after.OK || after.Summary.Fail != 0 || after.Summary.Warn != 0 {
		t.Fatalf("expected completely clean doctor report after migrate, got %+v", after)
	}

	// Text mode also succeeds cleanly.
	textOut := client.Command("flint:doctor").AssertSuccessful().Stdout
	if !strings.Contains(textOut, "Flint Doctor") || !strings.Contains(textOut, "0 fail") {
		t.Fatalf("unexpected text doctor output:\n%s", textOut)
	}

	// 3. Compile all generators together and boot the resource with the real panel.
	outDir := filepath.Join(t.TempDir(), "generatedpanel")
	uiDir := filepath.Join(t.TempDir(), "ui")

	client.Command(fmt.Sprintf("flint:make:resource --dir=%s --pkg=generatedpanel Invoice", outDir)).AssertSuccessful()
	client.Command(fmt.Sprintf(
		"flint:make:page --dir=%s --pkg=generatedpanel --ui-dir=%s --client=react Reports/Revenue",
		outDir, uiDir,
	)).AssertSuccessful()
	client.Command(fmt.Sprintf("flint:make:module --dir=%s --pkg=generatedpanel Billing", outDir)).AssertSuccessful()
	client.Command(fmt.Sprintf(
		"flint:make:widget --dir=%s --pkg=generatedpanel --ui-dir=%s --client=vue RevenuePulse",
		outDir, uiDir,
	)).AssertSuccessful()
	client.Command(fmt.Sprintf(
		"flint:make:field --dir=%s --pkg=generatedpanel --ui-dir=%s StockCode",
		outDir, uiDir,
	)).AssertSuccessful()

	smokeTest := filepath.Join(outDir, "generated_test.go")
	if err := os.WriteFile(smokeTest, []byte(generatedRegistrationTest), 0o600); err != nil {
		t.Fatal(err)
	}
	goFiles := []string{
		filepath.Join(outDir, "invoice.go"),
		filepath.Join(outDir, "revenue.go"),
		filepath.Join(outDir, "billing.go"),
		filepath.Join(outDir, "revenue_pulse.go"),
		filepath.Join(outDir, "stock_code.go"),
		smokeTest,
	}
	args := append([]string{"test", "-mod=readonly"}, goFiles...)
	cmd := exec.CommandContext(t.Context(), "go", args...)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated Go files failed to compile or register:\n%s\nerr: %v", output, err)
	}
}

const generatedRegistrationTest = `package generatedpanel

import (
	"context"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
)

func TestRegistration(t *testing.T) {
	field := StockCodeField()
	if field.Key != "stock_code" || field.Component != "app.field.stock-code" || !field.Create || !field.Update {
		t.Fatalf("unexpected field: %+v", field)
	}
	panel := flint.New(flint.Config{
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) {
			return flint.Principal{}, false, nil
		},
		Authorize: func(context.Context, flint.Principal) error { return nil },
	}, flint.CRUD(InvoiceResource()), flint.Access(), BillingModule())
	app, err := laravel.New(laravel.Options{
		Env: config.NewEnv(map[string]string{"APP_ENV": "testing"}), Packages: []laravel.Package{panel},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
}
`

package commands_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"github.com/assurrussa/flint/internal/commands"
)

func runCommand(t *testing.T, cmd laravel.Command, rawArgs ...string) (string, error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	out := console.New(strings.NewReader(""), &stdout, &stderr)

	fs := flag.NewFlagSet(cmd.Name(), flag.ContinueOnError)
	fs.SetOutput(&stderr)
	if flagged, ok := cmd.(interface{ Flags(flags *flag.FlagSet) }); ok {
		flagged.Flags(fs)
	}
	if err := fs.Parse(rawArgs); err != nil {
		return "", err
	}
	out.Args = fs.Args()

	err := cmd.Run(t.Context(), out)
	return stdout.String(), err
}

func TestMakeResourceGeneratesFormattedGoAndProtectsOverwrite(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	out, err := runCommand(t, commands.MakeResourceCommand(), "--dir", dir, "--pkg", "catalog", "OrderItem")
	if err != nil {
		t.Fatalf("make:resource failed: %v", err)
	}
	if !strings.Contains(out, "OrderItemResource") {
		t.Fatalf("unexpected output: %s", out)
	}

	assertGeneratedSource(t, filepath.Join(dir, "order_item_test.go"),
		"func TestOrderItemResourceDeniesUnassignedStaff", `app.Get("/admin/order-items").AssertForbidden()`)
	target := filepath.Join(dir, "order_item.go")
	body, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read generated resource: %v", err)
	}
	src := string(body)
	for _, want := range []string{
		"package catalog",
		"type OrderItem struct",
		`return "order_items"`,
		`Key:   "order-items"`,
		`Title: "Order items"`,
		"func OrderItemResource() flint.Registration",
		"return resource.ErrForbidden",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("generated resource missing %q:\n%s", want, src)
		}
	}

	// Second call without --force must fail cleanly.
	if _, err := runCommand(t, commands.MakeResourceCommand(), "--dir", dir, "--pkg", "catalog", "OrderItem"); err == nil {
		t.Fatal("expected duplicate file error without --force")
	}

	// With --force and explicit --key / --table it overwrites cleanly.
	if _, err := runCommand(
		t, commands.MakeResourceCommand(),
		"--dir", dir, "--pkg", "catalog", "--key", "line-items", "--table", "sales_items", "--force", "OrderItem",
	); err != nil {
		t.Fatalf("make:resource --force failed: %v", err)
	}
	updated, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read overwritten resource: %v", err)
	}
	if !strings.Contains(string(updated), `Key:   "line-items"`) || !strings.Contains(string(updated), `return "sales_items"`) {
		t.Fatalf("overwritten resource missing custom key/table:\n%s", updated)
	}
}

func TestMakeResourceProtectsExistingTest(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "invoice_test.go")
	const custom = "package catalog\n\n// Host regression test.\n"
	if err := os.WriteFile(path, []byte(custom), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := runCommand(t, commands.MakeResourceCommand(), "--dir", dir, "--pkg", "catalog", "Invoice")
	if err == nil || !strings.Contains(err.Error(), "invoice_test.go") {
		t.Fatalf("expected a test file collision, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "invoice.go")); !os.IsNotExist(err) {
		t.Fatal("generator wrote half a resource")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != custom {
		t.Fatal("generator overwrote the host test")
	}
}

func TestMakeResourceExistingModel(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	run := func(ref string, flags ...string) error {
		args := append([]string{"--dir", dir, "--model", ref}, flags...)
		_, err := runCommand(t, commands.MakeResourceCommand(), append(args, "Inventory")...)
		return err
	}
	for _, ref := range []string{
		"Product", ".Product", "../models.Product", "example.com/shop/models.product",
		"example.com/shop/models.Product[X]", "example.com/shop/models.", "example.com/shop/models.\"",
	} {
		if err := run(ref); err == nil || !strings.Contains(err.Error(), "--model") {
			t.Fatalf("invalid model %q returned %v", ref, err)
		}
	}
	const ref = "example.com/shop/v2.Product"
	if err := run(ref, "--table", "another_table"); err == nil || !strings.Contains(err.Error(), "--table") {
		t.Fatalf("conflicting table mapping returned %v", err)
	}
	if err := run(ref); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "inventory.go")
	assertGeneratedSource(t, path, `models "example.com/shop/v2"`, "func InventoryResource(",
		"configure func(*flint.Resource[models.Product])", "flint.Resource[models.Product]",
		"fields []flint.Field", "concurrency flint.Concurrency")
	body, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(body), "struct {") || strings.Contains(string(body), "TableName(") {
		t.Fatalf("unexpected model declaration (%v):\n%s", err, body)
	}
}

func TestMakeModuleHostPolicy(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if _, err := runCommand(t, commands.MakeModuleCommand(false), "--dir", dir, "--auth", "none", "Catalog"); err == nil {
		t.Fatal("accepted unknown authorization mode")
	}
	out, err := runCommand(t, commands.MakeModuleCommand(false), "--dir", dir, "--auth", "host", "Catalog")
	if err != nil || strings.Contains(out, "access.Module") || !strings.Contains(out, "CatalogModule(authorize)") {
		t.Fatalf("unexpected host module output: %q, %v", out, err)
	}
	assertGeneratedSource(t, filepath.Join(dir, "catalog.go"), "func CatalogModule(authorize func(*web.Request) error)",
		"return resource.ErrForbidden", "Policy(authorize)")
}

func TestMakePageGeneratesGoAndReactOrVueScreens(t *testing.T) {
	t.Parallel()

	for _, client := range []string{commands.ClientReact, commands.ClientVue} {
		t.Run(client, func(t *testing.T) {
			t.Parallel()
			goDir := filepath.Join(t.TempDir(), "pages")
			uiDir := filepath.Join(t.TempDir(), "ui-pages")

			_, err := runCommand(
				t, commands.MakePageCommand(client, false),
				"--auth=panel", "--dir", goDir, "--ui-dir", uiDir, "Reports/SalesOverview",
			)
			if err != nil {
				t.Fatalf("make:page %s failed: %v", client, err)
			}

			goFile := filepath.Join(goDir, "sales_overview.go")
			goBytes, err := os.ReadFile(goFile)
			if err != nil {
				t.Fatalf("read generated Go page: %v", err)
			}
			goSrc := string(goBytes)
			for _, want := range []string{
				"package pages",
				"type SalesOverviewData struct",
				"func SalesOverviewPage(api ...flint.Route) flint.Module",
				`ID:        "app.reports-sales-overview"`,
				`Path:      "/reports/sales-overview"`,
				`Component: "Reports/SalesOverview"`,
			} {
				if !strings.Contains(goSrc, want) {
					t.Fatalf("generated Go page missing %q:\n%s", want, goSrc)
				}
			}

			ext := ".tsx"
			wantImport := "@assurrussa/flint-react"
			if client == commands.ClientVue {
				ext = ".vue"
				wantImport = "@assurrussa/flint-vue"
			}
			uiFile := filepath.Join(uiDir, "Reports", "SalesOverview"+ext)
			uiBytes, err := os.ReadFile(uiFile)
			if err != nil {
				t.Fatalf("read generated %s page: %v", client, err)
			}
			uiSrc := string(uiBytes)
			for _, want := range []string{wantImport, "PageHeader", "Panel", "Alert", "Button", "useLocale", "SalesOverviewData"} {
				if !strings.Contains(uiSrc, want) {
					t.Fatalf("generated %s page missing %q:\n%s", client, want, uiSrc)
				}
			}
		})
	}
}

func TestMakeModuleGeneratesDecentralizedModule(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	_, err := runCommand(t, commands.MakeModuleCommand(false), "--dir", dir, "--pkg", "billing", "InvoiceAudit")
	if err != nil {
		t.Fatalf("make:module failed: %v", err)
	}
	body, err := os.ReadFile(filepath.Join(dir, "invoice_audit.go"))
	if err != nil {
		t.Fatalf("read generated module: %v", err)
	}
	src := string(body)
	for _, want := range []string{
		"package billing",
		"func InvoiceAuditModule() flint.Module",
		`const id = "app.invoice-audit"`,
		`Can("app.invoice-audit.view")`,
		"Renders(flint.InfoPage).Menu(id, title)",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("generated module missing %q:\n%s", want, src)
		}
	}

	if _, err := runCommand(
		t, commands.MakeModuleCommand(false), "--dir", dir, "--id", "flint.reserved", "Reserved",
	); err == nil {
		t.Fatal("expected reserved flint.* module ID error")
	}
}

func TestMakeWidgetGeneratesGoAndClientComponents(t *testing.T) {
	t.Parallel()

	for _, client := range []string{commands.ClientReact, commands.ClientVue} {
		t.Run(client, func(t *testing.T) {
			t.Parallel()
			goDir := filepath.Join(t.TempDir(), "widgets")
			uiDir := filepath.Join(t.TempDir(), "ui-widgets")

			_, err := runCommand(
				t, commands.MakeWidgetCommand(client, false),
				"--auth=panel", "--dir", goDir, "--ui-dir", uiDir, "RevenuePulse",
			)
			if err != nil {
				t.Fatalf("make:widget %s failed: %v", client, err)
			}

			goBytes, err := os.ReadFile(filepath.Join(goDir, "revenue_pulse.go"))
			if err != nil {
				t.Fatalf("read generated Go widget: %v", err)
			}
			goSrc := string(goBytes)
			for _, want := range []string{
				"package widgets",
				"type RevenuePulseData struct",
				"dashboard.Custom[RevenuePulseData](",
				`"revenue-pulse"`,
				`"app.widget.revenue-pulse"`,
			} {
				if !strings.Contains(goSrc, want) {
					t.Fatalf("generated Go widget missing %q:\n%s", want, goSrc)
				}
			}

			ext := ".tsx"
			if client == commands.ClientVue {
				ext = ".vue"
			}
			uiBytes, err := os.ReadFile(filepath.Join(uiDir, "RevenuePulseWidget"+ext))
			if err != nil {
				t.Fatalf("read generated %s widget: %v", client, err)
			}
			if !strings.Contains(string(uiBytes), "CustomWidgetProps") {
				t.Fatalf("generated %s widget missing CustomWidgetProps:\n%s", client, uiBytes)
			}
		})
	}
}

func TestDoctorDetectsMissingManifestComponentsAndProductionHotFile(t *testing.T) {
	t.Parallel()
	hotFile := filepath.Join(t.TempDir(), "hot")
	if err := os.WriteFile(hotFile, []byte("http://127.0.0.1:5173\n"), 0o600); err != nil {
		t.Fatalf("write hot file: %v", err)
	}

	snapshot := commands.DoctorSnapshot{
		Client:         commands.ClientReact,
		Contract:       9,
		BundleVersion:  "flint:react:test",
		BasePath:       "/admin",
		TablePrefix:    "flint_",
		AppEnv:         "production",
		ViteConfigured: true,
		ViteHotFile:    hotFile,
		Modules:        []string{"flint.dashboard"},
		ManifestPages:  []string{"Flint/Dashboard"},
		RequiredPages:  map[string]string{"Flint/Dashboard": "flint.dashboard", "Custom/Missing": "app.custom"},
		RequiredSlots:  map[string]string{"app.missing-slot": "app.custom"},
		Resources: []commands.DoctorResource{
			{Key: "products", FieldCount: 3, CustomComponents: []string{"app.money"}},
		},
	}

	raw, err := runCommand(t, commands.DoctorCommand(snapshot), "--json")
	var exitErr *console.ExitError
	if !errors.As(err, &exitErr) || exitErr.Code != 1 {
		t.Fatalf("expected ExitError(1) on failing doctor report, got %v", err)
	}

	var report commands.DoctorReport
	if decodeErr := json.Unmarshal([]byte(raw), &report); decodeErr != nil {
		t.Fatalf("decode doctor JSON: %v\nraw:\n%s", decodeErr, raw)
	}
	if report.OK || report.Summary.Fail < 2 {
		t.Fatalf("expected failing report with >=2 failures, got %+v", report.Summary)
	}
}

func TestMakeModulePreservesAuthorizationChoice(t *testing.T) {
	for _, hasAccess := range []bool{false, true} {
		for _, mode := range []string{"host", "rbac"} {
			dir := filepath.Join(t.TempDir(), "reports")
			out, err := runCommand(t, commands.MakeModuleCommand(hasAccess), "--dir", dir, "--auth", mode, "Sales")
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out, "--auth=host") != (!hasAccess && mode == "rbac") ||
				strings.Contains(out, "SalesModule(authorize)") != (mode == "host") {
				t.Fatalf("hasAccess=%t mode=%s: %s", hasAccess, mode, out)
			}
		}
	}
}

func TestMakeActionTargetsResourceActions(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cmd := commands.MakeActionCommand()
	if strings.Contains(cmd.Description(), "ModelOptions") ||
		!strings.Contains(cmd.Description(), "flint.Resource[YourModel].Actions") {
		t.Fatalf("unexpected description: %q", cmd.Description())
	}

	out, err := runCommand(t, cmd, "--dir", dir, "--pkg", "actions", "--form", "--danger", "ApproveOrder")
	if err != nil {
		t.Fatalf("make:action failed: %v", err)
	}
	if strings.Contains(out, "ModelOptions") || !strings.Contains(out, "flint.Resource[YourModel].Actions") {
		t.Fatalf("unexpected make:action output: %s", out)
	}
	body, err := os.ReadFile(filepath.Join(dir, "approve_order_action.go"))
	if err != nil {
		t.Fatalf("read generated action: %v", err)
	}
	src := string(body)
	if strings.Contains(src, "ModelOptions") || !strings.Contains(src, "flint.Resource[YourModel].Actions") {
		t.Fatalf("generated action should reference flint.Resource[YourModel].Actions:\n%s", src)
	}
}

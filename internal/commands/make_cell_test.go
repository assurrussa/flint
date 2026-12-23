package commands_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/assurrussa/flint/internal/commands"
)

func TestMakeCellCommandGeneratesGoReactAndVue(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	out, err := runCommand(t, commands.MakeCellCommand("react"), "--client=both", "OrderStatus")
	if err != nil {
		t.Fatalf("flint:make:cell failed: %v", err)
	}
	if !strings.Contains(out, "app.cell.order-status") || !strings.Contains(out, "cellsDir: './cells'") {
		t.Fatalf("unexpected make:cell output:\n%s", out)
	}

	goSrc, err := os.ReadFile(filepath.Join(dir, "internal/panel/cells/order_status.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(goSrc), `fields.DisplayComponent("app.cell.order-status")`) {
		t.Fatalf("unexpected Go cell file:\n%s", goSrc)
	}

	reactSrc, err := os.ReadFile(filepath.Join(dir, "flint-ui/react/cells/OrderStatusCell.tsx"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(reactSrc), "FieldDisplayProps") {
		t.Fatalf("unexpected React cell file:\n%s", reactSrc)
	}

	vueSrc, err := os.ReadFile(filepath.Join(dir, "flint-ui/vue/cells/OrderStatusCell.vue"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(vueSrc), "FieldDisplayProps") ||
		!strings.Contains(string(vueSrc), "{{ props.value == null ? '—' : String(props.value) }}") {
		t.Fatalf("unexpected Vue cell file:\n%s", vueSrc)
	}

	// Verify --index-only generates fields.IndexComponent.
	_, err = runCommand(t, commands.MakeCellCommand("react"), "--index-only", "PriceBadge")
	if err != nil {
		t.Fatalf("flint:make:cell --index-only failed: %v", err)
	}
	indexGoSrc, err := os.ReadFile(filepath.Join(dir, "internal/panel/cells/price_badge.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(indexGoSrc), `fields.IndexComponent("app.cell.price-badge")`) {
		t.Fatalf("expected fields.IndexComponent in Go file:\n%s", indexGoSrc)
	}
}

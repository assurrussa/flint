//go:build !flintfast

package commands_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/assurrussa/flint/internal/commands"
)

func TestMakeResourceColumnNames(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("GOWORK", "off")
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) string {
		t.Helper()
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	write("go.mod", "module example.test/shop\n\ngo 1.27.5\n")
	const original = "package shop\n type Invoice struct { ID int64; Title string `db:\"subject\"`; " +
		"Secret string `db:\"-\"`; Revision int64; Customer *Invoice `model:\"belongs_to\"` }"
	write("invoice.go", original)
	file := filepath.Join("resources", "invoice_columns_gen.go")
	run := func(flag string, ok bool) string {
		t.Helper()
		out, err := runCommand(t, commands.MakeResourceCommand(), "--dir=resources",
			"--model=example.test/shop.Invoice", "--revision-column=revision", flag, "Invoice")
		if (err == nil) != ok {
			t.Fatalf("%s: %v, %s", flag, err, out)
		}
		return out
	}
	const check = "--check-columns"
	const generate = "--generate-columns"
	run(check, false)
	if _, err := os.Stat("resources"); !os.IsNotExist(err) {
		t.Fatal("check created directory")
	}
	run(generate, true)
	first := read(file)
	if !strings.Contains(first, `Title: "subject"`) || strings.Contains(first, "Secret") ||
		strings.Contains(first, "Revision") || strings.Contains(first, "Customer") || strings.Contains(first, "ID ") {
		t.Fatal(first)
	}
	run(generate, true)
	run(check, true)
	if read(file) != first {
		t.Fatal("unstable generation")
	}
	write("invoice.go", strings.Replace(original, "Title", "Heading", 1))
	if out := run("--suggest", true); !strings.Contains(out, "Invoice.Heading (string) -> subject") {
		t.Fatal(out)
	}
	run(check, false)
	if read(file) != first {
		t.Fatal("check changed stale names")
	}
	run(generate, true)
	run(check, true)
	write("resources/fields_test.go", `package resources
import "testing"
func TestNames(t *testing.T) {
    if InvoiceColumns.Heading != "subject" { t.Fatal(InvoiceColumns) }
}
`)
	if out, err := exec.CommandContext(t.Context(), "go", "test", "./resources").CombinedOutput(); err != nil {
		t.Fatalf("generated package: %s: %v", out, err)
	}
	for _, data := range []string{read(file) + "// app edit\n", "package resources\n"} {
		write(file, data)
		run(check, false)
		run(generate, false)
		if read(file) != data {
			t.Fatal("changed user file")
		}
	}
}

package commands_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/assurrussa/flint/internal/commands"
)

func TestMakeResourceSuggestedFields(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "panel")
	flags := []string{"--dir", dir, "--model", modelsPackage + ".Invoice", "--revision-column=row_version"}
	run := func(extra ...string) (string, error) {
		args := append(append([]string{}, flags...), extra...)
		return runCommand(t, commands.MakeResourceCommand(), append(args, "Billing")...)
	}
	out, err := run("--suggest")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"// Invoice.Title (string) -> subject", "// Invoice.Amount (numeric.Decimal) -> amount",
		"// Invoice.Paid (bool) -> paid", "// Invoice.PostedAt (*clock.Time) -> posted_at",
		`fields.Text("subject", "Subject", fields.Sortable())`,
		`fields.Boolean("paid", "Paid", fields.Filterable())`,
		`fields.Date("issued_on", "Issued on"`, `fields.DateTime("posted_at", "Posted at"`,
		`fields.Float("rate"`, `fields.Integer("seats"`, `fields.Decimal("amount"`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in suggested fields:\n%s", want, out)
		}
	}
	for _, ignored := range []string{`"id"`, `"secret"`, `"title"`, `"row_version"`} {
		if strings.Contains(out, ignored) {
			t.Fatalf("unexpected %q in suggestions:\n%s", ignored, out)
		}
	}
	if _, err = os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("preview created output: %v", err)
	}
	out, err = run("--fields=paid, subject")
	if err != nil || !strings.Contains(out, "BillingResource()") || !strings.Contains(out, "Access is denied") {
		t.Fatalf("create resource: %v, %s", err, out)
	}
	file := filepath.Join(dir, "billing.go")
	assertGeneratedSource(t, file, "flint.ModelOptions[models.Invoice]", "return resource.ErrForbidden",
		`RevisionColumn: "row_version"`, `fields.Boolean("paid"`, `fields.Text("subject"`)
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	if strings.Contains(src, "internal") || strings.Contains(src, "amount") ||
		strings.Contains(src, "fields.Editable()") || strings.Index(src, "paid") > strings.Index(src, "subject") {
		t.Fatalf("unexpected field list or order:\n%s", src)
	}
	if _, err = run("--fields=amount"); err == nil {
		t.Fatal("overwrote an existing resource")
	}
	if _, err = run("--fields=unknown", "--force"); err == nil {
		t.Fatal("accepted an unknown column")
	}
	assertGeneratedSource(t, file, `fields.Boolean("paid"`)
}

func TestMakeResourceRejectsInvalidFieldSelections(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "panel")
	model := "--model=" + modelsPackage + ".Invoice"
	for _, args := range [][]string{
		{"--suggest"},
		{"--generate-columns"},
		{model, "--check-columns", "--generate-columns"},
		{model, "--generate-columns", "--suggest"},
		{model, "--force", "--generate-columns"},
		{model, "--check-columns", "--force"},
		{"--fields=paid"},
		{model, "--fields="},
		{model, "--fields=paid,paid"},
		{model, "--fields=paid,"},
		{model, "--fields=*"},
		{model, "--fields=id"},
		{model, "--fields=title"},
		{model, "--fields=secret"},
		{model, "--fields=row_version", "--revision-column=row_version"},
		{model, "--fields=paid;drop"},
		{"--model=" + modelsPackage + ".Missing", "--suggest"},
		{"--model=app/missing.Post", "--suggest"},
		{"--model=github.com/assurrussa/flint/examples/laravel-resource/models.Product", "--fields=category"},
	} {
		cmd := append([]string{"--dir", dir}, args...)
		if _, err := runCommand(t, commands.MakeResourceCommand(), append(cmd, "Billing")...); err == nil {
			t.Errorf("accepted %q", args)
		}
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("invalid flags created output: %v", err)
	}
}

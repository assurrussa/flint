//nolint:testpackage // Covers the registered renderer and effective template filesystem.
package adminauth

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"go.laravel.com/db"
)

func TestAuthMailTemplatesValidateOverridesAndEscapeValues(t *testing.T) {
	invalid := fstest.MapFS{
		"ru/code/subject.tmpl": &fstest.MapFile{Data: []byte("{{.Typo}}")},
	}
	if _, err := (Settings{Templates: invalid}).PrepareTemplates(); err == nil || !strings.Contains(err.Error(), "ru/code") {
		t.Fatalf("template error must name locale and kind: %v", err)
	}
	unavailable := fstest.MapFS{
		"en/code/subject.tmpl": &fstest.MapFile{Data: []byte("{{.Link}}")},
	}
	if _, err := (Settings{Templates: unavailable}).PrepareTemplates(); err == nil || !strings.Contains(err.Error(), "en/code") {
		t.Fatalf("registration should reject an empty subject for an actual code message: %v", err)
	}
	override := fstest.MapFS{
		"en/code/subject.tmpl": &fstest.MapFile{Data: []byte("{{.Brand}}\r\nVerification")},
	}
	settings, err := (Settings{Templates: override}).PrepareTemplates()
	if err != nil {
		t.Fatal(err)
	}
	message, err := renderMail(settings.mailCatalog.en, "code", MailData{Brand: "<b>Brand</b>", Code: "001234"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(message.Subject, "\r\n") || !strings.Contains(message.HTML, "&lt;b&gt;Brand&lt;/b&gt;") ||
		!strings.Contains(message.Text, "001234") {
		t.Fatal("rendered mail did not safely merge the host override and built-in parts")
	}
}

func TestEmailCodeKeepsItsLengthAfterConfigurationChanges(t *testing.T) {
	mailer := &securityTestMailer{}
	settings := Settings{Mail: mailer, EmailDigits: 8}
	_, ctx, account := setupSecurityTest(t, settings)
	const newEmail = "replacement@example.test"
	if err := StartEmailChange(ctx, settings, account, securityTestPassword, "", newEmail); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		processSecurityDelivery(t, ctx, mailer)
	}
	var code string
	for _, delivery := range mailer.delivered {
		if delivery.Event == "email_change_code" {
			code = strings.TrimSuffix(strings.TrimPrefix(delivery.Text, "Your Flint confirmation code is "), ".")
		}
	}
	if len(code) != 8 || strings.Trim(code, "0123456789") != "" {
		t.Fatal("expected an eight-digit email confirmation")
	}
	settings.EmailDigits = 6
	if err := ConfirmEmailChange(ctx, settings, account, code); err != nil {
		t.Fatal(err)
	}
}

func TestAdminCodeDeliveryLimitsSurviveWorkerHandoffAndNewChallenges(t *testing.T) {
	mailer := &securityTestMailer{}
	settings := Settings{Mail: mailer}
	_, ctx, account := setupSecurityTest(t, settings)
	const replacement = "second-address@example.test"
	if err := StartEmailChange(ctx, settings, account, securityTestPassword, "", replacement); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		processSecurityDelivery(t, ctx, mailer)
	}
	if err := StartEmailChange(ctx, settings, account, securityTestPassword, "", replacement); !errors.Is(err, ErrSendLimited) {
		t.Fatalf("handoff must preserve cooldown, got %v", err)
	}

	proof := stableProofID(account, "email_change")
	for range 2 {
		if _, err := securityTableQuery(ctx, AdminProofs).WhereEq("id", proof).
			Update(ctx, db.Values{codeLastSentField: time.Now().Add(-codeResendDelay).UnixMilli()}); err != nil {
			t.Fatal(err)
		}
		if err := StartEmailChange(ctx, settings, account, securityTestPassword, "", replacement); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := securityTableQuery(ctx, AdminProofs).WhereEq("id", proof).Delete(ctx); err != nil {
		t.Fatal(err)
	}
	if err := StartEmailChange(ctx, settings, account, securityTestPassword, "", replacement); !errors.Is(err, ErrSendLimited) {
		t.Fatalf("a new challenge must respect the recipient window, got %v", err)
	}
}

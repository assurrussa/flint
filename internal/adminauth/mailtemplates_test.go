//nolint:testpackage // Covers the registered renderer and effective template filesystem.
package adminauth

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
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
	client := laraveltest.New(t, laravel.Options{Register: func(r *laravel.Registrar) error {
		settings.RegisterMailViews(r)
		return nil
	}})
	message, err := renderMail(client.Context(), panelMailViews, "en", "code", MailData{Brand: "<b>Brand</b>", Code: "001234"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(message.Subject, "\r\n") || !strings.Contains(message.HTML, "&lt;b&gt;Brand&lt;/b&gt;") ||
		!strings.Contains(message.Text, "001234") {
		t.Fatal("rendered mail did not safely merge the host override and built-in parts")
	}
}

func TestPasswordResetTemplateValidationUsesConfiguredLifetime(t *testing.T) {
	settings := Settings{PasswordResetMinutes: 30, Templates: fstest.MapFS{
		"en/password_reset/txt.tmpl": &fstest.MapFile{Data: []byte(`{{if eq .ValidMinutes 30}}{{.Typo}}{{else}}Reset{{end}}`)},
	}}
	if _, err := settings.PrepareTemplates(); err == nil || !strings.Contains(err.Error(), "en/password_reset") {
		t.Fatalf("preflight should render with the configured lifetime: %v", err)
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

func TestPasswordResetKeepsItsLifetimeAndRendersManualLink(t *testing.T) {
	for _, tc := range []struct {
		language, validity, singleUse  string
		configuredMinutes, wantMinutes int
	}{
		{"en", "60 minutes", "once with either", 0, 60},
		{"ru", "17 мин.", "один раз", 17, 17},
	} {
		t.Run(tc.language, func(t *testing.T) {
			mailer := &securityTestMailer{}
			settings := Settings{Mail: mailer, PasswordResetMinutes: tc.configuredMinutes}
			_, ctx, account := setupSecurityTest(t, settings)
			ctx = WithMailPresentation(ctx, tc.language, "Flint")
			before := time.Now()
			if err := BeginReset(ctx, settings, account); err != nil {
				t.Fatal(err)
			}
			after := time.Now()
			id := stableProofID(account, "reset")
			proof, err := liveProof(ctx, account, id, "reset")
			if err != nil {
				t.Fatal(err)
			}
			wantTTL := time.Duration(tc.wantMinutes) * time.Minute
			if proof.ExpiresAt < before.Add(wantTTL).Unix() || proof.ExpiresAt > after.Add(wantTTL).Unix() {
				t.Fatal("persisted reset proof did not receive the configured lifetime")
			}
			settings.PasswordResetMinutes = 1
			if err := BeginReset(ctx, settings, account); err != nil {
				t.Fatal(err)
			}
			current, err := liveProof(ctx, account, id, "reset")
			if err != nil || current != proof {
				t.Fatalf("configuration change replaced an already issued proof: %v", err)
			}
			processSecurityDelivery(t, ctx, mailer)
			assertPasswordResetMail(t, mailer.delivered[0], proof.ExpiresAt, tc.validity, tc.singleUse)
		})
	}
}

func assertPasswordResetMail(t *testing.T, mail Delivery, expiry int64, validity, singleUse string) {
	t.Helper()
	if mail.ExpiresAt.Unix() != expiry {
		t.Fatal("reset email and proof have different expiry")
	}
	manualURL := "https://flint-auth.test" + ManualPasswordResetPath
	if !strings.Contains(mail.Text, manualURL+"\n") || !strings.Contains(mail.HTML, `href="`+manualURL+`"`) {
		t.Fatal("reset email must include a manual link without a bearer token")
	}
	for _, body := range []string{mail.Text, mail.HTML} {
		if !strings.Contains(body, validity) || !strings.Contains(body, singleUse) {
			t.Fatal("reset email must explain its configured lifetime and single use")
		}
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

func TestNativeAuthMailCanUseHostLaravelViewsWithoutDeliveryConfiguration(t *testing.T) {
	s, err := (Settings{Mail: &securityTestMailer{}}).PrepareTemplates()
	if err != nil {
		t.Fatal(err)
	}
	client := laraveltest.New(t, laravel.Options{
		Register: func(r *laravel.Registrar) error { s.RegisterMailViews(r); return nil },
		Views: fstest.MapFS{
			"vendor/flint-auth-mail/ru/code/subject.txt": {Data: []byte("{{.Brand | upper}}\nCode")},
			"vendor/flint-auth-mail/ru/code/body.html":   {Data: []byte("<p>{{.Code}} {{.Brand | upper}}</p>")},
			"vendor/flint-auth-mail/ru/code/body.txt":    {Data: []byte("код: {{.Code}} {{.Brand | upper}}")},
		},
	}, laraveltest.Env(map[string]string{"MAIL_FROM_ADDRESS": ""}))
	got, err := renderMail(client.Context(), panelMailViews, "ru", "code", MailData{Brand: "a < b", Code: "004567"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "A < B Code" || got.HTML != "<p>004567 A &lt; B</p>" || got.Text != "код: 004567 A < B" {
		t.Fatalf("native published views, subject or escaping lost: %+v", got)
	}
}

func TestNativeAuthMailRetainsLegacyPartialsAndLayouts(t *testing.T) {
	s, err := (Settings{Templates: fstest.MapFS{
		"en/partials/brand.html.tmpl": {Data: []byte(`{{define "stamp"}}<i>{{.Brand}}</i>{{end}}`)},
		"en/code/html.tmpl":           {Data: []byte(`<p>{{.Code}} {{template "stamp" .}}</p>`)},
		"en/layout.html.tmpl":         {Data: []byte(`<main>{{.Content}}</main><b>{{.Data.Brand}}</b>`)},
		"en/layout.txt.tmpl":          {Data: []byte(`Body[{{.Content}}] {{.Data.Brand}}`)},
		"en/code/txt.tmpl":            {Data: []byte(`{{.Code}}`)},
	}}).PrepareTemplates()
	if err != nil {
		t.Fatal(err)
	}
	client := laraveltest.New(t, laravel.Options{Register: func(r *laravel.Registrar) error { s.RegisterMailViews(r); return nil }})
	got, err := renderMail(client.Context(), panelMailViews, "en", "code", MailData{Brand: "A < B", Code: "004567"})
	if err != nil {
		t.Fatal(err)
	}
	if got.HTML != "<main><p>004567 <i>A &lt; B</i></p></main><b>A &lt; B</b>" || got.Text != "Body[004567] A < B" {
		t.Fatalf("changed legacy layout, partial or escaping: %+v", got)
	}
}

func TestRecipientLanguageSurvivesOutboxRestart(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	env := laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "mail.sqlite"),
		"APP_KEY":      crypt.GenerateKey(crypt.AES256CBC),
	})
	mailer := &securityTestMailer{}
	settings, err := (Settings{Mail: mailer, Templates: fstest.MapFS{
		"ru/code/subject.tmpl": &fstest.MapFile{Data: []byte("Код для {{.Brand}}")},
		"en/code/subject.tmpl": &fstest.MapFile{Data: []byte("Code for {{.Brand}}")},
	}}).PrepareTemplates()
	if err != nil {
		t.Fatal(err)
	}
	t.Run("enqueue", func(t *testing.T) {
		app := laraveltest.New(t, laravel.Options{
			Drivers: []db.Driver{sqlite.Driver}, Migrations: Migrations(),
			Register: func(r *laravel.Registrar) error {
				settings.RegisterMailViews(r)
				return nil
			},
		}, env)
		app.Command("migrate --force").AssertSuccessful()
		for _, lang := range []string{"ru-RU", "en"} {
			ctx := WithMailPresentation(app.Context(), lang, "Team")
			if _, err := EnqueueTemplate(ctx, settings, lang+"@example.test", "factor", "code",
				MailData{Code: "123456", ValidMinutes: 10}, true, time.Now().Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
		}
	})
	if len(mailer.delivered) != 0 {
		t.Fatal("mail sent before the worker started")
	}
	worker := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, env)
	ctx := WithMailPresentation(worker.Context(), "en", "Other")
	for range 2 {
		processSecurityDelivery(t, ctx, mailer)
	}
	expected := map[string]string{"en@example.test": "Code for Team", "ru-RU@example.test": "Код для Team"}
	for _, delivery := range mailer.delivered {
		if expected[delivery.To] != delivery.Subject || !strings.Contains(delivery.Text, "123456") {
			t.Fatal("worker replaced the recipient's language or template")
		}
		delete(expected, delivery.To)
	}
	if len(expected) != 0 {
		t.Fatal("missing localized delivery")
	}
}

func TestNativeAuthMailLifecycle(t *testing.T) {
	forEachSecurityDB(t, func(t *testing.T, dsn string, driver db.Driver) {
		t.Helper()
		for _, language := range []string{"en", "ru"} {
			t.Run(language, func(t *testing.T) { checkNativeAuthMailLifecycle(t, dsn, driver, language) })
		}
	})
}

func checkNativeAuthMailLifecycle(t *testing.T, dsn string, driver db.Driver, language string) {
	t.Helper()
	var deliveries []Delivery
	sender := receiptQueueSender{queueTestSender: queueTestSender{send: func(_ context.Context, delivery Delivery) error {
		deliveries = append(deliveries, delivery)
		if len(deliveries) == 1 {
			return ErrUnknownDelivery
		}
		return nil
	}}, receipt: strings.Repeat("1f", 16)}
	s := Settings{Mail: sender, EmailFactor: true, MFA: Required, PasswordResetMinutes: 23}
	_, ctx, account := setupSecurityDB(t, s, dsn, driver)
	ctx = WithMailPresentation(ctx, language, "Team < A")
	if _, err := configureFactor(ctx, account, FactorEmail, "", -1); err != nil {
		t.Fatal(err)
	}
	challenge, err := BeginFactor(ctx, account)
	if err != nil {
		t.Fatal(err)
	}
	if err := IssueCode(ctx, s, account, challenge, "factor", account.Email); err != nil {
		t.Fatal(err)
	}
	proof, err := liveProof(ctx, account, challenge, "factor")
	if err != nil {
		t.Fatal(err)
	}
	before := assertOutboxState(t, ctx, proof.DeliveryID, mailQueued, true)
	if len(deliveries) != 0 || strings.Contains(before.Payload.String, "Team") {
		t.Fatal("render sent directly or stored plaintext")
	}
	processSecurityDelivery(t, ctx, sender)
	assertOutboxState(t, ctx, proof.DeliveryID, mailReconciling, true)
	readyOutbox(t, ctx, proof.DeliveryID)
	processSecurityDelivery(t, ctx, sender)
	after := assertOutboxState(t, ctx, proof.DeliveryID, mailHandedOff, false)
	if len(deliveries) != 2 || deliveries[0] != deliveries[1] || deliveries[0].ID != proof.DeliveryID ||
		deliveries[0].ExpiresAt.Unix() != proof.ExpiresAt || after.Operation == "" || after.Operation != before.Operation ||
		after.ReceiptID.String != sender.receipt {
		t.Fatal("retry changed the delivery, expiry, operation or receipt")
	}
	first := deliveries[0]
	code := regexp.MustCompile(`\b[0-9]{6}\b`).FindString(first.Text)
	if code == "" || !strings.Contains(first.HTML, "Team &lt; A") || !strings.Contains(first.HTML, code) ||
		!strings.Contains(first.Text, "Team < A") || !first.Secret {
		t.Fatal("login message missing code, escaped brand or sensitivity")
	}
	if err := CompleteLogin(ctx, account, s, challenge, code); err != nil {
		t.Fatal(err)
	}
	if err := CompleteLogin(ctx, account, s, challenge, code); err == nil {
		t.Fatal("a consumed login code was accepted")
	}
	checkNativePasswordReset(t, ctx, account, s, language, func() []Delivery { return deliveries })
}

func checkNativePasswordReset(t *testing.T, ctx context.Context, account Account, s Settings, language string,
	delivered func() []Delivery,
) {
	t.Helper()
	if err := BeginReset(ctx, s, account); err != nil {
		t.Fatal(err)
	}
	reset, err := liveProof(ctx, account, stableProofID(account, "reset"), "reset")
	if err != nil {
		t.Fatal(err)
	}
	processSecurityDelivery(t, ctx, s.Mail)
	deliveries := delivered()
	if len(deliveries) != 3 || deliveries[2].ID != reset.DeliveryID || !deliveries[2].Secret {
		t.Fatal("unexpected reset delivery")
	}
	validity, singleUse := "23 minutes", "once with either"
	if language == "ru" {
		validity, singleUse = "23 мин.", "один раз"
	}
	assertPasswordResetMail(t, deliveries[2], reset.ExpiresAt, validity, singleUse)
	match := regexp.MustCompile(`#token=([[:alnum:]]+)`).FindStringSubmatch(deliveries[2].Text)
	if len(match) != 2 {
		t.Fatal("rendered reset link missing")
	}
	if err := CompleteReset(ctx, s, match[1], "test-after-native-mail"); err != nil {
		t.Fatal(err)
	}
	if err := CompleteReset(ctx, s, match[1], "test-after-native-mail-again"); err == nil {
		t.Fatal("a consumed reset link was accepted")
	}
	if _, ok, err := Authenticate(ctx, account.Email, "test-after-native-mail"); err != nil || !ok {
		t.Fatalf("login after reset: %v", err)
	}
}

func TestPublishedLegacyLayoutWorksAfterRemovingLegacyFiles(t *testing.T) {
	settings, err := (Settings{Templates: fstest.MapFS{
		"en/layout.html.tmpl": {Data: []byte(`<main>{{index . "Content"}}</main><footer>{{(index . "Data").Brand}}</footer>`)},
	}}).PrepareTemplates()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	cfg := laraveltest.Config()
	cfg.App.BasePath = root
	app := laraveltest.New(t, laravel.Options{Config: cfg, Register: func(r *laravel.Registrar) error {
		settings.RegisterMailViews(r)
		return nil
	}})
	app.Command("vendor:publish flint-auth-mail en.code.body").AssertSuccessful()
	next, err := (Settings{Mail: &securityTestMailer{}}).PrepareTemplates()
	if err != nil {
		t.Fatal(err)
	}
	app = laraveltest.New(t, laravel.Options{
		Config: cfg, Views: os.DirFS(filepath.Join(root, "resources", "views")),
		Register: func(r *laravel.Registrar) error { next.RegisterMailViews(r); return nil },
	})
	body, err := renderMail(app.Context(), panelMailViews, "en", "code", MailData{Brand: "A < B", Code: "001234"})
	if err != nil || !strings.Contains(body.HTML, "<main><p>Your A &lt; B confirmation code is <strong>001234") ||
		!strings.Contains(body.HTML, "<footer>A &lt; B</footer>") {
		t.Fatalf("published mail lost its legacy layout: %+v; %v", body, err)
	}
}

type badMailPartials struct{ fstest.MapFS }

func (f badMailPartials) ReadDir(name string) ([]fs.DirEntry, error) {
	if name == "ru/partials" {
		return nil, fs.ErrPermission
	}
	return f.MapFS.ReadDir(name)
}

func TestUnreadableLegacyPartialsFailRegistration(t *testing.T) {
	_, err := (Settings{Templates: badMailPartials{fstest.MapFS{}}}).PrepareTemplates()
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("wanted unreadable partials error, got %v", err)
	}
}

func TestLegacyMailLocalDefinitionsOverrideOnlyTheirOwnPartials(t *testing.T) {
	const local = `{{define "stamp"}}<b>local {{.Brand}}</b>{{end}}<p>{{.Code}} {{template "stamp" .}}</p>`
	s, err := (Settings{Templates: fstest.MapFS{
		"en/partials/stamp.html.tmpl": {Data: []byte(`{{define "stamp"}}<i>shared {{.Brand}}</i>{{end}}`)},
		"en/layout.html.tmpl":         {Data: []byte(`<footer>{{template "stamp" .Data}}</footer>{{.Content}}`)},
		"en/code/html.tmpl":           {Data: []byte(local)},
	}}).PrepareTemplates()
	if err != nil {
		t.Fatal(err)
	}
	app := laraveltest.New(t, laravel.Options{Register: func(r *laravel.Registrar) error { s.RegisterMailViews(r); return nil }})
	got, err := renderMail(app.Context(), panelMailViews, "en", "code", MailData{Brand: "A < B", Code: "004567"})
	if err != nil || got.HTML != "<footer><i>shared A &lt; B</i></footer><p>004567 <b>local A &lt; B</b></p>" {
		t.Fatalf("local override clobbered the layout or did not replace its partial: %q, %v", got.HTML, err)
	}
}

func TestInvitationMailUsesLaravelLayoutByDefault(t *testing.T) {
	s, err := (Settings{Mail: &securityTestMailer{}}).PrepareTemplates()
	if err != nil {
		t.Fatal(err)
	}
	app := laraveltest.New(t, laravel.Options{
		Register: func(r *laravel.Registrar) error { s.RegisterMailViews(r); return nil },
	})
	const link = "https://example.test/admin/auth/invitation/demo#proof=example"
	for language, label := range map[string]string{"en": "Set your password", "ru": "Задать пароль"} {
		t.Run(language, func(t *testing.T) {
			got, err := renderMail(app.Context(), panelMailViews, language, InvitationMailEvent, MailData{
				Brand: "A < B", Link: link,
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, token := range []string{
				"<html", `class="button button-primary"`, label, "A &lt; B",
				`href="` + link + `"`,
			} {
				if !strings.Contains(got.HTML, token) {
					t.Errorf("invitation HTML is missing %q", token)
				}
			}
			if strings.Count(got.HTML, link) != 1 || !strings.Contains(got.Text, link) ||
				!strings.Contains(got.Text, "A < B") || strings.Contains(got.Text, "<html") {
				t.Fatal("invitation link or plain text fallback changed")
			}
		})
	}
}

func TestInvitationMailKeepsLegacyLayout(t *testing.T) {
	s, err := (Settings{Templates: fstest.MapFS{
		"en/layout.html.tmpl": {Data: []byte(`<main>{{.Content}}</main>`)},
	}}).PrepareTemplates()
	if err != nil {
		t.Fatal(err)
	}
	app := laraveltest.New(t, laravel.Options{
		Register: func(r *laravel.Registrar) error { s.RegisterMailViews(r); return nil },
	})
	const link = "https://example.test/admin/auth/invitation/demo#proof=example"
	got, err := renderMail(app.Context(), panelMailViews, "en", InvitationMailEvent, MailData{Brand: "Flint", Link: link})
	if err != nil || !strings.HasPrefix(got.HTML, "<main><p>You have been invited") ||
		strings.Contains(got.HTML, "<html") || !strings.Contains(got.HTML, link) {
		t.Fatalf("legacy invitation wrapper changed: %q, %v", got.HTML, err)
	}
}

func TestInvitationMailHonorsExplicitPlainHTMLOverride(t *testing.T) {
	fragment, err := embeddedMail.ReadFile("mailtemplates/en/admin_invite/legacy.html")
	if err != nil {
		t.Fatal(err)
	}
	s, err := (Settings{Templates: fstest.MapFS{
		"en/admin_invite/html.tmpl": {Data: fragment},
	}}).PrepareTemplates()
	if err != nil {
		t.Fatal(err)
	}
	app := laraveltest.New(t, laravel.Options{
		Register: func(r *laravel.Registrar) error { s.RegisterMailViews(r); return nil },
	})
	got, err := renderMail(app.Context(), panelMailViews, "en", InvitationMailEvent, MailData{
		Brand: "Flint", Link: "https://example.test/admin/auth/invitation/demo#proof=example",
	})
	if err != nil || !strings.HasPrefix(got.HTML, "<p>You have been invited") || strings.Contains(got.HTML, "<html") {
		t.Fatalf("explicit HTML override was replaced by the native layout: %q; %v", got.HTML, err)
	}
}

func TestBuiltInAuthHTMLUsesSharedLaravelLayout(t *testing.T) {
	s, err := (Settings{Mail: &securityTestMailer{}}).PrepareTemplates()
	if err != nil {
		t.Fatal(err)
	}
	app := laraveltest.New(t, laravel.Options{
		Register: func(r *laravel.Registrar) error { s.RegisterMailViews(r); return nil },
	})
	for _, language := range []string{"en", "ru"} {
		for kind, sample := range mailSamples(23) {
			t.Run(language+"/"+kind, func(t *testing.T) {
				sample.Brand = "Team < A"
				got, err := renderMail(app.Context(), panelMailViews, language, kind, sample)
				if err != nil {
					t.Fatal(err)
				}
				if strings.Count(got.HTML, "<html") != 1 || !strings.Contains(got.HTML, "<h1>") ||
					got.Text == "" || strings.Contains(got.Text, "<html") {
					t.Fatal("expected one shared Laravel HTML layout and a plain-text alternative")
				}
				if kind == InvitationMailEvent || kind == "password_reset" {
					if !strings.Contains(got.HTML, `class="button button-primary"`) ||
						!strings.Contains(got.HTML, `href="`+sample.Link+`"`) || !strings.Contains(got.Text, sample.Link) {
						t.Fatal("HTML action and plain text must preserve the same link")
					}
				}
				if kind == "code" && (!strings.Contains(got.HTML, sample.Code) || !strings.Contains(got.Text, sample.Code)) {
					t.Fatal("confirmation code is missing")
				}
			})
		}
	}
}

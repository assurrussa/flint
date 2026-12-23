package e2etest_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/authmail"
	"github.com/assurrussa/flint/otp"
)

type mailerTrap struct{ called atomic.Bool }

func (s *mailerTrap) Send(context.Context, *mail.Email) error {
	s.called.Store(true)
	return errors.New("generic mailer received private mail")
}

func TestAdminAndHostCodesUseTrustedLaravelMail(t *testing.T) {
	t.Parallel()
	sender := authmail.Laravel("resend")
	panel := flint.New(flint.Config{}, adminauth.Module(adminauth.Config{
		Security: adminauth.SecurityConfig{Mail: sender, MFA: adminauth.MFARequired, EmailFactor: true, EmailDigits: 6},
	}))
	outbox, err := authmail.NewOTP(authmail.OTPConfig{Sender: sender, TablePrefix: "host_"})
	if err != nil {
		t.Fatal(err)
	}
	service, err := otp.New(otp.Config{Namespace: "checkout", TablePrefix: "host_", Outbox: outbox, Digits: 8})
	if err != nil {
		t.Fatal(err)
	}
	opts := appearanceAppOptions(t, panel, "mail_auth_")
	opts.Packages = append(opts.Packages, service, outbox)
	trap := &mailerTrap{}
	opts.Mailers = map[string]mail.Transport{"resend": trap}
	app := laraveltest.New(t, opts, laraveltest.Env(map[string]string{
		"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4",
		"MAIL_MAILER": "resend", "MAIL_FROM_ADDRESS": "codes@example.test", "RESEND_API_KEY": "test-mail",
	}))
	proxy := httpclienttest.New(app).Respond("api.resend.com/emails", httpclienttest.Status(http.StatusOK))
	app.Command("migrate --force").AssertSuccessful()
	app.Command("flint:admin:create "+recoveryEmail,
		laraveltest.Answer("Administrator password", recoveryPassword),
		laraveltest.Answer("Repeat the administrator password", recoveryPassword),
	).AssertSuccessful()

	ctx := app.Context()
	binding := otp.Binding{
		Subject: "member:7", Recipient: "member@example.test", Purpose: "checkout",
		ActionDigest: sha256.Sum256([]byte("order:42")),
	}
	rollback := errors.New("cancel the change")
	err = db.Transaction(ctx, func(tx context.Context) error {
		_, enqueueErr := outbox.Enqueue(tx, otp.Message{
			Channel: "email", Recipient: "cancelled@example.test", Purpose: "checkout",
			Code: "00000000", ExpiresAt: time.Now().Add(time.Minute),
		})
		if enqueueErr != nil {
			return enqueueErr
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	challenge, err := service.Issue(ctx, binding)
	if err != nil {
		t.Fatal(err)
	}
	confirm := requestAdminEmailFactor(t, app.Client.WithoutRedirects())
	if count, err := db.Table("host_otp_outbox").Count(ctx); err != nil || count != 1 {
		t.Fatal("rolled-back email reached the outbox or committed request went missing")
	}
	proxy.AssertNothingSent()
	runMailWorkers(t, ctx, panel.Auth().RunMail, outbox.Run)
	if trap.called.Load() {
		t.Fatal("host mailer override received a code")
	}
	proxy.AssertSentCount(2)

	codes := map[string]string{}
	findCode := regexp.MustCompile(`\b(?:[0-9]{6}|[0-9]{8})\b`)
	for _, req := range proxy.Sent() {
		var envelope struct {
			From string   `json:"from"`
			To   []string `json:"to"`
			Text string   `json:"text"`
		}
		err := json.Unmarshal(req.Body, &envelope)
		if err != nil || len(envelope.To) != 1 || !strings.Contains(envelope.From, "codes@example.test") {
			t.Fatal("invalid provider envelope")
		}
		if !req.HasHeader("Authorization", "Bearer test-mail") || req.Header.Get("Idempotency-Key") == "" {
			t.Fatal("missing selected provider identity or stable mail ID")
		}
		codes[envelope.To[0]] = findCode.FindString(envelope.Text)
	}
	if len(codes[recoveryEmail]) != 6 || len(codes[binding.Recipient]) != 8 {
		t.Fatal("expected one administrator factor and one host code")
	}
	confirm(codes[recoveryEmail])
	checked, err := service.Verify(ctx, challenge.ID, binding, codes[binding.Recipient])
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(ctx, func(tx context.Context) error { return service.Consume(tx, checked, binding) }); err != nil {
		t.Fatal(err)
	}
}

func requestAdminEmailFactor(t *testing.T, client *webtest.Client) func(string) {
	t.Helper()
	const path = "/admin/auth/factor"
	guest := sendAdminCookieRequest(t, client, http.MethodGet, recoveryLogin, nil).AssertOK()
	credentials := adminCredentials(guest.Request.Session().Token())
	login := sendAdminCookieRequest(t, client, http.MethodPost, recoveryLogin, credentials, flintWireCookie(t, guest))
	login.AssertRedirect(path)
	pending := flintWireCookie(t, login)
	submit := func(form url.Values) *webtest.Response {
		page := sendAdminCookieRequest(t, client, http.MethodGet, path, nil, pending).AssertOK()
		form.Set("_token", page.Request.Session().Token())
		return sendAdminCookieRequest(t, client, http.MethodPost, path, form, pending)
	}
	submit(url.Values{"action": {"setup"}, "kind": {"email"}}).AssertRedirect(path)
	submit(url.Values{"action": {"send"}}).AssertRedirect(path)
	return func(code string) {
		result := submit(url.Values{"action": {"confirm"}, "code": {code}}).AssertOK()
		if len(guestDocumentData(t, result.Body).View.Codes) == 0 {
			t.Fatal("administrator did not finish email MFA")
		}
		sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, flintWireCookie(t, result)).AssertOK()
	}
}

func runMailWorkers(t *testing.T, ctx context.Context, workers ...func(context.Context) error) {
	t.Helper()
	work, cancel := context.WithTimeout(ctx, 10*time.Second)
	var group sync.WaitGroup
	defer group.Wait()
	defer cancel()
	for _, run := range workers {
		group.Go(func() {
			if err := run(work); err != nil && !errors.Is(err, context.Canceled) {
				t.Errorf("auth mail worker stopped: %v", err)
				cancel()
			}
		})
	}
	for _, table := range []string{"mail_auth_admin_outbox", "host_otp_outbox"} {
		for {
			sent, err := db.Table(table).WhereEq("status", "accepted").WhereNull("payload").Exists(work)
			if err != nil {
				t.Fatal(err)
			}
			if sent {
				break
			}
			select {
			case <-work.Done():
				t.Fatalf("%s did not finish delivery", table)
			case <-time.After(10 * time.Millisecond):
			}
		}
	}
}

func TestBothMailWorkersPrepareBeforeClaim(t *testing.T) {
	t.Parallel()
	sender := authmail.Laravel("resend")
	panel := flint.New(flint.Config{}, adminauth.Module(adminauth.Config{
		Security: adminauth.SecurityConfig{Mail: sender},
	}))
	host, err := authmail.NewOTP(authmail.OTPConfig{Sender: sender, TablePrefix: "host_"})
	if err != nil {
		t.Fatal(err)
	}
	opts := appearanceAppOptions(t, panel, "unconfigured_")
	opts.Packages = append(opts.Packages, host)
	app := laraveltest.New(t, opts, laraveltest.Env(map[string]string{"APP_URL": recoveryOrigin, "RESEND_API_KEY": ""}))
	proxy := httpclienttest.New(app)
	// Neither outbox exists. A worker that entered the polling loop would wait until cancellation.
	for _, run := range []func(context.Context) error{panel.Auth().RunMail, host.Run} {
		ctx, cancel := context.WithTimeout(app.Context(), time.Second)
		err := run(ctx)
		cancel()
		if err == nil || !strings.Contains(err.Error(), "RESEND_API_KEY") {
			t.Fatal("worker did not check configuration at startup")
		}
	}
	proxy.AssertNothingSent()
}

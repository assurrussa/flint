//go:build !flintfast

package authmail_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/authmail"
	"github.com/assurrussa/flint/otp"
)

type mailCapture chan flint.AuthMailDelivery

func (mailCapture) Validate() error { return nil }

func (capture mailCapture) Send(ctx context.Context, delivery flint.AuthMailDelivery) error {
	select {
	case capture <- delivery:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestStandaloneOTPFromChallengeToRenderedMail(t *testing.T) {
	capture := make(mailCapture, 1)
	outbox, err := authmail.NewOTP(authmail.OTPConfig{Sender: capture, TablePrefix: "team_", Brand: "Север"})
	if err != nil {
		t.Fatal(err)
	}
	service, err := otp.New(otp.Config{Namespace: "example", TablePrefix: "team_", Outbox: outbox, Digits: 8})
	if err != nil {
		t.Fatal(err)
	}
	client := laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{service, outbox},
	}, laraveltest.Env(map[string]string{
		"APP_URL": "https://host.test", "DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "host.sqlite"),
	}))
	client.Command("migrate --force").AssertSuccessful()
	ctx := client.Context()
	for table, want := range map[string]bool{"team_otp_outbox": true, "team_admin_accounts": false} {
		exists, err := schema.HasTable(ctx, table)
		if err != nil || exists != want {
			t.Fatalf("table %s present = %v, want %v, error %v", table, exists, want, err)
		}
	}
	binding := otp.Binding{
		Subject: "member:1", Purpose: "contact", Recipient: "member@example.test", Locale: "ru",
		ActionDigest: sha256.Sum256([]byte("contact-789")),
	}
	challenge, err := service.Issue(ctx, binding)
	if err != nil {
		t.Fatal(err)
	}
	workerCtx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- outbox.Run(workerCtx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	})
	select {
	case message := <-capture:
		code := regexp.MustCompile(`\b[0-9]{8}\b`).FindString(message.Text)
		if code == "" || !strings.Contains(message.Subject, "Север") || !strings.Contains(message.HTML, "<strong>"+code+"</strong>") {
			t.Fatal("message did not use the requested locale, brand and code length")
		}
		proof, err := service.Verify(ctx, challenge.ID, binding, code)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.Transaction(ctx, func(tx context.Context) error { return service.Consume(tx, proof, binding) }); err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("outbox did not deliver the queued email")
	}
}

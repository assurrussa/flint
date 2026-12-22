package authmail //nolint:testpackage // Checks safe error classification at the delivery boundary.

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/internal/adminauth"
)

func TestLaravelBuildsOneTrustedTransportPerApplication(t *testing.T) {
	for _, name := range []string{"ses", "resend"} {
		t.Run(name, func(t *testing.T) {
			selector := Laravel(name)
			first := exerciseLaravelApp(t, selector, name, "alpha")
			second := exerciseLaravelApp(t, selector, name, "beta")
			if first == second {
				t.Fatal("different applications shared one mail provider")
			}
		})
	}
}

func exerciseLaravelApp(t *testing.T, selector flint.AuthMailSender, name, id string) flint.AuthMailSender {
	t.Helper()
	app := laraveltest.New(t, laravel.Options{
		Mailers: map[string]mail.Transport{name: unexpectedTransport{t: t}},
	}, laraveltest.Env(map[string]string{
		"MAIL_MAILER":       name,
		"MAIL_FROM_ADDRESS": id + "@example.test",
		"MAIL_FROM_NAME":    id,
		"RESEND_API_KEY":    "test-" + id,
		"AWS_ACCESS_KEY_ID": "test-" + id, "AWS_SECRET_ACCESS_KEY": "fixture",
		"AWS_DEFAULT_REGION": "us-east-1", "AWS_ENDPOINT_URL_SESV2": "https://ses.example.test",
	}))
	fake := httpclienttest.New(app).
		Respond("api.resend.com/*", httpclienttest.Status(http.StatusOK)).
		Respond("ses.example.test/*", httpclienttest.Status(http.StatusOK))
	ctx := app.Context()
	ready, err := adminauth.WorkerSender(ctx, selector)
	if err != nil {
		t.Fatal(err)
	}
	sender, ok := ready.(*transportSender)
	if !ok || sender.from.Email != id+"@example.test" || sender.from.Name != id {
		t.Fatal("worker did not receive its own application's sender")
	}
	fake.AssertNothingSent()
	provider := sender.transport

	messages := []flint.AuthMailDelivery{fixtureDelivery(), fixtureDelivery(), fixtureDelivery()}
	messages[1].ID = "delivery-two"
	messages[1].To = "another@example.test"
	messages[2].ID = "delivery-three"
	for i, client := range []flint.AuthMailSender{ready, ready, selector} {
		if err := client.Send(ctx, messages[i]); err != nil {
			t.Fatal(err)
		}
	}
	same, err := adminauth.WorkerSender(ctx, selector)
	if err != nil || same != ready || sender.transport != provider {
		t.Fatal("delivery rebuilt the sender or provider")
	}
	fake.AssertSentCount(len(messages))
	for i, req := range fake.Sent() {
		if name == "resend" {
			if !req.HasHeader("Authorization", "Bearer test-"+id) || !req.HasHeader("Idempotency-Key", messages[i].ID) {
				t.Fatal("Resend delivery did not use the selected key and stable message ID")
			}
		} else if !strings.Contains(req.Header.Get("Authorization"), "Credential=test-"+id+"/") {
			t.Fatal("SES did not use this application's signing identity")
		}
	}
	return ready
}

func TestLaravelWorkerRequiresItsOwnMailSettings(t *testing.T) {
	for _, tc := range []struct{ from, key, want string }{
		{"admin@example.test", "", "RESEND_API_KEY"},
		{"Label <admin@example.test>", "test-key", "MAIL_FROM_ADDRESS"},
	} {
		app := laraveltest.New(t, laravel.Options{}, laraveltest.Env(map[string]string{
			"MAIL_FROM_ADDRESS": tc.from, "RESEND_API_KEY": tc.key,
		}))
		fake := httpclienttest.New(app)
		_, err := adminauth.WorkerSender(app.Context(), Laravel("resend"))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("expected an error naming %s before claiming mail", tc.want)
		}
		fake.AssertNothingSent()
	}
}

func TestLaravelUsesExplicitTransportWithStableID(t *testing.T) {
	app := laraveltest.New(t, laravel.Options{
		Env: config.NewEnv(map[string]string{
			"MAIL_MAILER":       "resend",
			"MAIL_FROM_ADDRESS": "owner@example.test",
			"RESEND_API_KEY":    "test-provider-key",
		}),
		Mailers: map[string]mail.Transport{"resend": unexpectedTransport{t: t}},
	})
	fake := httpclienttest.New(app).Respond("api.resend.com/*", httpclienttest.Status(http.StatusTooManyRequests))
	sender := Laravel("resend")
	delivery := fixtureDelivery()
	if err := sender.Send(app.Context(), delivery); !errors.Is(err, flint.ErrAuthMailRetry) {
		t.Fatalf("send error = %v", err)
	}
	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.Method == http.MethodPost && req.HasHeader("Idempotency-Key", delivery.ID)
	})
	if err := Laravel("log").Validate(); err == nil {
		t.Fatal("logging transport was allowed")
	}
}

type unexpectedTransport struct{ t *testing.T }

func (s unexpectedTransport) Send(context.Context, *mail.Email) error {
	s.t.Fatal("a generic transport override received authmail")
	return nil
}

func fixtureDelivery() flint.AuthMailDelivery {
	return flint.AuthMailDelivery{
		ID: "delivery-one", To: "user@example.test", Event: "email_change",
		Subject: "Confirm your Flint email", Text: "Synthetic confirmation code", Secret: true,
		ExpiresAt: time.Now().Add(time.Minute),
	}
}

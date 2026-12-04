package authmail //nolint:testpackage // Injects a fake at the confidential delivery boundary.

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/assurrussa/gonotify/transport/notifyhub"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"

	"github.com/assurrussa/flint"
)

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

func TestNotifyHubRetriesTheOriginalConfidentialDelivery(t *testing.T) {
	var requests []notifyhub.ConfidentialEmailRequest
	var client confidentialFunc = func(
		_ context.Context, req notifyhub.ConfidentialEmailRequest,
	) (notifyhub.ConfidentialEmailReceipt, error) {
		requests = append(requests, req)
		if len(requests) == 1 {
			return notifyhub.ConfidentialEmailReceipt{}, errors.New("private provider response")
		}
		return notifyhub.ConfidentialEmailReceipt{Status: notifyhub.StatusAccepted}, nil
	}
	sender := notifyHubSender{client: client, from: "admin@example.test"}
	delivery := fixtureDelivery()
	if err := sender.Send(t.Context(), delivery); !errors.Is(err, flint.ErrAuthMailUnknown) || !sender.CanRetryUnknown() {
		t.Fatalf("unknown outcome returned %v", err)
	}
	if err := sender.Send(t.Context(), delivery); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 2 || !reflect.DeepEqual(requests[0], requests[1]) {
		t.Fatal("retry changed delivery")
	}
	if req := requests[0]; req.IdempotencyKey != "flint:auth:"+delivery.ID || !req.ExpiresAt.Equal(delivery.ExpiresAt) {
		t.Fatal("request lost its identity or expiry")
	}
}

type confidentialFunc func(context.Context, notifyhub.ConfidentialEmailRequest) (notifyhub.ConfidentialEmailReceipt, error)

func (f confidentialFunc) SendConfidentialEmail(
	ctx context.Context, req notifyhub.ConfidentialEmailRequest,
) (notifyhub.ConfidentialEmailReceipt, error) {
	return f(ctx, req)
}

func fixtureDelivery() flint.AuthMailDelivery {
	return flint.AuthMailDelivery{
		ID: "delivery-one", To: "user@example.test", Event: "email_change",
		Subject: "Confirm your Flint email", Text: "Synthetic confirmation code", Secret: true,
		ExpiresAt: time.Now().Add(time.Minute),
	}
}

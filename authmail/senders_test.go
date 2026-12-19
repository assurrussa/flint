package authmail //nolint:testpackage // Checks safe error classification at the delivery boundary.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/assurrussa/gonotify/transport"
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

func TestNotifyHubRepeatsTheExactQueueHandoff(t *testing.T) {
	type request struct {
		Event     string                 `json:"event"`
		Priority  transport.Priority     `json:"priority"`
		ExpiresAt int64                  `json:"expires_at"` //nolint:tagliatelle // On-wire NotifyHub field.
		Email     transport.EmailMessage `json:"email"`
		Key       string                 `json:"-"`
	}
	received := make(chan request, 3)
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/gateway/v1/notifications" ||
			r.Header.Get("Authorization") != "Bearer example-test-key" {
			t.Errorf("unexpected NotifyHub route, method or credentials")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var req request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		req.Key = r.Header.Get("Idempotency-Key")
		received <- req
		w.Header().Set("Content-Type", "application/json")
		switch len(received) {
		case 1:
			// A malformed receipt can mean I/O failed after the gateway committed.
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte("unstable gateway response"))
		case 2:
			writeGatewayReceipt(t, w, http.StatusOK, true, "unknown")
		case 3:
			writeGatewayReceipt(t, w, http.StatusAccepted, false, "queued")
		}
	}))
	defer gateway.Close()
	sender, err := NotifyHub(gateway.URL+"/gateway", "example-test-key", "admin@example.test")
	if err != nil {
		t.Fatal(err)
	}
	delivery := fixtureDelivery()
	if err := sender.Send(t.Context(), delivery); !errors.Is(err, flint.ErrAuthMailUnknown) ||
		err.Error() != flint.ErrAuthMailUnknown.Error() {
		t.Fatalf("malformed receipt returned %v", err)
	}
	withReceipt, ok := sender.(interface {
		SendWithReceipt(ctx context.Context, delivery flint.AuthMailDelivery) (string, error)
	})
	if !ok {
		t.Fatal("NotifyHub did not expose its handoff receipt")
	}
	if receipt, err := withReceipt.SendWithReceipt(t.Context(), delivery); err != nil || receipt != gatewayNotificationID {
		t.Fatalf("duplicate receipt must identify the original handoff even when downstream outcome is unknown: %v", err)
	}
	notice := delivery
	notice.ID = "delivery-two"
	notice.Secret = false
	if err := sender.Send(t.Context(), notice); err != nil {
		t.Fatalf("gateway did not accept notice: %v", err)
	}
	first, second, last := <-received, <-received, <-received
	if !reflect.DeepEqual(first, second) {
		t.Fatal("retry changed the submitted message")
	}
	if first.Key != "flint:auth:"+delivery.ID || first.ExpiresAt != delivery.ExpiresAt.Unix() ||
		first.Priority != transport.PriorityHigh || first.Event != "flint."+delivery.Event ||
		first.Email.From != "admin@example.test" || !reflect.DeepEqual(first.Email.To, []string{delivery.To}) ||
		first.Email.Text != delivery.Text || last.Priority != transport.PriorityNormal {
		t.Fatalf("gateway request lost its immutable handoff contract: %+v", first)
	}
	capabilities, ok := sender.(interface {
		HandsOffDelivery() bool
		CanRetryUnknown() bool
	})
	if !ok || !capabilities.HandsOffDelivery() || !capabilities.CanRetryUnknown() {
		t.Fatal("NotifyHub did not advertise durable handoff and safe reconciliation")
	}
}

const gatewayNotificationID = "5176df811ae11d60437e54f93490560a"

func writeGatewayReceipt(t *testing.T, w http.ResponseWriter, status int, duplicate bool, deliveryStatus string) {
	t.Helper()
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(transport.Receipt{
		ID: gatewayNotificationID, Duplicate: duplicate,
		Deliveries: []transport.DeliveryReceipt{{ID: "gateway-delivery", Status: deliveryStatus}},
	}); err != nil {
		t.Error(err)
	}
}

func TestNotifyHubHonorsQuotaAndRejectsRetiredRoute(t *testing.T) {
	tests := []struct {
		name   string
		status int
		want   error
	}{
		{"quota", http.StatusTooManyRequests, flint.ErrAuthMailRetry},
		{"retired", http.StatusGone, errRejected},
		{"unavailable", http.StatusServiceUnavailable, flint.ErrAuthMailUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Retry-After", "17")
				w.WriteHeader(tt.status)
			}))
			defer gateway.Close()
			sender, err := NotifyHub(gateway.URL, "example-test-key", "admin@example.test")
			if err != nil {
				t.Fatal(err)
			}
			err = sender.Send(t.Context(), fixtureDelivery())
			if !errors.Is(err, tt.want) {
				t.Fatalf("gateway error = %v, want %v", err, tt.want)
			}
			if tt.status == http.StatusTooManyRequests {
				var pacing interface{ RetryAfter() time.Duration }
				if !errors.As(err, &pacing) || pacing.RetryAfter() != 17*time.Second {
					t.Fatalf("gateway Retry-After was lost: %v", err)
				}
			}
		})
	}
}

func TestNotifyHubURLUsesGatewayPrefix(t *testing.T) {
	const origin = "https://notify.example.test"
	endpoints := []string{
		"/v1/notifications", "/prefix/v1/notifications/", "/v1/confidential-email", "/prefix/v1/confidential-email/",
	}
	for _, path := range endpoints {
		if _, err := NotifyHub(origin+path, "example-test-key", "admin@example.test"); err == nil {
			t.Errorf("accepted endpoint URL %s as a gateway prefix", path)
		}
	}
	for _, path := range []string{"", "/prefix/"} {
		if _, err := NotifyHub(origin+path, "example-test-key", "admin@example.test"); err != nil {
			t.Errorf("gateway prefix %q: %v", path, err)
		}
	}
}

func fixtureDelivery() flint.AuthMailDelivery {
	return flint.AuthMailDelivery{
		ID: "delivery-one", To: "user@example.test", Event: "email_change",
		Subject: "Confirm your Flint email", Text: "Synthetic confirmation code", Secret: true,
		ExpiresAt: time.Now().Add(time.Minute),
	}
}

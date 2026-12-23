package bootstrap //nolint:testpackage // The Mailpit sender is private to the starter.

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/assurrussa/flint"
)

func TestMailpitAddress(t *testing.T) {
	for _, address := range []string{"127.0.0.1:8025", "[::1]:8025"} {
		sender, err := newMailpitSender(address)
		if err != nil {
			t.Fatalf("valid Mailpit address %q: %v", address, err)
		}
		if _, ok := sender.(interface{ LocalPreviewOnly() }); !ok {
			t.Fatal("Mailpit sender must be marked as local preview only")
		}
	}
	for _, address := range []string{
		"localhost:8025", "0.0.0.0:8025", "192.0.2.1:8025", "[::1%lo0]:8025", "127.0.0.1:0",
		"127.0.0.1", "http://127.0.0.1:8025",
	} {
		if _, err := newMailpitSender(address); !errors.Is(err, errMailpitAddress) {
			t.Errorf("invalid Mailpit address %q: %v", address, err)
		}
	}
}

func TestMailpitSend(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	delivery := flint.AuthMailDelivery{
		To: "admin@example.test", Subject: "Sign in", Text: "Enter 123456", HTML: "<p>Enter 123456</p>",
		ExpiresAt: time.Now().Add(time.Minute),
	}
	want := map[string]any{
		"From":    map[string]any{"Email": "flint@example.test"},
		"To":      []any{map[string]any{"Email": delivery.To}},
		"Subject": delivery.Subject,
		"Text":    delivery.Text,
		"HTML":    delivery.HTML,
	}
	cases := []struct {
		name string
		body string
		code int
		want error
	}{
		{name: "accepted", body: `{"ID":"preview-message"}`, code: http.StatusOK},
		{name: "invalid acknowledgment", body: `{"response":"sensitive"}`, code: http.StatusOK, want: flint.ErrAuthMailUnknown},
		{name: "rate limited", code: http.StatusTooManyRequests, want: flint.ErrAuthMailRetry},
		{name: "rejected", code: http.StatusBadRequest, want: errMailpitRejected},
		{name: "redirect refused", code: http.StatusTemporaryRedirect, want: errMailpitRejected},
		{name: "unavailable", code: http.StatusServiceUnavailable, want: flint.ErrAuthMailUnknown},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/api/v1/send" || r.Header.Get("Content-Type") != "application/json" {
					t.Error("unexpected Mailpit request headers or route")
					return
				}
				var got map[string]any
				if err := json.NewDecoder(r.Body).Decode(&got); err != nil || !reflect.DeepEqual(got, want) {
					t.Error("unexpected Mailpit request body")
				}
				w.Header().Set("Location", "/unexpected-redirect-target")
				w.WriteHeader(tt.code)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer server.Close()
			sender, err := newMailpitSender(strings.TrimPrefix(server.URL, "http://"))
			if err != nil {
				t.Fatal(err)
			}
			err = sender.Send(t.Context(), delivery)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Send() = %v, want %v", err, tt.want)
			}
			if err != nil && err.Error() != tt.want.Error() {
				t.Error("Mailpit error must contain only its classification")
			}
		})
	}
}

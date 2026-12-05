package adminauth_test

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/assurrussa/flint/internal/adminauth"
)

type settingsTestSender struct{}

func (settingsTestSender) Validate() error                                { return nil }
func (settingsTestSender) Send(context.Context, adminauth.Delivery) error { return nil }

type previewTestSender struct{ settingsTestSender }

func (previewTestSender) LocalPreviewOnly() {}

func TestIndependentAuthMailOrigin(t *testing.T) {
	for _, tc := range []struct {
		name, origin  string
		sender        adminauth.Sender
		local, wantOK bool
	}{
		{"preview loopback", "http://127.0.0.1:18086", previewTestSender{}, true, true},
		{"preview IPv6 loopback", "http://[::1]:18086", previewTestSender{}, true, true},
		{"preview production", "http://127.0.0.1:18086", previewTestSender{}, false, false},
		{"preview production TLS", "https://127.0.0.1:18086", previewTestSender{}, false, false},
		{"preview public host", "https://flint.example.test", previewTestSender{}, true, false},
		{"preview loopback alias", "http://localhost:18086", previewTestSender{}, true, false},
		{"preview URL with path", "http://127.0.0.1:18086/admin", previewTestSender{}, true, false},
		{"preview empty URL fragment", "http://127.0.0.1:18086#", previewTestSender{}, true, false},
		{"regular loopback", "http://127.0.0.1:18086", settingsTestSender{}, true, false},
		{"regular TLS", "https://flint.example.test", settingsTestSender{}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := adminauth.ValidateIndependentSettings(adminauth.Settings{Mail: tc.sender}, tc.origin, tc.local)
			if (err == nil) != tc.wantOK {
				t.Fatalf("ValidateIndependentSettings() error = %v, want success = %v", err, tc.wantOK)
			}
		})
	}
}

func TestPreviewAuthMailIsRestrictedToIndependentAuth(t *testing.T) {
	settings := adminauth.Settings{Mail: previewTestSender{}}
	if err := settings.Validate("https://127.0.0.1:18086"); err == nil {
		t.Fatal("accepted a preview sender through the standalone settings validator")
	}
}

func TestPasswordResetMinutesValidation(t *testing.T) {
	const maxMinutes = int(math.MaxInt64 / int64(time.Minute))
	for _, minutes := range []int{0, 1, maxMinutes} {
		if err := (adminauth.Settings{PasswordResetMinutes: minutes}).Validate(""); err != nil {
			t.Errorf("accepted reset minutes %d: %v", minutes, err)
		}
	}
	for _, minutes := range []int{-1, maxMinutes + 1} {
		if err := (adminauth.Settings{PasswordResetMinutes: minutes}).Validate(""); err == nil {
			t.Errorf("invalid reset minutes %d must be rejected", minutes)
		}
	}
}

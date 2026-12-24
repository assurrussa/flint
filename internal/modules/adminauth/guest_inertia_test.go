//nolint:testpackage // Check the allowlist without exporting the guest history helper.
package adminauth

import (
	"net/url"
	"testing"

	"github.com/assurrussa/flint/internal/locale"
)

func TestGuestHistoryURLUsesOnlyValidatedNavigationState(t *testing.T) {
	tests := []struct {
		name, request, want string
		data                map[string]any
		loginPage           bool
	}{
		{
			name:    "new login attempt replaces raw destination and drops unrelated data",
			request: "/panel/login?lang=en&return_to=%2Fpanel%2Fsettings&attempt=untrusted&code=secret",
			want:    "/panel/login?attempt=saved&lang=en",
			data:    map[string]any{"attempt": "saved"}, loginPage: true,
		},
		{
			name:    "invalid password response keeps its validated form attempt",
			request: "/panel/login", want: "/panel/login?attempt=saved",
			data: map[string]any{"attempt": "saved"}, loginPage: true,
		},
		{
			name:    "unknown attempt is removed",
			request: "/panel/login?lang=ru&attempt=other-session",
			want:    "/panel/login?lang=ru", loginPage: true,
		},
		{
			name:    "SSO retains only identifiers verified for this request",
			request: "/panel/auth/sso?attempt=saved&fresh=1&linkIntent=other-session&code=secret",
			want:    "/panel/auth/sso?attempt=saved&fresh=1",
			data:    map[string]any{"SSOAttempt": "saved", "SSOLinkIntent": "bound"},
		},
		{
			name:    "other responses cannot mint URL state",
			request: "/panel/auth/recover?token=secret",
			want:    "/panel/auth/recover", data: map[string]any{"attempt": "saved"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target, err := url.ParseRequestURI(tt.request)
			if err != nil {
				t.Fatal(err)
			}
			if got := guestHistoryURL(target, tt.data, tt.loginPage, locale.Options{}); got != tt.want {
				t.Errorf("page URL = %q, want %q", got, tt.want)
			}
		})
	}
}

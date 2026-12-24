package bootstrap //nolint:testpackage // Starter environment parsing is internal to bootstrap.

import (
	"math"
	"strconv"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth/social"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/adminauth"
)

func TestIndependentGoogleLoginAndAnalytics(t *testing.T) {
	env := map[string]string{
		"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
		"APP_URL": "https://office.example", "FLINT_GA4": "true", "FLINT_GA4_OAUTH": "true",
		"FLINT_GOOGLE_CLIENT_ID": "analytics", "FLINT_GOOGLE_CLIENT_SECRET": "analytics-secret",
		"SITE_SOCIAL_PROVIDERS": "google",
	}
	cfg, _, err := configureIndependentAuth(config.NewEnv(env))
	if err != nil || cfg.SocialProviders != nil || cfg.Security.EmailVerification != adminauth.EmailVerificationOff {
		t.Fatalf("unexpected independent sign-in defaults: %v", err)
	}

	env["FLINT_SOCIAL_PROVIDERS"] = "google"
	env["FLINT_EMAIL_VERIFICATION"] = "new"
	cfg, _, err = configureIndependentAuth(config.NewEnv(env))
	if err != nil || len(cfg.SocialProviders) != 1 ||
		cfg.Security.EmailVerification != adminauth.EmailVerificationNew {
		t.Fatalf("explicit sign-in configuration was not applied: %v", err)
	}
	provider := cfg.SocialProviders[0]
	const callback = "/office/auth/social/google/callback"
	t.Run("analytics credentials only", func(t *testing.T) {
		app := laraveltest.New(t, laravel.Options{Env: config.NewEnv(env)})
		opts, _ := provider.Settings(app.Context(), callback)
		if opts.Client != nil {
			t.Fatal("panel login used analytics credentials")
		}
	})
	t.Run("both clients", func(t *testing.T) {
		env["GOOGLE_CLIENT_ID"], env["GOOGLE_CLIENT_SECRET"] = "login", "login-secret"
		app := laraveltest.New(t, laravel.Options{Env: config.NewEnv(env)})
		opts, _ := provider.Settings(app.Context(), callback)
		if provider.Driver != social.Google || opts.Client == nil || opts.Client.ClientID != "login" ||
			opts.Client.ClientSecret != "login-secret" || opts.Client.RedirectURI != env["APP_URL"]+callback {
			t.Fatal("panel login did not use its own credentials and callback")
		}
	})
}

func TestStarterBackgroundOperations(t *testing.T) {
	for _, tc := range []struct {
		mode, driver               string
		editable, enabled, invalid bool
	}{
		{"", "database", true, true, false},
		{"auto", "sync", true, false, false},
		{"auto", "database", false, false, false},
		{"true", "database", true, true, false},
		{"false", "database", true, false, false},
		{"true", "database", false, false, true},
		{"true", "sync", true, false, true},
		{"other", "database", true, false, true},
	} {
		env := map[string]string{"QUEUE_CONNECTION": tc.driver}
		if tc.mode != "" {
			env["FLINT_BACKGROUND_OPERATIONS"] = tc.mode
		}
		enabled, err := starterOperations(config.NewEnv(env), tc.editable)
		if enabled != tc.enabled || (err != nil) != tc.invalid {
			t.Errorf("starter operations for %+v: %v, %v", tc, enabled, err)
		}
	}
}

func TestConfigureIndependentAuthPasswordResetMinutes(t *testing.T) {
	const key = "FLINT_PASSWORD_RESET_MINUTES"
	const maxMinutes = int(math.MaxInt64 / int64(time.Minute))
	for raw, want := range map[string]int{"": 0, "30": 30, strconv.Itoa(maxMinutes): maxMinutes} {
		cfg, _, err := configureIndependentAuth(config.NewEnv(map[string]string{key: raw}))
		if err != nil {
			t.Fatalf("reset minutes %q: %v", raw, err)
		}
		if cfg.Security.PasswordResetMinutes != want {
			t.Errorf("reset minutes for %q = %d, want %d", raw, cfg.Security.PasswordResetMinutes, want)
		}
	}
	for _, raw := range []string{"0", "-1", "+1", "1.5", "1m", strconv.Itoa(maxMinutes + 1)} {
		if _, _, err := configureIndependentAuth(config.NewEnv(map[string]string{key: raw})); err == nil {
			t.Errorf("invalid reset minutes %q must be rejected", raw)
		}
	}
}

func TestConfigureIndependentAuthSSOLabel(t *testing.T) {
	base := map[string]string{"FLINT_SSO_ISSUER": "https://sso.example.test"}
	for _, tc := range []struct {
		name  string
		value *string
		want  string
	}{
		{name: "default", want: "SSO"},
		{name: "empty", value: new(string), want: "SSO"},
		{name: "custom", value: func() *string { s := "Company SSO"; return &s }(), want: "Company SSO"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := map[string]string{"FLINT_SSO_ISSUER": base["FLINT_SSO_ISSUER"]}
			if tc.value != nil {
				env["FLINT_SSO_LABEL"] = *tc.value
			}
			cfg, _, err := configureIndependentAuth(config.NewEnv(env))
			if err != nil {
				t.Fatalf("configureIndependentAuth: %v", err)
			}
			if len(cfg.Providers) != 1 || cfg.Providers[0].Key != "default" || cfg.Providers[0].Label != tc.want {
				t.Fatalf("unexpected SSO providers: %+v, want label %q", cfg.Providers, tc.want)
			}
		})
	}
}

package bootstrap

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	flintaccess "github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/authmail"
	"github.com/assurrussa/flint/integrations/authhub"
	"github.com/assurrussa/flint/integrations/notifyhub"
	"github.com/assurrussa/flint/integrations/oidc"
	"github.com/assurrussa/flint/sociallogin"
)

// starterInvitations enables the example automatically once its native
// prerequisites are configured. Explicit true still validates at startup.
func starterInvitations(env *config.Env, independent, hasAccess bool, cfg adminauth.Config) bool {
	const key = "FLINT_ADMIN_INVITATIONS"
	if env.String(key, "auto") != "auto" {
		return env.Bool(key, false)
	}
	return independent && hasAccess && cfg.Security.Mail != nil &&
		env.String("WORKFLOW_STORE", "") == databaseDriver
}

func configureIndependentAuth(env *config.Env) (adminauth.Config, *flintaccess.Config, error) {
	cfg := adminauth.Config{
		FirstAdminSetupToken: env.String("FIRST_ADMIN_SETUP_TOKEN", ""),
	}
	var access *flintaccess.Config
	if env.Bool("FLINT_ACCESS", true) {
		access = &flintaccess.Config{}
	}

	var sender authmail.Sender
	mailer := env.String("FLINT_AUTH_MAILER", "")
	switch mailer {
	case "":
	case "mailpit":
		var err error
		sender, err = newMailpitSender(env.String("FLINT_AUTH_MAILPIT_ADDR", "127.0.0.1:8025"))
		if err != nil {
			return cfg, access, err
		}
	case "notifyhub":
		var err error
		sender, err = notifyhub.AuthMail(
			env.String("NOTIFYHUB_URL", ""), env.String("NOTIFYHUB_PROJECT_KEY", ""), env.String("AUTH_MAIL_FROM", ""),
		)
		if err != nil {
			return cfg, access, err
		}
	case "resend", "ses":
		if env.String("MAIL_FROM_ADDRESS", "") == "" {
			return cfg, access, errors.New("MAIL_FROM_ADDRESS is required for Flint's Laravel mail transport")
		}
		if mailer == "resend" && env.String("RESEND_API_KEY", "") == "" {
			return cfg, access, errors.New("RESEND_API_KEY is required for Flint's Resend transport")
		}
		sender = authmail.Laravel(mailer)
	default:
		return cfg, access, errors.New("FLINT_AUTH_MAILER must be mailpit, notifyhub, resend, ses or empty")
	}
	var remember time.Duration
	if raw := env.String("FLINT_REMEMBER_DURATION", ""); raw != "" {
		var err error
		remember, err = time.ParseDuration(raw)
		if err != nil || remember <= 0 {
			return cfg, access, errors.New("FLINT_REMEMBER_DURATION must be a positive Go duration")
		}
	}
	resetMinutes, err := passwordResetMinutes(env.String("FLINT_PASSWORD_RESET_MINUTES", ""))
	if err != nil {
		return cfg, access, err
	}
	cfg.Security = adminauth.SecurityConfig{
		RememberDuration:     remember,
		PasswordResetMinutes: resetMinutes,
		EmailDigits:          env.Int("FLINT_AUTH_CODE_DIGITS", 6),
		EmailVerification:    adminauth.EmailVerificationPolicy(env.String("FLINT_EMAIL_VERIFICATION", "off")),
		MFA:                  adminauth.MFAPolicy(env.String("FLINT_MFA_MODE", "off")),
		EmailFactor:          env.Bool("FLINT_MFA_EMAIL", false),
		Mail:                 sender,
		RecoveryEmail:        env.String("FLINT_RECOVERY_EMAIL", ""),
		RecoveryToken:        env.String("FLINT_RECOVERY_TOKEN", ""),
	}
	if issuer := env.String("FLINT_SSO_ISSUER", ""); issuer != "" {
		cfg.Providers = append(cfg.Providers, adminauth.SSOProvider{
			Key: "default", Label: env.String("FLINT_SSO_LABEL", "SSO"),
			Adapter: authhub.New(authhub.Config{
				Issuer:       issuer,
				ClientID:     env.String("FLINT_SSO_CLIENT_ID", ""),
				ClientSecret: env.String("FLINT_SSO_CLIENT_SECRET", ""),
				ProjectID:    env.String("FLINT_SSO_PROJECT_ID", ""),
				StorageKey:   env.String("FLINT_SSO_STORAGE_KEY", ""),
				ReverseProxy: env.Bool("FLINT_SSO_REVERSE_PROXY", false),
			}),
		})
	}

	if issuer := env.String("FLINT_OIDC_ISSUER", ""); issuer != "" {
		cfg.Providers = append(cfg.Providers, adminauth.SSOProvider{
			Key: "work", Label: env.String("FLINT_OIDC_LABEL", "Work account"),
			Adapter: oidc.New(oidc.Config{
				Issuer: issuer, ClientID: env.String("FLINT_OIDC_CLIENT_ID", ""),
				ClientSecret: env.String("FLINT_OIDC_CLIENT_SECRET", ""), MFAAMR: env.String("FLINT_OIDC_MFA_AMR", ""),
			}),
		})
	}
	social, err := sociallogin.Builtins(env.String("FLINT_SOCIAL_PROVIDERS", ""))
	if err != nil {
		return cfg, access, err
	}
	if len(social) > 0 {
		cfg.SocialProviders = social
	}
	return cfg, access, nil
}

func passwordResetMinutes(raw string) (int, error) {
	if raw == "" {
		return 0, nil
	}
	minutes, err := strconv.Atoi(raw)
	if err != nil || raw[0] == '+' || minutes <= 0 || int64(minutes) > math.MaxInt64/int64(time.Minute) {
		return 0, errors.New("FLINT_PASSWORD_RESET_MINUTES must be a positive integer within the supported duration range")
	}
	return minutes, nil
}

func starterDatabaseURL(env *config.Env) string {
	host := env.String("POSTGRES_HOST", "")
	if host == "" {
		return "sqlite:./starter.sqlite"
	}
	connection := url.URL{
		Scheme:   "postgres",
		Host:     host,
		User:     url.UserPassword(env.String("POSTGRES_USER", ""), env.String("POSTGRES_PASSWORD", "")),
		Path:     "/" + env.String("POSTGRES_DB", ""),
		RawQuery: "sslmode=disable",
	}

	return connection.String()
}

func starterReadiness(r *web.Request, panel *flint.Panel) *web.Response {
	if !panel.ServerReady() || !panel.Access().Ready() || !panel.Auth().MailReady() {
		return web.Text("Flint is starting").WithStatus(http.StatusServiceUnavailable)
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Second)
	defer cancel()
	if _, err := db.SelectOne[int](db.Writer(ctx), "select 1"); err != nil {
		return web.Text("Database unavailable").WithStatus(http.StatusServiceUnavailable)
	}

	return web.NoContent()
}

package flint

import (
	"context"
	"errors"
	"log/slog"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelstore"
)

// AdminSecurityConfig configures optional security features of IndependentAuth.
type AdminSecurityConfig = adminauth.Settings

// MFAPolicy defines when independent password sign-in needs a second factor.
type MFAPolicy = adminauth.Policy

const (
	MFAOff      = adminauth.Off
	MFAOptional = adminauth.Optional
	MFARequired = adminauth.Required
)

// AuthMailSender is the host's explicitly selected transportation for auth mail.
type AuthMailSender = adminauth.Sender

// AuthMailDelivery is an immutable delivery attempt, including its expiry and ID.
type AuthMailDelivery = adminauth.Delivery

var (
	ErrAuthMailRetry   = adminauth.ErrRetryDelivery
	ErrAuthMailUnknown = adminauth.ErrUnknownDelivery
)

// RunAuthMail runs the independent authentication outbox until ctx is canceled.
// The caller supplies the server's Laravel application context and joins on shutdown.
func (p *Panel) RunAuthMail(ctx context.Context) error {
	sender := p.config.AdminSecurity.Mail
	if sender == nil {
		return nil
	}
	operations := p.operations.Load()
	if operations == nil {
		return errors.New("flint: register the panel before running auth mail")
	}
	ctx = panelstore.WithPrefix(ctx, operations.prefix)
	if !p.config.AdminInvitations {
		return adminauth.RunMailExcept(ctx, sender, adminauth.InvitationMailEvent, p.authMailReady.Store)
	}
	return adminauth.RunMail(ctx, sender, p.authMailReady.Store)
}

// RunAuthMailCleanup clears expired outbox payloads without sending mail.
// Run it instead of RunAuthMail when independent authentication has no transport.
// Supply the server's Laravel application context and join it on shutdown.
func (p *Panel) RunAuthMailCleanup(ctx context.Context) error {
	operations := p.operations.Load()
	if operations == nil || !p.config.IndependentAuth {
		return errors.New("flint: register the independent panel before running auth mail cleanup")
	}
	return adminauth.RunMailCleanup(panelstore.WithPrefix(ctx, operations.prefix))
}

// AuthMailReady reports the outbox database's last observed status.
func (p *Panel) AuthMailReady() bool {
	return p.config.AdminSecurity.Mail == nil || p.authMailReady.Load()
}

// ReportAdminRecovery reports a spent recovery token in the server configuration.
func (p *Panel) ReportAdminRecovery(ctx context.Context) error {
	settings := p.config.AdminSecurity
	operations := p.operations.Load()
	if settings.RecoveryToken == "" || operations == nil {
		return nil
	}
	ctx = panelstore.WithPrefix(ctx, operations.prefix)
	used, err := adminauth.ConfiguredRecoveryUsed(ctx, settings)
	if err == nil && used {
		slog.WarnContext(ctx, "Remove the consumed FLINT_RECOVERY_TOKEN from the environment")
	}
	return err
}

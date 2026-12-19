package adminauth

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
func (p *Service) RunAuthMail(ctx context.Context) error {
	if p.config.Security.Mail == nil {
		return nil
	}
	prefix, registered := p.host.Registration()
	if !registered {
		return errors.New("flint: register the panel before running auth mail")
	}
	sender, err := adminauth.WorkerSender(ctx, p.config.Security.Mail)
	if err != nil {
		return err
	}
	ctx = panelstore.WithPrefix(ctx, prefix)
	if !p.config.Invitations {
		return adminauth.RunMailExcept(ctx, sender, adminauth.InvitationMailEvent, p.host.MailReady.Store)
	}
	return adminauth.RunMail(ctx, sender, p.host.MailReady.Store)
}

// RunAuthMailCleanup clears expired outbox payloads without sending mail.
// Run it instead of RunAuthMail when independent authentication has no transport.
// Supply the server's Laravel application context and join it on shutdown.
func (p *Service) RunAuthMailCleanup(ctx context.Context) error {
	prefix, registered := p.host.Registration()
	if !registered || !p.config.Enabled {
		return errors.New("flint: register the independent panel before running auth mail cleanup")
	}
	return adminauth.RunMailCleanup(panelstore.WithPrefix(ctx, prefix))
}

// AuthMailReady reports the outbox database's last observed status.
func (p *Service) AuthMailReady() bool {
	return p.config.Security.Mail == nil || p.host.MailReady.Load()
}

// ReportAdminRecovery reports a spent recovery token in the server configuration.
func (p *Service) ReportAdminRecovery(ctx context.Context) error {
	settings := p.config.Security
	prefix, registered := p.host.Registration()
	if settings.RecoveryToken == "" || !registered {
		return nil
	}
	ctx = panelstore.WithPrefix(ctx, prefix)
	used, err := adminauth.ConfiguredRecoveryUsed(ctx, settings)
	if err == nil && used {
		slog.WarnContext(ctx, "Remove the consumed FLINT_RECOVERY_TOKEN from the environment")
	}
	return err
}

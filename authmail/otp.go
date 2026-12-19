package authmail

import (
	"context"
	"errors"
	"io/fs"

	laravel "go.laravel.com"
	"go.laravel.com/db"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/otp"
)

// OTPConfig connects the standalone OTP package to the encrypted Flint mail outbox.
type OTPConfig struct {
	TablePrefix string
	Brand       string
	Templates   fs.FS
	Sender      flint.AuthMailSender
}

// OTPOutbox is a Laravel Go package and an outbox for otp.Service. Register
// one outbox and one schema-owning service per table prefix. Call Run with the
// application context and join it on shutdown.
type OTPOutbox struct {
	prefix   string
	brand    string
	settings adminauth.Settings
}

func NewOTP(config OTPConfig) (*OTPOutbox, error) {
	if config.Sender == nil {
		return nil, errors.New("flint: OTP mail sender is required")
	}
	prefix := config.TablePrefix
	if prefix == "" {
		prefix = panelstore.DefaultPrefix
	}
	if err := panelstore.ValidatePrefix(prefix); err != nil {
		return nil, err
	}
	settings, err := (adminauth.Settings{Mail: config.Sender, Templates: config.Templates}).PrepareOTPTemplates(prefix)
	if err != nil {
		return nil, err
	}
	return &OTPOutbox{prefix: prefix, brand: config.Brand, settings: settings}, nil
}

func (o *OTPOutbox) Register(registrar *laravel.Registrar) error {
	if err := o.settings.Validate(registrar.Config().App.URL); err != nil {
		return err
	}
	o.settings.RegisterMailViews(registrar)
	registrar.Migrations(adminauth.OTPOutboxMigrations(o.prefix)...)
	return nil
}

func (o *OTPOutbox) Enqueue(ctx context.Context, message otp.Message) (string, error) {
	if !db.InTransaction(ctx) || message.Channel != "email" {
		return "", errors.New("flint: OTP mail outbox requires an email in a transaction")
	}
	ctx = adminauth.WithMailPresentation(adminauth.OTPOutboxContext(ctx, o.prefix), message.Locale, o.brand)
	return adminauth.EnqueueTemplate(ctx, o.settings, message.Recipient, "host_otp_code", "code",
		adminauth.MailData{Code: message.Code, Purpose: message.Purpose}, true, message.ExpiresAt)
}

func (o *OTPOutbox) Cancel(ctx context.Context, id string) error {
	if !db.InTransaction(ctx) {
		return errors.New("flint: OTP mail cancellation requires a transaction")
	}
	return adminauth.CancelDelivery(adminauth.OTPOutboxContext(ctx, o.prefix), id)
}

func (o *OTPOutbox) Run(ctx context.Context) error {
	sender, err := adminauth.WorkerSender(ctx, o.settings.Mail)
	if err != nil {
		return err
	}
	return adminauth.RunMail(adminauth.OTPOutboxContext(ctx, o.prefix), sender, func(bool) {})
}

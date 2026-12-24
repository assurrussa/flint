// Package authmail connects Flint's transactional email worker to supported providers.
package authmail

import (
	"context"
	"errors"
	"net/http"
	standardmail "net/mail"
	"strings"
	"sync"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/mail"
	"go.laravel.com/mail/resend"
	"go.laravel.com/mail/ses"

	modadminauth "github.com/assurrussa/flint/internal/modules/adminauth"
)

// Sender is the host's explicitly selected transportation for auth mail.
type Sender = modadminauth.AuthMailSender

// Delivery is an immutable delivery attempt, including its expiry and ID.
type Delivery = modadminauth.AuthMailDelivery

var (
	// ErrRetry signals a temporary delivery failure such as HTTP 429.
	ErrRetry = modadminauth.ErrAuthMailRetry
	// ErrUnknown signals an ambiguous transport failure whose delivery status is unknown.
	ErrUnknown = modadminauth.ErrAuthMailUnknown

	errInvalid  = errors.New("invalid Flint email delivery")
	errRejected = errors.New("flint: email delivery rejected")
)

// Laravel selects a built-in Resend or SES transport. Flint prepares it with
// the worker's Laravel configuration, bypassing the host's mailer registry.
func Laravel(name string) Sender { return &laravelSender{name: name} }

// Transport adapts an explicit non-logging Laravel mail.Transport with an
// explicit sender address (for example an SMTP, Mailgun or custom provider
// transport). Logging transports are rejected so secret auth codes never reach
// application logs.
func Transport(from mail.Address, transport mail.Transport) Sender {
	return &transportSender{from: from, transport: transport}
}

// FromConfig adapts an explicit non-logging Laravel mail.Transport and binds
// the From address from MAIL_FROM_ADDRESS / MAIL_FROM_NAME in the application's
// Laravel configuration when the auth mail worker starts.
func FromConfig(transport mail.Transport) Sender {
	return &configuredTransportSender{transport: transport}
}

type configuredTransportSender struct {
	transport mail.Transport

	mu    sync.Mutex
	app   *config.Config
	ready *transportSender
}

func (s *configuredTransportSender) Validate() error {
	return validateTransport(s.transport)
}

func appConfigFrom(ctx context.Context) (cfg *config.Config, err error) {
	defer func() {
		if r := recover(); r != nil {
			cfg, err = nil, errors.New("flint: Laravel configuration is required in context for auth mail")
		}
	}()
	cfg = config.From(ctx)
	if cfg == nil {
		return nil, errors.New("flint: Laravel configuration is required in context for auth mail")
	}
	return cfg, nil
}

func (s *configuredTransportSender) PrepareAuthMail(ctx context.Context) (Sender, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	app, err := appConfigFrom(ctx)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ready != nil && s.app == app {
		return s.ready, nil
	}
	sender := &transportSender{
		from:      mail.Addr(app.Mail.FromAddress, app.Mail.FromName),
		transport: s.transport,
	}
	if err := sender.Validate(); err != nil {
		return nil, err
	}
	s.app, s.ready = app, sender
	return sender, nil
}

func (s *configuredTransportSender) Send(ctx context.Context, delivery Delivery) error {
	sender, err := s.PrepareAuthMail(ctx)
	if err != nil {
		return err
	}
	return sender.Send(ctx, delivery)
}

func validateTransport(transport mail.Transport) error {
	if transport == nil {
		return errors.New("flint: authmail transport is required")
	}
	switch transport.(type) {
	case mail.LogTransport, *mail.LogTransport:
		return errors.New("flint: logging transport cannot deliver private auth mail")
	default:
		return nil
	}
}

type laravelSender struct {
	name string

	// Keep direct calls to Laravel(name).Send reusable as well. A selector
	// shared by two applications must never reuse the other app's credentials.
	mu    sync.Mutex
	app   *config.Config
	ready *transportSender
}

func (s *laravelSender) Validate() error {
	switch s.name {
	case "resend", "ses":
		return nil
	default:
		return errors.New("flint: Laravel authmail transport must be resend or ses")
	}
}

func (s *laravelSender) PrepareAuthMail(ctx context.Context) (Sender, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	app, err := appConfigFrom(ctx)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ready != nil && s.app == app {
		return s.ready, nil
	}
	cfg := app.Mail
	sender := &transportSender{from: mail.Addr(cfg.FromAddress, cfg.FromName)}
	if s.name == "resend" {
		if cfg.Resend.Key == "" {
			return nil, errors.New("flint: RESEND_API_KEY is required for auth mail")
		}
		sender.transport = &resend.Transport{Key: cfg.Resend.Key}
	} else {
		sender.transport = ses.New(cfg.SES)
	}
	if err := sender.Validate(); err != nil {
		return nil, err
	}
	s.app, s.ready = app, sender
	return sender, nil
}

func (s *laravelSender) Send(ctx context.Context, delivery Delivery) error {
	sender, err := s.PrepareAuthMail(ctx)
	if err != nil {
		return err
	}
	return sender.Send(ctx, delivery)
}

type transportSender struct {
	from      mail.Address
	transport mail.Transport
}

func (s *transportSender) Validate() error {
	if err := validateTransport(s.transport); err != nil {
		return err
	}
	if !bareEmail(s.from.Email) {
		return errors.New("flint: MAIL_FROM_ADDRESS must be a bare email address for auth mail")
	}
	return nil
}

func (s *transportSender) Send(ctx context.Context, delivery Delivery) error {
	if !usable(delivery) {
		return errInvalid
	}
	ctx, cancel := context.WithDeadline(ctx, delivery.ExpiresAt)
	defer cancel()
	err := s.transport.Send(ctx, &mail.Email{
		ID: delivery.ID, From: s.from, To: []mail.Address{mail.Addr(delivery.To)},
		Subject: delivery.Subject, Text: delivery.Text, HTML: delivery.HTML,
	})
	if err == nil {
		return nil
	}
	if rejection, ok := errors.AsType[*mail.RejectedError](err); ok {
		switch {
		case rejection.Status == http.StatusTooManyRequests:
			return ErrRetry
		case rejection.Permanent():
			return errRejected
		}
	}
	return ErrUnknown
}

func usable(delivery Delivery) bool {
	return delivery.ID != "" && delivery.Event != "" && bareEmail(delivery.To) &&
		delivery.Subject != "" && !strings.ContainsAny(delivery.Subject, "\r\n") && delivery.Text != "" &&
		time.Now().Before(delivery.ExpiresAt)
}

func bareEmail(value string) bool {
	if strings.ContainsAny(value, "\r\n") {
		return false
	}
	address, err := standardmail.ParseAddress(value)
	return err == nil && address.Name == "" && address.Address == value
}

// Package authmail connects Flint's transactional email worker to supported providers.
package authmail

import (
	"context"
	"errors"
	"net/http"
	standardmail "net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/assurrussa/gonotify/transport"
	"github.com/assurrussa/gonotify/transport/notifyhub"
	"go.laravel.com/config"
	"go.laravel.com/mail"
	"go.laravel.com/mail/resend"
	"go.laravel.com/mail/ses"

	"github.com/assurrussa/flint"
)

var (
	errInvalid  = errors.New("invalid Flint email delivery")
	errRejected = errors.New("flint: email delivery rejected")
)

// Laravel selects an explicit, built-in Laravel Go transport by name. It uses
// the application's Laravel mail settings and bypasses the generic mailer
// registry, where a host can replace even a built-in name with a logging mailer.
func Laravel(name string) flint.AuthMailSender { return laravelSender{name: name} }

type laravelSender struct{ name string }

func (s laravelSender) Validate() error {
	switch s.name {
	case "resend", "ses":
		return nil
	default:
		return errors.New("flint: Laravel authmail transport must be resend or ses")
	}
}

func (s laravelSender) Send(ctx context.Context, delivery flint.AuthMailDelivery) error {
	if err := s.Validate(); err != nil {
		return err
	}
	cfg := config.From(ctx).Mail
	if !bareEmail(cfg.FromAddress) || !usable(delivery) {
		return errInvalid
	}
	var provider mail.Transport
	if s.name == "resend" {
		if cfg.Resend.Key == "" {
			return errInvalid
		}
		provider = &resend.Transport{Key: cfg.Resend.Key}
	} else {
		provider = ses.New(cfg.SES)
	}
	ctx, cancel := context.WithDeadline(ctx, delivery.ExpiresAt)
	defer cancel()
	err := provider.Send(ctx, &mail.Email{
		ID: delivery.ID, From: mail.Addr(cfg.FromAddress, cfg.FromName), To: []mail.Address{mail.Addr(delivery.To)},
		Subject: delivery.Subject, Text: delivery.Text,
	})
	if err == nil {
		return nil
	}
	if rejection, ok := errors.AsType[*mail.RejectedError](err); ok {
		switch {
		case rejection.Status == http.StatusTooManyRequests:
			return flint.ErrAuthMailRetry
		case rejection.Permanent():
			return errRejected
		}
	}
	return flint.ErrAuthMailUnknown
}

// NotifyHub sends confidential email with a stable idempotency key through the
// gateway's synchronous provider handoff API.
func NotifyHub(baseURL, projectKey, from string) (flint.AuthMailSender, error) {
	u, err := url.Parse(baseURL)
	if err != nil || strings.HasSuffix(strings.TrimRight(u.Path, "/"), "/v1/confidential-email") {
		return nil, errors.New("NOTIFYHUB_URL must be the gateway origin or deployment prefix")
	}
	client, err := notifyhub.New(notifyhub.Config{BaseURL: baseURL, ProjectKey: projectKey, Timeout: 10 * time.Second})
	if err != nil {
		return nil, err
	}
	sender := notifyHubSender{client: client, from: from}
	if err := sender.Validate(); err != nil {
		return nil, err
	}
	return sender, nil
}

type confidentialSender interface {
	SendConfidentialEmail(ctx context.Context, req notifyhub.ConfidentialEmailRequest) (notifyhub.ConfidentialEmailReceipt, error)
}

type notifyHubSender struct {
	client confidentialSender
	from   string
}

func (s notifyHubSender) Validate() error {
	if s.client == nil || !bareEmail(s.from) {
		return errors.New("AUTH_MAIL_FROM must be a bare email address and NotifyHub must be configured")
	}
	return nil
}

func (notifyHubSender) CanRetryUnknown() bool { return true }

func (s notifyHubSender) Send(ctx context.Context, delivery flint.AuthMailDelivery) error {
	if !usable(delivery) {
		return errInvalid
	}
	receipt, err := s.client.SendConfidentialEmail(ctx, notifyhub.ConfidentialEmailRequest{
		IdempotencyKey: "flint:auth:" + delivery.ID,
		Event:          "flint." + delivery.Event,
		ExpiresAt:      delivery.ExpiresAt,
		Email:          transport.EmailMessage{From: s.from, To: []string{delivery.To}, Subject: delivery.Subject, Text: delivery.Text},
	})
	if err == nil && receipt.Status == notifyhub.StatusAccepted {
		return nil
	}
	if failure, ok := errors.AsType[*notifyhub.ConfidentialEmailError](err); ok {
		switch failure.Outcome {
		case notifyhub.OutcomeRetryable:
			return flint.ErrAuthMailRetry
		case notifyhub.OutcomeNotSent:
			if failure.StatusCode == http.StatusTooManyRequests || failure.Code == "context_done" {
				return flint.ErrAuthMailRetry
			}
			return errRejected
		case notifyhub.OutcomeRejected, notifyhub.OutcomeSimulated:
			return errRejected
		case notifyhub.OutcomeUnknown:
			return flint.ErrAuthMailUnknown
		}
	}
	return flint.ErrAuthMailUnknown
}

func usable(delivery flint.AuthMailDelivery) bool {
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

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
		Subject: delivery.Subject, Text: delivery.Text, HTML: delivery.HTML,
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

// NotifyHub hands rendered email to NotifyHub's encrypted delivery queue.
// Keep the configured site and sender stable while Flint has pending mail.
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

type notificationSubmitter interface {
	Submit(ctx context.Context, req transport.Request) (transport.Receipt, error)
}

type notifyHubSender struct {
	client notificationSubmitter
	from   string
}

func (s notifyHubSender) Validate() error {
	if s.client == nil || !bareEmail(s.from) {
		return errors.New("AUTH_MAIL_FROM must be a bare email address and NotifyHub must be configured")
	}
	return nil
}

func (notifyHubSender) CanRetryUnknown() bool { return true }

// HandsOffDelivery reports that success means the gateway owns the queued message.
func (notifyHubSender) HandsOffDelivery() bool { return true }

func (s notifyHubSender) Send(ctx context.Context, delivery flint.AuthMailDelivery) error {
	_, err := s.SendWithReceipt(ctx, delivery)
	return err
}

func (s notifyHubSender) SendWithReceipt(ctx context.Context, delivery flint.AuthMailDelivery) (string, error) {
	if !usable(delivery) {
		return "", errInvalid
	}
	priority := transport.PriorityNormal
	if delivery.Secret {
		priority = transport.PriorityHigh
	}
	ctx, cancel := context.WithDeadline(ctx, delivery.ExpiresAt)
	defer cancel()
	receipt, err := s.client.Submit(ctx, transport.Request{
		IdempotencyKey: "flint:auth:" + delivery.ID,
		Event:          "flint." + delivery.Event,
		Priority:       priority,
		ExpiresAt:      &delivery.ExpiresAt,
		Email: &transport.EmailMessage{
			From: s.from, To: []string{delivery.To}, Subject: delivery.Subject, Text: delivery.Text, HTML: delivery.HTML,
		},
	})
	if err == nil && receipt.ID != "" {
		return receipt.ID, nil
	}
	return "", notifyHubOutcome(err)
}

func notifyHubOutcome(err error) error {
	if quota, ok := errors.AsType[*transport.QuotaError](err); ok {
		return retryMailAfterError{delay: quota.RetryAfter}
	}
	if errors.Is(err, transport.ErrInvalidRequest) || errors.Is(err, transport.ErrExpired) ||
		errors.Is(err, transport.ErrUnauthorized) || errors.Is(err, transport.ErrIdempotencyConflict) ||
		errors.Is(err, transport.ErrPayloadTooLarge) || errors.Is(err, transport.ErrNotFound) {
		return errRejected
	}
	if request, ok := errors.AsType[*transport.RequestError](err); ok &&
		request.StatusCode >= http.StatusBadRequest && request.StatusCode < http.StatusInternalServerError {
		return errRejected
	}
	// Failed I/O, a gateway 5xx or an invalid acknowledgment can occur after
	// the handoff commits. Reconcile with the original key and avoid leaking responses.
	return flint.ErrAuthMailUnknown
}

type retryMailAfterError struct{ delay time.Duration }

func (e retryMailAfterError) Error() string             { return flint.ErrAuthMailRetry.Error() }
func (e retryMailAfterError) Unwrap() error             { return flint.ErrAuthMailRetry }
func (e retryMailAfterError) RetryAfter() time.Duration { return e.delay }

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

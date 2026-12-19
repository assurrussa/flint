// Package authmail connects Flint's transactional email worker to supported providers.
package authmail

import (
	"context"
	"errors"
	"net/http"
	standardmail "net/mail"
	"net/url"
	"strings"
	"sync"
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

// Laravel selects a built-in Resend or SES transport. Flint prepares it with
// the worker's Laravel configuration, bypassing the host's mailer registry.
func Laravel(name string) flint.AuthMailSender { return &laravelSender{name: name} }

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

func (s *laravelSender) PrepareAuthMail(ctx context.Context) (flint.AuthMailSender, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	app := config.From(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.app == app {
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

func (s *laravelSender) Send(ctx context.Context, delivery flint.AuthMailDelivery) error {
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
	if !bareEmail(s.from.Email) {
		return errors.New("flint: MAIL_FROM_ADDRESS must be a bare email address for auth mail")
	}
	return nil
}

func (s *transportSender) Send(ctx context.Context, delivery flint.AuthMailDelivery) error {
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

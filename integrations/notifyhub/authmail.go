package notifyhub

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/assurrussa/gonotify/transport"
	gateway "github.com/assurrussa/gonotify/transport/notifyhub"

	"github.com/assurrussa/flint"
)

var (
	errInvalidAuthMail  = errors.New("invalid Flint email delivery")
	errRejectedAuthMail = errors.New("flint: email delivery rejected")
)

// AuthMail hands rendered authentication email to NotifyHub's encrypted delivery queue.
// Keep the configured site and sender stable while Flint has pending mail.
func AuthMail(baseURL, projectKey, from string) (flint.AuthMailSender, error) {
	u, err := url.Parse(baseURL)
	if err != nil || strings.HasSuffix(strings.TrimRight(u.Path, "/"), "/v1/confidential-email") {
		return nil, errors.New("NOTIFYHUB_URL must be the gateway origin or deployment prefix")
	}
	client, err := gateway.New(gateway.Config{BaseURL: baseURL, ProjectKey: projectKey, Timeout: 10 * time.Second})
	if err != nil {
		return nil, err
	}
	sender := authMailSender{client: client, from: from}
	if err := sender.Validate(); err != nil {
		return nil, err
	}
	return sender, nil
}

type authMailSubmitter interface {
	Submit(ctx context.Context, req transport.Request) (transport.Receipt, error)
}

type authMailSender struct {
	client authMailSubmitter
	from   string
}

func (s authMailSender) Validate() error {
	if s.client == nil || !bareEmail(s.from) {
		return errors.New("AUTH_MAIL_FROM must be a bare email address and NotifyHub must be configured")
	}
	return nil
}

func (authMailSender) CanRetryUnknown() bool { return true }

// HandsOffDelivery reports that success means the gateway owns the queued message.
func (authMailSender) HandsOffDelivery() bool { return true }

func (s authMailSender) Send(ctx context.Context, delivery flint.AuthMailDelivery) error {
	_, err := s.SendWithReceipt(ctx, delivery)
	return err
}

func (s authMailSender) SendWithReceipt(ctx context.Context, delivery flint.AuthMailDelivery) (string, error) {
	if !usableDelivery(delivery) {
		return "", errInvalidAuthMail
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
	return "", authMailOutcome(err)
}

func authMailOutcome(err error) error {
	if quota, ok := errors.AsType[*transport.QuotaError](err); ok {
		return retryMailAfterError{delay: quota.RetryAfter}
	}
	if errors.Is(err, transport.ErrInvalidRequest) || errors.Is(err, transport.ErrExpired) ||
		errors.Is(err, transport.ErrUnauthorized) || errors.Is(err, transport.ErrIdempotencyConflict) ||
		errors.Is(err, transport.ErrPayloadTooLarge) || errors.Is(err, transport.ErrNotFound) {
		return errRejectedAuthMail
	}
	if request, ok := errors.AsType[*transport.RequestError](err); ok &&
		request.StatusCode >= http.StatusBadRequest && request.StatusCode < http.StatusInternalServerError {
		return errRejectedAuthMail
	}
	// Failed I/O, a gateway 5xx or an invalid acknowledgment can occur after
	// the handoff commits. Reconcile with the original key and avoid leaking responses.
	return flint.ErrAuthMailUnknown
}

type retryMailAfterError struct{ delay time.Duration }

func (e retryMailAfterError) Error() string             { return flint.ErrAuthMailRetry.Error() }
func (e retryMailAfterError) Unwrap() error             { return flint.ErrAuthMailRetry }
func (e retryMailAfterError) RetryAfter() time.Duration { return e.delay }

func usableDelivery(delivery flint.AuthMailDelivery) bool {
	return delivery.ID != "" && delivery.Event != "" && bareEmail(delivery.To) &&
		delivery.Subject != "" && !strings.ContainsAny(delivery.Subject, "\r\n") && delivery.Text != "" &&
		time.Now().Before(delivery.ExpiresAt)
}

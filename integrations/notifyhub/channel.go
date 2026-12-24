// Package notifyhub adds an optional NotifyHub channel to Laravel notifications.
// It does not change the built-in mailer or Flint's authentication mail.
package notifyhub

import (
	"context"
	"errors"
	"net/mail"
	"reflect"
	"strings"
	"time"

	"github.com/assurrussa/gonotify/transport"
	laravel "go.laravel.com"
	"go.laravel.com/notification"
)

// Name is the channel name used in notification.Routes and queued jobs.
const Name = "notifyhub"

// Package registers the channel. Transport is normally gonotify's NotifyHub client.
// From is the gateway-approved sender for email; Telegram-only apps can omit it.
type Package struct {
	Transport transport.Transport
	From      string
}

// Route describes a recipient's destinations. Only destinations explicitly
// selected in Message are used. The zero Route skips the channel, as in Laravel.
type Route struct {
	Email          string
	TelegramChatID string
}

// Notifiable is implemented by models that receive messages through this channel.
// Alternatively send to notification.Routes{Name: Route{...}} without a model.
type Notifiable interface{ NotifyHubRoute() Route }

// Email is the already rendered email content. The route, not the template,
// owns the recipient address; the package owns the sender.
type Email struct {
	Subject string
	Text    string
	HTML    string
}

// Message selects email, Telegram, or explicitly both. Use one stable
// IdempotencyKey per logical delivery per recipient, preserved across retries.
type Message struct {
	IdempotencyKey string
	Event          string
	Priority       transport.Priority
	ExpiresAt      *time.Time
	Email          *Email
	TelegramText   string
}

// Validate lets Laravel reject invalid messages before sending or queueing.
func (m Message) Validate() error {
	if err := transport.ValidateIdempotencyKey(m.IdempotencyKey); err != nil {
		return err
	}
	if err := transport.ValidatePriority(m.Priority, m.ExpiresAt); err != nil {
		return err
	}
	if m.ExpiresAt != nil && m.ExpiresAt.Unix() <= time.Now().Unix() {
		return transport.ErrExpired
	}
	if strings.TrimSpace(m.Event) == "" || m.Email == nil && m.TelegramText == "" ||
		m.TelegramText != "" && strings.TrimSpace(m.TelegramText) == "" {
		return transport.ErrInvalidRequest
	}
	if m.Email != nil && (strings.TrimSpace(m.Email.Subject) == "" || strings.ContainsAny(m.Email.Subject, "\r\n") ||
		m.Email.Text == "" && m.Email.HTML == "") {
		return transport.ErrInvalidRequest
	}
	return nil
}

// Register installs the channel through Laravel's normal package mechanism.
func (p Package) Register(app *laravel.Registrar) error {
	if nilTransport(p.Transport) {
		return errors.New("notifyhub: configure a transport before registering the channel")
	}
	if p.From != "" && !bareEmail(p.From) {
		return errors.New("notifyhub: configure a bare sender email address")
	}
	app.NotificationChannels(notification.NewChannel(Name, Notifiable.NotifyHubRoute, p.submit))
	app.Services(probeCapability{})
	return nil
}

func nilTransport(t transport.Transport) bool {
	v := reflect.ValueOf(t)
	if !v.IsValid() {
		return true
	}
	switch v.Kind() {
	case reflect.Pointer, reflect.Func, reflect.Chan, reflect.Interface, reflect.Map, reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}

func bareEmail(s string) bool {
	if strings.ContainsAny(s, "\r\n") {
		return false
	}
	addr, err := mail.ParseAddress(s)
	return err == nil && addr.Name == "" && addr.Address == s
}

func (p Package) submit(ctx context.Context, route Route, msg Message) error {
	// Workers decode stored messages directly: validate again at handoff, not
	// only at dispatch, so an expired job cannot reach even a custom transport.
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := msg.Validate(); err != nil {
		return rejected{err}
	}
	req := transport.Request{Event: msg.Event, IdempotencyKey: msg.IdempotencyKey, Priority: msg.Priority, ExpiresAt: msg.ExpiresAt}
	if m := msg.Email; m != nil {
		if p.From == "" || !bareEmail(route.Email) {
			return rejected{transport.ErrInvalidRequest}
		}
		req.Email = &transport.EmailMessage{From: p.From, To: []string{route.Email}, Subject: m.Subject, Text: m.Text, HTML: m.HTML}
	}
	if msg.TelegramText != "" {
		if strings.TrimSpace(route.TelegramChatID) == "" {
			return rejected{transport.ErrInvalidRequest}
		}
		req.Telegram = &transport.TelegramMessage{ChatID: route.TelegramChatID, Text: msg.TelegramText}
	}
	if req.ExpiresAt != nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, *req.ExpiresAt)
		defer cancel()
	}
	receipt, err := p.Transport.Submit(ctx, req)
	if err == nil {
		if strings.TrimSpace(receipt.ID) == "" {
			return transport.ErrInvalidResponse
		}
		if probe, ok := ctx.Value(probeContextKey{}).(*probeReceipt); ok {
			probe.received = true
		}
		return nil
	}
	// Never put arbitrary provider response bodies, credentials or recipient
	// data into Laravel's failed-job record.
	for _, cause := range []error{
		transport.ErrInvalidRequest, transport.ErrExpired, transport.ErrIdempotencyConflict,
		transport.ErrPayloadTooLarge, transport.ErrUnauthorized, transport.ErrNotFound,
	} {
		if errors.Is(err, cause) {
			return rejected{cause}
		}
	}
	for _, cause := range []error{
		context.Canceled, context.DeadlineExceeded, transport.ErrQuotaExceeded, transport.ErrInvalidResponse,
	} {
		if errors.Is(err, cause) {
			return cause
		}
	}
	return transport.ErrTemporarilyUnavailable
}

// Permanent tells Laravel's worker not to retry a rejected delivery.
type rejected struct{ error }

func (r rejected) Unwrap() error { return r.error }
func (rejected) Permanent() bool { return true }

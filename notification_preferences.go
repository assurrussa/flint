package flint

import (
	"context"

	"github.com/assurrussa/flint/internal/modules/notifprefs"
	"github.com/assurrussa/flint/internal/panelweb"
)

const (
	// NotificationMail and NotificationTelegram are logical preferences, not delivery drivers.
	NotificationMail     = notifprefs.Mail
	NotificationTelegram = notifprefs.Telegram
	// NotificationDefault restores the event's project default; NotificationOff
	// disables an optional event for this principal.
	NotificationDefault = notifprefs.Default
	NotificationOff     = notifprefs.Off
)

var (
	// ErrNotificationKind means the host did not register this event.
	ErrNotificationKind = notifprefs.ErrKind
	// ErrNotificationNoRoute means the selected channel is disallowed or no longer verified.
	// No alternate delivery is implied, including for a required notification.
	ErrNotificationNoRoute = notifprefs.ErrNoRoute
	// ErrNotificationChoice means this event does not allow the requested choice.
	ErrNotificationChoice = notifprefs.ErrChoice
)

type (
	// NotificationKind defines the host's policy for one ordinary business event.
	NotificationKind = notifprefs.Kind
	// NotificationContact is a server-resolved, currently verified destination. Name
	// is the registered Laravel channel name (e.g. "mail", "telegram", "notifyhub");
	// Value has the route type expected by that channel. Never return unverified contacts.
	NotificationContact = notifprefs.Contact
	// NotificationPreferencesConfig enables preferences without installing a mailer,
	// Telegram bot, NotifyHub adapter, queue or authentication flow.
	NotificationPreferencesConfig = notifprefs.Config
	// TelegramSelfTest is an optional trusted adapter for a single verified
	// Telegram route. The browser never supplies a payload or a route.
	TelegramSelfTest = notifprefs.TelegramSelfTest
	// NotificationDelivery is the outcome of a preference lookup, not a sent receipt.
	// If Disabled is true, do not call Send or Queue.
	NotificationDelivery = notifprefs.Delivery
)

// NotificationPreferences installs per-account delivery preferences for host-defined
// events. Install Settings alongside it unless Headless is set.
func NotificationPreferences(cfg NotificationPreferencesConfig) Module {
	module := Module{ID: notifprefs.ModuleID}
	panelweb.SetModuleFeature(&module, notificationsFeature{cfg: notifprefs.New(cfg)})
	return module
}

type notificationsFeature struct {
	cfg *notifprefs.Service
}

// ResolvePreference looks up the current principal's policy before the host
// constructs its usual notification.Messages and calls notification.Send/Queue.
// Use the panel application's context and a verified recipient principal, with
// the same transport-independent admission policy required by other Go operations.
func (s InboxService) ResolvePreference(ctx context.Context, id string) (NotificationDelivery, error) {
	if s.panel.config.notifications == nil {
		return NotificationDelivery{}, ErrOperationUnavailable
	}
	ctx, _, err := s.panel.operationContext(ctx)
	if err != nil {
		return NotificationDelivery{}, err
	}
	principal, _ := PrincipalFrom(ctx)
	return s.panel.config.notifications.Resolve(ctx, principal, id)
}

// SetPreference changes an event choice for the verified principal
// on the panel application's context. The host must authenticate the acting
// account before binding the principal and enforce CSRF on its own HTTP form.
// It does not send a message. Use NotificationDefault or NotificationOff to
// restore the project default or turn off an optional event.
func (s InboxService) SetPreference(ctx context.Context, id, choice string) error {
	if s.panel.config.notifications == nil {
		return ErrOperationUnavailable
	}
	ctx, _, err := s.panel.operationContext(ctx)
	if err != nil {
		return err
	}
	principal, _ := PrincipalFrom(ctx)
	return s.panel.config.notifications.Set(ctx, principal, id, choice)
}

package flint

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"go.laravel.com/mail"
	"go.laravel.com/notification"

	"github.com/assurrussa/flint/internal/identifier"
	"github.com/assurrussa/flint/internal/panelweb"
)

const (
	// NotificationMail and NotificationTelegram are logical preferences, not delivery drivers.
	NotificationMail     = "mail"
	NotificationTelegram = "telegram"
	// NotificationDefault restores the event's project default; NotificationOff
	// disables an optional event for this principal.
	NotificationDefault = "default"
	NotificationOff     = "off"

	preferenceDefault = NotificationDefault
	preferenceOff     = NotificationOff
	maxNotificationID = 64
)

var (
	// ErrNotificationKind means the host did not register this event.
	ErrNotificationKind = errors.New("flint: unknown notification kind")
	// ErrNotificationNoRoute means the selected channel is disallowed or no longer verified.
	// No alternate delivery is implied, including for a required notification.
	ErrNotificationNoRoute = errors.New("flint: no verified route for the selected notification channel")
	// ErrNotificationChoice means this event does not allow the requested choice.
	ErrNotificationChoice = errors.New("flint: invalid notification preference")
)

// NotificationKind defines the host's policy for one ordinary business event.
type NotificationKind struct {
	ID       string
	Title    string
	Titles   map[string]string
	Channels []string
	Default  string
	Required bool
}

// NotificationContact is a server-resolved, currently verified destination. Name
// is the registered Laravel channel name (e.g. "mail", "telegram", "notifyhub");
// Value has the route type expected by that channel. Never return unverified contacts.
type NotificationContact struct {
	Name  string
	Value any
}

// NotificationPreferencesConfig enables preferences without installing a mailer,
// Telegram bot, NotifyHub adapter, queue or authentication flow.
type NotificationPreferencesConfig struct {
	// Headless installs preference resolution and storage without routes, a
	// Settings section, or a Telegram test. Use SetNotificationPreference
	// from trusted host code if the host supplies its own settings page.
	Headless bool
	Kinds    []NotificationKind
	// VerifiedContacts maps logical channels to the verified principal's own
	// destinations. Omit an unconfigured channel or an unverified destination.
	VerifiedContacts func(context.Context, Principal) (map[string]NotificationContact, error)
	// TelegramTest optionally tests one fixed synthetic message through the
	// real, registered channel. Nil disables both the button and its endpoint.
	TelegramTest TelegramSelfTest
}

// TelegramSelfTest is an optional trusted adapter for a single verified
// Telegram route. Ready must validate its installed driver and exact route
// type/name; Send must submit only its fixed probe and succeed only on a real
// provider acknowledgement. The browser never supplies a payload or a route.
type TelegramSelfTest interface {
	Ready(ctx context.Context, name string, route any) bool
	Send(ctx context.Context, name string, route any) error
}

// NotificationDelivery is the outcome of a preference lookup, not a sent receipt.
// If Disabled is true, do not call Send or Queue.
type NotificationDelivery struct {
	Channel  string
	Routes   notification.Routes
	Disabled bool
}

func (c *NotificationPreferencesConfig) clone() *NotificationPreferencesConfig {
	other := *c
	other.Kinds = slices.Clone(c.Kinds)
	for i, kind := range other.Kinds {
		other.Kinds[i].Channels = slices.Clone(kind.Channels)
		other.Kinds[i].Titles = maps.Clone(kind.Titles)
	}
	return &other
}

func (c *NotificationPreferencesConfig) validate() error {
	if c.Headless && c.TelegramTest != nil {
		return errors.New("flint: notification preferences with Headless cannot install the Telegram test")
	}
	if c.VerifiedContacts == nil || len(c.Kinds) == 0 {
		return errors.New("notification preferences require at least one kind and a verified contact resolver")
	}
	seen := map[string]bool{}
	hasTelegram := false
	for _, kind := range c.Kinds {
		if !notificationID(kind.ID) || seen[kind.ID] || strings.TrimSpace(kind.Title) == "" {
			return fmt.Errorf("invalid or duplicate notification kind %q", kind.ID)
		}
		seen[kind.ID] = true
		channels := map[string]bool{}
		for _, ch := range kind.Channels {
			if !notificationID(ch) || channels[ch] || ch == preferenceOff || ch == preferenceDefault {
				return fmt.Errorf("invalid or duplicate channel %q on %q", ch, kind.ID)
			}
			channels[ch] = true
		}
		if !channels[kind.Default] {
			return fmt.Errorf("default channel %q is not allowed for %q", kind.Default, kind.ID)
		}
		hasTelegram = hasTelegram || channels[NotificationTelegram]
	}
	if c.TelegramTest != nil && !hasTelegram {
		return errors.New("flint: Telegram test requires an explicitly configured Telegram channel")
	}
	return nil
}

func notificationID(id string) bool { return identifier.Notification(id) }

func (c *NotificationPreferencesConfig) kind(id string) (NotificationKind, error) {
	for _, kind := range c.Kinds {
		if kind.ID == id {
			return kind, nil
		}
	}
	return NotificationKind{}, ErrNotificationKind
}

func verifiedContact(contacts map[string]NotificationContact, ch string) (NotificationContact, bool) {
	contact, ok := contacts[ch]
	// Laravel skips an empty route. Do not advertise it as a usable contact.
	if !ok || contact.Name == "" || strings.TrimSpace(contact.Name) != contact.Name || contact.Value == nil ||
		reflect.ValueOf(contact.Value).IsZero() {
		return NotificationContact{}, false
	}
	if contact.Name == NotificationMail {
		email, valid := contact.Value.(mail.Address)
		if ch != NotificationMail || !valid || strings.TrimSpace(email.Email) == "" {
			return NotificationContact{}, false
		}
	}
	return contact, true
}

func (kind NotificationKind) effective(choice string) string {
	if choice == "" || choice == preferenceDefault || choice == preferenceOff && kind.Required {
		return kind.Default
	}
	return choice
}

// NotificationPreferences installs per-account delivery preferences for host-defined
// events. Install Settings alongside it unless Headless is set.
func NotificationPreferences(cfg NotificationPreferencesConfig) Module {
	cloned := cfg.clone()
	module := Module{ID: "flint.notifications"}
	panelweb.SetModuleFeature(&module, notificationsFeature{cfg: cloned})
	return module
}

type notificationsFeature struct {
	cfg *NotificationPreferencesConfig
}

// ResolveNotification looks up the current principal's policy before the host
// constructs its usual notification.Messages and calls notification.Send/Queue.
// Use the panel application's context and a verified recipient principal, with
// the same transport-independent admission policy required by other Go operations.
func (p *Panel) ResolveNotification(ctx context.Context, id string) (NotificationDelivery, error) {
	if p.config.notifications == nil {
		return NotificationDelivery{}, ErrOperationUnavailable
	}
	ctx, _, err := p.operationContext(ctx)
	if err != nil {
		return NotificationDelivery{}, err
	}
	principal, _ := PrincipalFrom(ctx)
	kind, err := p.config.notifications.kind(id)
	if err != nil {
		return NotificationDelivery{}, err
	}
	choice, err := readNotificationChoice(ctx, principal, id)
	if err != nil {
		return NotificationDelivery{}, err
	}
	channel := kind.effective(choice)
	if channel == preferenceOff {
		return NotificationDelivery{Disabled: true}, nil
	}
	if !slices.Contains(kind.Channels, channel) {
		return NotificationDelivery{}, ErrNotificationNoRoute
	}
	contacts, err := p.config.notifications.VerifiedContacts(ctx, principal)
	if err != nil {
		return NotificationDelivery{}, err
	}
	contact, ok := verifiedContact(contacts, channel)
	if !ok {
		return NotificationDelivery{}, ErrNotificationNoRoute
	}
	return NotificationDelivery{Channel: channel, Routes: notification.Routes{contact.Name: contact.Value}}, nil
}

// SetNotificationPreference changes an event choice for the verified principal
// on the panel application's context. The host must authenticate the acting
// account before binding the principal and enforce CSRF on its own HTTP form.
// It does not send a message. Use NotificationDefault or NotificationOff to
// restore the project default or turn off an optional event.
func (p *Panel) SetNotificationPreference(ctx context.Context, id, choice string) error {
	if p.config.notifications == nil {
		return ErrOperationUnavailable
	}
	ctx, _, err := p.operationContext(ctx)
	if err != nil {
		return err
	}
	principal, _ := PrincipalFrom(ctx)
	return p.config.notifications.set(ctx, principal, id, choice)
}

func (c *NotificationPreferencesConfig) set(ctx context.Context, principal Principal, id, choice string) error {
	kind, err := c.kind(id)
	if err != nil {
		return err
	}
	switch choice {
	case preferenceDefault:
	case preferenceOff:
		if kind.Required {
			return ErrNotificationChoice
		}
	default:
		if !slices.Contains(kind.Channels, choice) {
			return ErrNotificationChoice
		}
		contacts, err := c.VerifiedContacts(ctx, principal)
		if err != nil {
			return err
		}
		if _, ok := verifiedContact(contacts, choice); !ok {
			return ErrNotificationNoRoute
		}
	}
	return saveNotificationChoice(ctx, principal, kind.ID, choice)
}

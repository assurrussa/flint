// Package notifprefs owns per-account notification delivery preferences:
// event policy, verified-contact resolution, storage and the Settings page.
package notifprefs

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
	"github.com/assurrussa/flint/internal/panel"
)

const (
	// Mail and Telegram are logical preferences, not delivery drivers.
	Mail     = "mail"
	Telegram = "telegram"
	// Default restores the event's project default; Off disables an optional
	// event for this principal.
	Default = "default"
	Off     = "off"

	// ModuleID is the stable module identifier.
	ModuleID = "flint.notifications"

	maxID = 64
)

var (
	// ErrKind means the host did not register this event.
	ErrKind = errors.New("flint: unknown notification kind")
	// ErrNoRoute means the selected channel is disallowed or no longer verified.
	// No alternate delivery is implied, including for a required notification.
	ErrNoRoute = errors.New("flint: no verified route for the selected notification channel")
	// ErrChoice means this event does not allow the requested choice.
	ErrChoice = errors.New("flint: invalid notification preference")
)

// Kind defines the host's policy for one ordinary business event.
type Kind struct {
	ID       string
	Title    string
	Titles   map[string]string
	Channels []string
	Default  string
	Required bool
}

// Contact is a server-resolved, currently verified destination. Name is the
// registered Laravel channel name (e.g. "mail", "telegram", "notifyhub"); Value
// has the route type expected by that channel. Never return unverified contacts.
type Contact struct {
	Name  string
	Value any
}

// Config enables preferences without installing a mailer, Telegram bot,
// NotifyHub adapter, queue or authentication flow.
type Config struct {
	// Headless installs preference resolution and storage without routes, a
	// Settings section, or a Telegram test.
	Headless bool
	Kinds    []Kind
	// VerifiedContacts maps logical channels to the verified principal's own
	// destinations. Omit an unconfigured channel or an unverified destination.
	VerifiedContacts func(context.Context, panel.Principal) (map[string]Contact, error)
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

// Delivery is the outcome of a preference lookup, not a sent receipt.
// If Disabled is true, do not call Send or Queue.
type Delivery struct {
	Channel  string
	Routes   notification.Routes
	Disabled bool
}

// Service owns a snapshot of the host's preferences configuration.
type Service struct{ Config }

func New(c Config) *Service {
	other := c
	other.Kinds = slices.Clone(c.Kinds)
	for i, kind := range other.Kinds {
		other.Kinds[i].Channels = slices.Clone(kind.Channels)
		other.Kinds[i].Titles = maps.Clone(kind.Titles)
	}
	return &Service{Config: other}
}

// Validate reports an invalid configuration.
func (c *Service) Validate() error {
	if c.Headless && c.TelegramTest != nil {
		return errors.New("flint: notification preferences with Headless cannot install the Telegram test")
	}
	if c.VerifiedContacts == nil || len(c.Kinds) == 0 {
		return errors.New("notification preferences require at least one kind and a verified contact resolver")
	}
	seen := map[string]bool{}
	hasTelegram := false
	for _, kind := range c.Kinds {
		if !identifier.Notification(kind.ID) || seen[kind.ID] || strings.TrimSpace(kind.Title) == "" {
			return fmt.Errorf("invalid or duplicate notification kind %q", kind.ID)
		}
		seen[kind.ID] = true
		channels := map[string]bool{}
		for _, ch := range kind.Channels {
			if !identifier.Notification(ch) || channels[ch] || ch == Off || ch == Default {
				return fmt.Errorf("invalid or duplicate channel %q on %q", ch, kind.ID)
			}
			channels[ch] = true
		}
		if !channels[kind.Default] {
			return fmt.Errorf("default channel %q is not allowed for %q", kind.Default, kind.ID)
		}
		hasTelegram = hasTelegram || channels[Telegram]
	}
	if c.TelegramTest != nil && !hasTelegram {
		return errors.New("flint: Telegram test requires an explicitly configured Telegram channel")
	}
	return nil
}

// HasKind reports whether the host registered the event.
func (c *Service) HasKind(id string) bool {
	_, err := c.kind(id)
	return err == nil
}

func (c *Service) kind(id string) (Kind, error) {
	for _, kind := range c.Kinds {
		if kind.ID == id {
			return kind, nil
		}
	}
	return Kind{}, ErrKind
}

func verifiedContact(contacts map[string]Contact, ch string) (Contact, bool) {
	contact, ok := contacts[ch]
	// Laravel skips an empty route. Do not advertise it as a usable contact.
	if !ok || contact.Name == "" || strings.TrimSpace(contact.Name) != contact.Name || contact.Value == nil ||
		reflect.ValueOf(contact.Value).IsZero() {
		return Contact{}, false
	}
	if contact.Name == Mail {
		email, valid := contact.Value.(mail.Address)
		if ch != Mail || !valid || strings.TrimSpace(email.Email) == "" {
			return Contact{}, false
		}
	}
	return contact, true
}

func (kind Kind) effective(choice string) string {
	if choice == "" || choice == Default || choice == Off && kind.Required {
		return kind.Default
	}
	return choice
}

// Resolve looks up the principal's policy before the host constructs its
// usual notification.Messages. The context must be the panel application's
// context and principal a verified recipient.
func (c *Service) Resolve(ctx context.Context, principal panel.Principal, id string) (Delivery, error) {
	kind, err := c.kind(id)
	if err != nil {
		return Delivery{}, err
	}
	choice, err := readChoice(ctx, principal, id)
	if err != nil {
		return Delivery{}, err
	}
	channel := kind.effective(choice)
	if channel == Off {
		return Delivery{Disabled: true}, nil
	}
	if !slices.Contains(kind.Channels, channel) {
		return Delivery{}, ErrNoRoute
	}
	contacts, err := c.VerifiedContacts(ctx, principal)
	if err != nil {
		return Delivery{}, err
	}
	contact, ok := verifiedContact(contacts, channel)
	if !ok {
		return Delivery{}, ErrNoRoute
	}
	return Delivery{Channel: channel, Routes: notification.Routes{contact.Name: contact.Value}}, nil
}

// Set changes an event choice for the verified principal. It does not send a
// message. Use Default or Off to restore the project default or turn off an
// optional event.
func (c *Service) Set(ctx context.Context, principal panel.Principal, id, choice string) error {
	kind, err := c.kind(id)
	if err != nil {
		return err
	}
	switch choice {
	case Default:
	case Off:
		if kind.Required {
			return ErrChoice
		}
	default:
		if !slices.Contains(kind.Channels, choice) {
			return ErrChoice
		}
		contacts, err := c.VerifiedContacts(ctx, principal)
		if err != nil {
			return err
		}
		if _, ok := verifiedContact(contacts, choice); !ok {
			return ErrNoRoute
		}
	}
	return saveChoice(ctx, principal, kind.ID, choice)
}

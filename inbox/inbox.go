// Package inbox exposes the personal notification center and per-account delivery
// preference modules, contracts, constants, and errors.
package inbox

import (
	inboxmod "github.com/assurrussa/flint/internal/modules/inbox"
	"github.com/assurrussa/flint/internal/modules/notifprefs"
	"github.com/assurrussa/flint/internal/panelweb"
)

const (
	// Inbox is the Laravel channel name for persistent Flint messages.
	Inbox = inboxmod.ChannelName
	// Mail and Telegram are logical preferences, not delivery drivers.
	Mail     = notifprefs.Mail
	Telegram = notifprefs.Telegram
	// Default restores the event's project default; Off disables an optional event for this principal.
	Default = notifprefs.Default
	Off     = notifprefs.Off
)

var (
	// ErrConflict indicates reuse of a recipient's delivery key with different content.
	ErrConflict = inboxmod.ErrConflict
	// ErrKind means the host did not register this event.
	ErrKind = notifprefs.ErrKind
	// ErrNoRoute means the selected channel is disallowed or no longer verified.
	ErrNoRoute = notifprefs.ErrNoRoute
	// ErrChoice means this event does not allow the requested choice.
	ErrChoice = notifprefs.ErrChoice
)

type (
	// Service exposes personal notification delivery and channel preference operations.
	Service = inboxmod.FacadeService
	// Options controls personal history independently of channel preferences.
	Options = inboxmod.Options
	// Message is plain text intended for one verified recipient.
	Message = inboxmod.Message
	// PreferencesConfig enables per-account delivery preferences.
	PreferencesConfig = notifprefs.Config
	// Contact is a server-resolved, currently verified destination.
	Contact = notifprefs.Contact
	// Delivery is the outcome of a preference lookup, not a sent receipt.
	Delivery = notifprefs.Delivery
	// Kind defines the host's policy for one ordinary business event.
	Kind = notifprefs.Kind
	// TelegramSelfTest is an optional trusted adapter for a single verified Telegram route.
	TelegramSelfTest = notifprefs.TelegramSelfTest
)

// Module adds the personal inbox, Laravel channel and migration.
// A disabled module leaves previously delivered messages intact.
func Module(options ...Options) panelweb.Module {
	module, bind := inboxmod.New(options...)
	panelweb.SetModuleFeature(&module, inboxmod.Feature{Bind: bind})
	return module
}

// Preferences installs per-account delivery preferences for host-defined events.
// Install Settings alongside it unless Headless is set.
func Preferences(cfg PreferencesConfig) panelweb.Module {
	module := panelweb.Module{ID: notifprefs.ModuleID}
	panelweb.SetModuleFeature(&module, notifprefs.New(cfg))
	return module
}

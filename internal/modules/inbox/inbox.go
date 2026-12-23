// Package inbox owns the personal notification center: persistent messages, the
// Laravel notification channel, its routes and the shell state.
package inbox

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/notification"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/identifier"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	// ModuleID is the stable module identifier.
	ModuleID = "flint.inbox"
	// ChannelName is the Laravel channel name for persistent Flint messages.
	ChannelName = "flint-inbox"

	inboxPath = "/notifications"
	inboxPage = "Flint/Notifications"
)

// Options controls personal history independently of channel preferences.
type Options struct {
	// IntervalSeconds defaults to 30. A pointer to zero disables polling.
	IntervalSeconds *int
	// Scope must be supplied when the principal alone does not identify a tenant.
	Scope panel.OperationScope
	// ResolveReference checks record visibility and returns a panel URL, or an
	// empty string. Called only for authorized destinations.
	ResolveReference func(r *web.Request, destination, reference string) string
}

// Host bridges the panel concerns the inbox cannot own. The panel binds it once its registry exists.
type Host struct {
	// AuthorizeContext applies the panel's admission and access policies to a
	// recipient context and returns it bound to the panel's storage prefix.
	AuthorizeContext func(ctx context.Context) (context.Context, error)
	// IsVerifiedPanelRequest reports that ctx already carries this panel's
	// verified request identity for principal.
	IsVerifiedPanelRequest func(ctx context.Context, principal panel.Principal) bool
	// Prefix returns the panel's table prefix, or an error when the panel is
	// not registered with the caller's application.
	Prefix func(ctx context.Context) (string, error)
	// AvailableDestinations lists navigation targets visible to the request.
	AvailableDestinations func(r *web.Request) map[string]panelweb.NavigationItem
}

// Service is one panel's notification center.
type Service struct {
	seconds int
	scope   panel.OperationScope
	resolve func(*web.Request, string, string) string
	host    Host
}

// Feature carries the inbox service binder attached before panel compilation.
type Feature struct {
	Bind func(Host) *Service
}

// New snapshots the options before the reusable module is installed in any application.
func New(options ...Options) (panelweb.Module, func(Host) *Service) {
	var opts Options
	if len(options) != 0 {
		opts = options[0]
	}
	seconds := 30
	if opts.IntervalSeconds != nil {
		seconds = *opts.IntervalSeconds
	}
	module := panelweb.Module{
		ID: ModuleID, Package: channelPackage{}, Migrations: []db.Migration{Migration()},
		Slots:  []panelweb.Slot{{ID: ModuleID, Position: panelweb.SlotHeader, Order: 50}},
		Routes: routes(), Share: share,
		Validate: func() error {
			if len(options) > 1 || seconds < 0 || seconds > 86400 {
				return errors.New("flint: expected one inbox configuration with an interval of 0 to 86400 seconds")
			}
			return nil
		},
	}
	panelweb.SetRequiredTables(&module, map[string][]string{
		inboxHeads: {inboxOwner, inboxSeq},
		inboxTable: {
			"id", inboxOwner, inboxSeq, "kind", "title", inboxMessageColumn, "destination", "reference", inboxCreated, inboxRead,
		},
	})
	return module, func(host Host) *Service {
		return &Service{seconds: seconds, scope: opts.Scope, resolve: opts.ResolveReference, host: host}
	}
}

// Message is plain text intended for one verified recipient. Use a stable
// IdempotencyKey for each logical event. Never include secrets or credentials.
type Message struct {
	IdempotencyKey string
	Kind           string
	Title          string
	Message        string
	Destination    string
	Reference      string
}

// Validate applies the same limits to synchronous and queued deliveries.
func (m Message) Validate() error {
	for _, v := range []string{m.IdempotencyKey, m.Kind, m.Title, m.Message, m.Destination, m.Reference} {
		if !utf8.ValidString(v) || strings.ContainsRune(v, 0) {
			return errors.New("flint: invalid inbox text")
		}
	}
	if strings.TrimSpace(m.IdempotencyKey) == "" || len(m.IdempotencyKey) > 255 ||
		!identifier.Notification(m.Kind) || strings.TrimSpace(m.Title) == "" || len(m.Title) > 255 || len(m.Message) > 16384 {
		return errors.New("flint: invalid inbox message")
	}
	if m.Destination == "" && m.Reference != "" || m.Destination != "" && !identifier.Module.MatchString(m.Destination) ||
		len(m.Destination) > 255 || len(m.Reference) > 1024 {
		return errors.New("flint: invalid inbox destination")
	}
	return nil
}

// Messages supplies this notification to the inbox channel only.
func (m Message) Messages(context.Context, notification.Routes) (notification.Messages, error) {
	return notification.Messages{Channels: []any{m}}, nil
}

// Recipient is the queued route of one inbox. Its JSON fields are the wire
// format of queued deliveries.
type Recipient struct {
	Principal panel.Principal
	Partition string
}

func (r Recipient) key() string {
	return panel.OperationHash(panel.PreferenceKey(r.Principal), r.Partition)
}

// Contact is a verified inbox destination for the notification system.
type Contact struct {
	Name  string
	Value any
}

func (s *Service) recipient(ctx context.Context) (Recipient, error) {
	if !accesscheck.AllowsMutation(ctx) {
		return Recipient{}, resource.ErrForbidden
	}
	actor, err := panelweb.VerifiedPrincipal(ctx)
	if err != nil {
		return Recipient{}, err
	}
	if !utf8.ValidString(actor.Subject) {
		return Recipient{}, resource.ErrForbidden
	}
	target := Recipient{Principal: actor}
	if s.scope != nil {
		target.Partition, err = s.scope.Current(ctx, actor)
		if err != nil {
			return Recipient{}, err
		}
		if target.Partition == "" || !utf8.ValidString(target.Partition) {
			return Recipient{}, resource.ErrForbidden
		}
	}
	return target, nil
}

type channelPackage struct{}

func (channelPackage) Register(app *laravel.Registrar) error {
	app.NotificationChannels(notification.NewChannel(ChannelName,
		func(route Recipient) Recipient { return route }, func(ctx context.Context, route Recipient, msg Message) error {
			return laravel.ServicesOf[*Service](ctx).deliver(ctx, route, msg)
		}))
	return nil
}

// Contact returns a native verified destination for notification preferences.
// Bind the recipient, not the user who generated the event, to the application context.
func (s *Service) Contact(ctx context.Context) (Contact, error) {
	ctx, err := s.host.AuthorizeContext(ctx)
	if err != nil {
		return Contact{}, err
	}
	recipient, err := s.recipient(ctx)
	if err != nil {
		return Contact{}, err
	}
	return Contact{Name: ChannelName, Value: recipient}, nil
}

// Notify delivers to the verified recipient bound to ctx. On the same database
// it participates in an existing transaction. No queue or external provider is needed.
func (s *Service) Notify(ctx context.Context, msg Message) error {
	contact, err := s.Contact(ctx)
	if err != nil {
		return err
	}
	return notification.Send(ctx, msg, notification.Routes{contact.Name: contact.Value})
}

// QueueNotification enqueues a native Laravel notification. Workers must have a
// transport-independent admission policy and the same NotificationCenter module.
func (s *Service) QueueNotification(ctx context.Context, msg Message) error {
	contact, err := s.Contact(ctx)
	if err != nil {
		return err
	}
	return notification.Queue(ctx, msg, notification.Routes{contact.Name: contact.Value})
}

func (s *Service) restore(ctx context.Context, recipient Recipient) (context.Context, error) {
	ctx = panel.WithPrincipal(ctx, recipient.Principal)
	if s.scope == nil {
		return ctx, nil
	}
	restored, err := s.scope.Restore(ctx, recipient.Principal, recipient.Partition)
	if err != nil {
		return nil, err
	}
	if restored == nil {
		return nil, resource.ErrForbidden
	}
	return restored, nil
}

// deliver stores one message for recipient, rebuilding a trusted context when a
// queue worker runs outside the recipient's web request.
func (s *Service) deliver(ctx context.Context, recipient Recipient, msg Message) error {
	if err := msg.Validate(); err != nil {
		return err
	}
	prefix, err := s.host.Prefix(ctx)
	if err != nil {
		return err
	}
	ctx = panelstore.WithPrefix(panelstore.OperationWriter(ctx), prefix)
	// A queued delivery runs outside the recipient's web request. Rebuild its
	// trusted context without accepting a browser-supplied address.
	if !s.host.IsVerifiedPanelRequest(ctx, recipient.Principal) {
		restored, err := s.restore(ctx, recipient)
		if err != nil {
			return err
		}
		ctx = restored
	}
	ctx, err = s.host.AuthorizeContext(ctx)
	if err != nil {
		return err
	}
	current, err := s.recipient(ctx)
	if err != nil {
		return err
	}
	if current != recipient {
		return resource.ErrForbidden
	}
	return storeInbox(ctx, current.key(), msg)
}

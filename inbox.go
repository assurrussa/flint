package flint

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/notification"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/identifier"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	inboxModule = "flint.inbox"
	inboxPath   = "/notifications"
	inboxPage   = "Flint/Notifications"
	// NotificationInbox is the Laravel channel name for persistent Flint messages.
	NotificationInbox = "flint-inbox"
)

// NotificationCenterOptions controls personal history independently of channel preferences.
type NotificationCenterOptions struct {
	// IntervalSeconds defaults to 30. A pointer to zero disables polling.
	IntervalSeconds *int
	// Scope must be supplied when the principal alone does not identify a tenant.
	Scope OperationScope
	// ResolveReference checks record visibility and returns a panel URL using PanelURL,
	// or an empty string. Called only for authorized destinations.
	ResolveReference func(r *web.Request, destination, reference string) string
}

// NotificationCenter adds the personal inbox, Laravel channel and migration.
// A disabled module leaves previously delivered messages intact.
func NotificationCenter(options ...NotificationCenterOptions) Module {
	var cfg NotificationCenterOptions
	if len(options) > 0 {
		cfg = options[0]
	}
	seconds := 30
	if cfg.IntervalSeconds != nil {
		seconds = *cfg.IntervalSeconds
	}
	pkg := inboxPackage{seconds: seconds, scope: cfg.Scope, resolve: cfg.ResolveReference}
	module := Module{
		ID: inboxModule, Package: pkg, Migrations: []db.Migration{inboxMigration()},
		Slots: []Slot{{ID: inboxModule, Position: SlotHeader, Order: 50}},
		Validate: func() error {
			if len(options) > 1 || seconds < 0 || seconds > 86400 {
				return errors.New("flint: expected one inbox configuration with an interval of 0 to 86400 seconds")
			}
			return nil
		},
		Routes: inboxRoutes(), Share: shareInbox,
	}
	panelweb.SetCompileHooks(&module, nil, func(raw any) error {
		ctx, ok := raw.(*compileContext)
		if !ok {
			return errors.New("flint: invalid inbox compile context")
		}
		ctx.operations.inbox = &inboxService{inboxPackage: pkg, registry: ctx.registry}
		return nil
	})
	return module
}

type inboxPackage struct {
	seconds int
	scope   OperationScope
	resolve func(*web.Request, string, string) string
}

type inboxService struct {
	inboxPackage
	registry *registry
}

// InboxMessage is plain text intended for one verified recipient. Use a stable
// IdempotencyKey for each logical event. Never include secrets or credentials.
type InboxMessage struct {
	IdempotencyKey string
	Kind           string
	Title          string
	Message        string
	Destination    string
	Reference      string
}

// Validate applies the same limits to synchronous and queued deliveries.
func (m InboxMessage) Validate() error {
	for _, v := range []string{m.IdempotencyKey, m.Kind, m.Title, m.Message, m.Destination, m.Reference} {
		if !utf8.ValidString(v) || strings.ContainsRune(v, 0) {
			return errors.New("flint: invalid inbox text")
		}
	}
	if strings.TrimSpace(m.IdempotencyKey) == "" || len(m.IdempotencyKey) > 255 ||
		!identifier.Notification(m.Kind) || strings.TrimSpace(m.Title) == "" || len(m.Title) > 255 || len(m.Message) > 16384 {
		return errors.New("flint: invalid inbox message")
	}
	if m.Destination == "" && m.Reference != "" || m.Destination != "" && !moduleID.MatchString(m.Destination) ||
		len(m.Destination) > 255 || len(m.Reference) > 1024 {
		return errors.New("flint: invalid inbox destination")
	}
	return nil
}

type inboxRecipient struct {
	Principal Principal
	Partition string
}

func (r inboxRecipient) key() string {
	return operationHash(panel.PreferenceKey(r.Principal), r.Partition)
}

func (in *inboxService) recipient(ctx context.Context) (inboxRecipient, error) {
	if !accesscheck.AllowsMutation(ctx) {
		return inboxRecipient{}, resource.ErrForbidden
	}
	actor, err := verifiedPrincipal(ctx)
	if err != nil {
		return inboxRecipient{}, err
	}
	if !utf8.ValidString(actor.Subject) {
		return inboxRecipient{}, resource.ErrForbidden
	}
	target := inboxRecipient{Principal: actor}
	if in.scope != nil {
		target.Partition, err = in.scope.Current(ctx, actor)
		if err != nil {
			return inboxRecipient{}, err
		}
		if target.Partition == "" || !utf8.ValidString(target.Partition) {
			return inboxRecipient{}, resource.ErrForbidden
		}
	}
	return target, nil
}

func (inboxPackage) Register(app *laravel.Registrar) error {
	app.NotificationChannels(notification.NewChannel(NotificationInbox,
		func(route inboxRecipient) inboxRecipient { return route }, deliverInbox))
	return nil
}

// InboxContact returns a native verified destination for NotificationPreferencesConfig.
// Bind the recipient, not the user who generated the event, to the application context.
func (p *Panel) InboxContact(ctx context.Context) (NotificationContact, error) {
	ctx, in, err := p.inboxContext(ctx)
	if err != nil {
		return NotificationContact{}, err
	}
	recipient, err := in.recipient(ctx)
	if err != nil {
		return NotificationContact{}, err
	}
	return NotificationContact{Name: NotificationInbox, Value: recipient}, nil
}

// Notify delivers to the verified recipient bound to ctx. On the same database
// it participates in an existing transaction. No queue or external provider is needed.
func (p *Panel) Notify(ctx context.Context, msg InboxMessage) error {
	contact, err := p.InboxContact(ctx)
	if err != nil {
		return err
	}
	return notification.Send(ctx, msg, notification.Routes{contact.Name: contact.Value})
}

// QueueNotification enqueues a native Laravel notification. Workers must have a
// transport-independent admission policy and the same NotificationCenter module.
func (p *Panel) QueueNotification(ctx context.Context, msg InboxMessage) error {
	if p.config.Authorize == nil && p.config.access == nil {
		return resource.ErrForbidden
	}
	contact, err := p.InboxContact(ctx)
	if err != nil {
		return err
	}
	return notification.Queue(ctx, msg, notification.Routes{contact.Name: contact.Value})
}

// Messages supplies this notification to the inbox channel only.
func (m InboxMessage) Messages(notification.Routes) (notification.Messages, error) {
	return notification.Messages{Channels: []any{m}}, nil
}

func (p *Panel) inboxContext(ctx context.Context) (context.Context, *inboxService, error) {
	ops := p.operations.Load()
	if ops == nil || ops.app != config.From(ctx) {
		return nil, nil, ErrPanelNotRegistered
	}
	if ops.inbox == nil {
		return nil, nil, ErrOperationUnavailable
	}
	if !accesscheck.AllowsMutation(ctx) || laravelmodel.UsesSeparateWriter(ctx) {
		return nil, nil, resource.ErrForbidden
	}
	principal, err := verifiedPrincipal(ctx)
	if err != nil {
		return nil, nil, err
	}
	ctx = panelstore.WithPrefix(ctx, ops.prefix)
	if identity, ok := ctx.Value(verifiedPanelRequest{}).(accessIdentity); ok && identity == (accessIdentity{p, principal}) {
		return ctx, ops.inbox, nil
	}
	if err = p.directHostPolicy(ctx, principal); err != nil {
		return nil, nil, err
	}
	if p.config.independentAuth {
		if principal.Namespace != panel.AdminNamespace {
			return nil, nil, resource.ErrForbidden
		}
		if err = p.verifyUploadActor(ctx); err != nil {
			return nil, nil, err
		}
	}
	if p.config.access != nil {
		decision, err := p.operationDecision(ctx, principal)
		if err != nil {
			return nil, nil, err
		}
		ctx = accesscheck.Bind(ctx, decision)
		ctx = context.WithValue(ctx, operationAccessKey{}, p)
	}
	return ctx, ops.inbox, nil
}

func (in *inboxService) restore(ctx context.Context, recipient inboxRecipient) (context.Context, error) {
	ctx = WithPrincipal(ctx, recipient.Principal)
	if in.scope == nil {
		return ctx, nil
	}
	restored, err := in.scope.Restore(ctx, recipient.Principal, recipient.Partition)
	if err != nil {
		return nil, err
	}
	if restored == nil {
		return nil, resource.ErrForbidden
	}
	return restored, nil
}

func deliverInbox(ctx context.Context, recipient inboxRecipient, msg InboxMessage) error {
	if err := msg.Validate(); err != nil {
		return err
	}
	p := From(ctx)
	ops := p.operations.Load()
	if ops == nil || ops.inbox == nil {
		return ErrOperationUnavailable
	}
	ctx = panelstore.WithPrefix(operationWriter(ctx), ops.prefix)
	// A queued delivery runs outside the recipient's web request. Rebuild its
	// trusted context without accepting a browser-supplied address.
	identity, _ := ctx.Value(verifiedPanelRequest{}).(accessIdentity)
	if identity != (accessIdentity{p, recipient.Principal}) {
		restored, err := ops.inbox.restore(ctx, recipient)
		if err != nil {
			return err
		}
		ctx = restored
	}
	ctx, in, err := p.inboxContext(ctx)
	if err != nil {
		return err
	}
	current, err := in.recipient(ctx)
	if err != nil {
		return err
	}
	if current != recipient {
		return resource.ErrForbidden
	}
	return storeInbox(ctx, current.key(), msg)
}

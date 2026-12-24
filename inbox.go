package flint

import (
	"context"
	"errors"

	"go.laravel.com/config"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/modules/inbox"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

// NotificationInbox is the Laravel channel name for persistent Flint messages.
const NotificationInbox = inbox.ChannelName

// ErrInboxConflict indicates reuse of a recipient's delivery key with different content.
var ErrInboxConflict = inbox.ErrConflict

type (
	// NotificationCenterOptions controls personal history independently of channel preferences.
	NotificationCenterOptions = inbox.Options
	// InboxMessage is plain text intended for one verified recipient. Use a stable
	// IdempotencyKey for each logical event. Never include secrets or credentials.
	InboxMessage = inbox.Message
)

// NotificationCenter adds the personal inbox, Laravel channel and migration.
// A disabled module leaves previously delivered messages intact.
func NotificationCenter(options ...NotificationCenterOptions) Module {
	module, bind := inbox.New(options...)
	panelweb.SetCompileHooks(&module, nil, func(raw any) error {
		ctx, ok := raw.(*compileContext)
		if !ok {
			return errors.New("flint: invalid inbox compile context")
		}
		host := ctx.panel.inboxHost()
		host.AvailableDestinations = ctx.registry.AvailableDestinations
		ctx.operations.inbox = bind(host)
		return nil
	})
	return module
}

// InboxService exposes personal notification delivery and channel preference operations.
type InboxService struct {
	panel *Panel
}

// Inbox returns the personal inbox and notification preference operations for this panel.
func (p *Panel) Inbox() InboxService { return InboxService{panel: p} }

// Contact returns a native verified destination for NotificationPreferencesConfig.
// Bind the recipient, not the user who generated the event, to the application context.
func (s InboxService) Contact(ctx context.Context) (NotificationContact, error) {
	service, err := s.panel.inboxService(ctx)
	if err != nil {
		return NotificationContact{}, err
	}
	contact, err := service.Contact(ctx)
	return NotificationContact{Name: contact.Name, Value: contact.Value}, err
}

// Notify delivers to the verified recipient bound to ctx. On the same database
// it participates in an existing transaction. No queue or external provider is needed.
func (s InboxService) Notify(ctx context.Context, msg InboxMessage) error {
	service, err := s.panel.inboxService(ctx)
	if err != nil {
		return err
	}
	return service.Notify(ctx, msg)
}

// Queue enqueues a native Laravel notification. Workers must have a
// transport-independent admission policy and the same NotificationCenter module.
func (s InboxService) Queue(ctx context.Context, msg InboxMessage) error {
	if !s.panel.transportIndependentAuth() {
		return resource.ErrForbidden
	}
	service, err := s.panel.inboxService(ctx)
	if err != nil {
		return err
	}
	return service.QueueNotification(ctx, msg)
}

func (p *Panel) transportIndependentAuth() bool {
	return p.config.Authorize != nil || p.config.access != nil
}

func (p *Panel) inboxService(ctx context.Context) (*inbox.Service, error) {
	ops := p.operations.Load()
	if ops == nil || ops.app != config.From(ctx) {
		return nil, ErrPanelNotRegistered
	}
	if ops.inbox == nil {
		return nil, ErrOperationUnavailable
	}
	return ops.inbox, nil
}

func (p *Panel) inboxHost() inbox.Host {
	return inbox.Host{
		AuthorizeContext: p.inboxContext,
		IsVerifiedPanelRequest: func(ctx context.Context, principal Principal) bool {
			identity, _ := ctx.Value(verifiedPanelRequest{}).(accessIdentity)
			return identity == accessIdentity{p, principal}
		},
		Prefix: func(ctx context.Context) (string, error) {
			ops := p.operations.Load()
			if ops == nil || ops.app != config.From(ctx) {
				return "", ErrPanelNotRegistered
			}
			if ops.inbox == nil {
				return "", ErrOperationUnavailable
			}
			return ops.prefix, nil
		},
	}
}

func (p *Panel) inboxContext(ctx context.Context) (context.Context, error) {
	ops := p.operations.Load()
	if _, err := p.inboxService(ctx); err != nil {
		return nil, err
	}
	if !accesscheck.AllowsMutation(ctx) || laravelmodel.UsesSeparateWriter(ctx) {
		return nil, resource.ErrForbidden
	}
	principal, err := verifiedPrincipal(ctx)
	if err != nil {
		return nil, err
	}
	ctx = panelstore.WithPrefix(ctx, ops.prefix)
	if identity, ok := ctx.Value(verifiedPanelRequest{}).(accessIdentity); ok && identity == (accessIdentity{p, principal}) {
		return ctx, nil
	}
	if err = p.directHostPolicy(ctx, principal); err != nil {
		return nil, err
	}
	if p.config.independentAuth {
		if principal.Namespace != panel.AdminNamespace {
			return nil, resource.ErrForbidden
		}
		if err = p.verifyUploadActor(ctx); err != nil {
			return nil, err
		}
	}
	if p.config.access != nil {
		decision, err := p.operationDecision(ctx, principal)
		if err != nil {
			return nil, err
		}
		ctx = accesscheck.Bind(ctx, decision)
		ctx = context.WithValue(ctx, operationAccessKey{}, p)
	}
	return ctx, nil
}

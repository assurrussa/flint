package flint

import (
	"context"

	"go.laravel.com/config"

	"github.com/assurrussa/flint/inbox"
	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/laravelmodel"
	inboxmod "github.com/assurrussa/flint/internal/modules/inbox"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

func compileInboxAfter(ctx *compileContext) error {
	feature, ok := panelweb.ModuleFeature(ctx.module).(inboxmod.Feature)
	if !ok || feature.Bind == nil {
		return nil
	}
	host := ctx.panel.inboxHost()
	host.AvailableDestinations = ctx.registry.AvailableDestinations
	ctx.operations.inbox = feature.Bind(host)
	return nil
}

// Inbox returns the personal inbox and notification preference operations for this panel.
func (p *Panel) Inbox() inbox.Service {
	return inboxmod.NewFacadeService(
		p.inboxContact,
		p.inboxNotify,
		p.inboxQueue,
		p.resolvePreference,
		p.setPreference,
	)
}

func (p *Panel) inboxContact(ctx context.Context) (inbox.Contact, error) {
	service, err := p.inboxService(ctx)
	if err != nil {
		return inbox.Contact{}, err
	}
	contact, err := service.Contact(ctx)
	return inbox.Contact{Name: contact.Name, Value: contact.Value}, err
}

func (p *Panel) inboxNotify(ctx context.Context, msg inbox.Message) error {
	service, err := p.inboxService(ctx)
	if err != nil {
		return err
	}
	return service.Notify(ctx, msg)
}

func (p *Panel) inboxQueue(ctx context.Context, msg inbox.Message) error {
	if !p.transportIndependentAuth() {
		return resource.ErrForbidden
	}
	service, err := p.inboxService(ctx)
	if err != nil {
		return err
	}
	return service.QueueNotification(ctx, msg)
}

func (p *Panel) resolvePreference(ctx context.Context, id string) (inbox.Delivery, error) {
	if p.config.notifications == nil {
		return inbox.Delivery{}, ErrOperationUnavailable
	}
	ctx, _, err := p.operationContext(ctx)
	if err != nil {
		return inbox.Delivery{}, err
	}
	principal, _ := PrincipalFrom(ctx)
	return p.config.notifications.Resolve(ctx, principal, id)
}

func (p *Panel) setPreference(ctx context.Context, id, choice string) error {
	if p.config.notifications == nil {
		return ErrOperationUnavailable
	}
	ctx, _, err := p.operationContext(ctx)
	if err != nil {
		return err
	}
	principal, _ := PrincipalFrom(ctx)
	return p.config.notifications.Set(ctx, principal, id, choice)
}

func (p *Panel) transportIndependentAuth() bool {
	return p.config.Authorize != nil || p.config.access != nil
}

func (p *Panel) inboxService(ctx context.Context) (*inboxmod.Service, error) {
	ops := p.operations.Load()
	if ops == nil || ops.app != config.From(ctx) {
		return nil, ErrPanelNotRegistered
	}
	if ops.inbox == nil {
		return nil, ErrOperationUnavailable
	}
	return ops.inbox, nil
}

func (p *Panel) inboxHost() inboxmod.Host {
	return inboxmod.Host{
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

package flint

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	modadminauth "github.com/assurrussa/flint/internal/modules/adminauth"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbaccache"
	"github.com/assurrussa/flint/resource"
)

const independentAuthModuleID = "flint.independent-auth"

// IndependentAuthConfig configures Flint's separate administrator accounts,
// browser sessions, MFA, optional SSO, invitations and default profile.
type IndependentAuthConfig = modadminauth.Options

type independentAuthFeature struct {
	cfg IndependentAuthConfig
	err error
}

// IndependentAuth enables Flint's own administrator accounts and a separate
// browser session scoped under the panel's BasePath.
func IndependentAuth(cfg ...IndependentAuthConfig) Module {
	var settings IndependentAuthConfig
	var err error
	if len(cfg) > 1 {
		err = errors.New("flint: expected at most one IndependentAuthConfig")
	} else if len(cfg) == 1 {
		settings = cfg[0]
		if settings.Profile != nil {
			copied := *settings.Profile
			copied.Fields = slices.Clone(copied.Fields)
			settings.Profile = &copied
		}
	}
	module := Module{ID: independentAuthModuleID}
	panelweb.SetModuleFeature(&module, independentAuthFeature{cfg: settings, err: err})
	panelweb.SetCompileHooks(&module, compileIndependentBefore, compileIndependentAfter)
	return module
}

func compileIndependentBefore(raw any) error {
	ctx, ok := raw.(*compileContext)
	if !ok {
		return errors.New("flint: invalid independent auth compile context")
	}
	if ctx.invitation != nil {
		invitation := ctx.invitation.InvitationModule(ctx.modules, accessAdministratorsID, accessAdministratorsPath)
		ctx.modules = append(ctx.modules, invitation)
	}
	return nil
}

func compileIndependentAfter(raw any) error {
	ctx, ok := raw.(*compileContext)
	if !ok {
		return errors.New("flint: invalid independent auth compile context")
	}
	for _, page := range []string{modadminauth.AccountSecurityPage, modadminauth.GuestPage} {
		if !slices.Contains(ctx.bundle.Pages, page) {
			return fmt.Errorf("independent authentication requires page %q in the selected client", page)
		}
	}
	for _, route := range ctx.registry.Routes {
		if modadminauth.IsAdminAuthRoute(route.Path) || (ctx.invitation != nil && route.Path == modadminauth.InvitationAcceptRoute) {
			return fmt.Errorf("flint: independent authentication reserves %s%s", ctx.panel.config.BasePath, route.Path)
		}
	}
	return nil
}

type (
	AdminSecurityConfig        = modadminauth.AdminSecurityConfig
	MFAPolicy                  = modadminauth.MFAPolicy
	AuthMailSender             = modadminauth.AuthMailSender
	AuthMailDelivery           = modadminauth.AuthMailDelivery
	AdminSSO                   = modadminauth.SSOProvider
	AdminSSOWithCallback       = modadminauth.SSOWithCallback
	SSOProof                   = modadminauth.SSOProof
	IndependentRealtimeSession = modadminauth.RealtimeSession
	invitationPanel            = modadminauth.InvitationPanel
)

const (
	MFAOff                  = modadminauth.MFAOff
	MFAOptional             = modadminauth.MFAOptional
	MFARequired             = modadminauth.MFARequired
	AdminSSOCallback        = modadminauth.AdminSSOCallback
	AdminInvitationsRecover = modadminauth.AdminInvitationsRecover
)

var (
	ErrAuthMailRetry   = modadminauth.ErrAuthMailRetry
	ErrAuthMailUnknown = modadminauth.ErrAuthMailUnknown
	ErrSSOMFA          = modadminauth.ErrSSOMFA
	ErrSSOUnavailable  = modadminauth.ErrSSOUnavailable
)

func adminConfig(c panelConfig) modadminauth.Config {
	return modadminauth.Config{
		Enabled: c.independentAuth, BasePath: c.BasePath, LoginURL: c.LoginURL, TablePrefix: c.TablePrefix,
		Options: modadminauth.Options{
			Security: c.adminSecurity, SSO: c.adminSSO, FirstAdminSetupToken: c.firstAdminSetupToken,
			Profile: c.adminProfile, Invitations: c.adminInvitations,
		},
	}
}

func (p *Panel) adminHooks() modadminauth.HostHooks {
	return modadminauth.HostHooks{
		UsesBuiltInAccess:  p.setupUsesBuiltInAccess,
		PublishOwnerChange: p.publishAdminOwnerChange,
		NotifyAccessChange: p.NotifyAccessChange,
		RealtimeContext:    p.independentRealtimeContext,
		Registration: func() (string, bool) {
			if ops := p.operations.Load(); ops != nil {
				return ops.prefix, true
			}
			return "", false
		},
		MailReady: &p.authMailReady,
	}
}

func (p *Panel) adminService() *modadminauth.Service {
	return modadminauth.New(adminConfig(p.config), p.adminHooks())
}

func (h *panelHandler) adminHandler() *modadminauth.Handler {
	hooks := h.panel.adminHooks()
	hooks.BindAdmission = h.bindIndependentAdmission
	hooks.RenderPanel = h.render
	routes := make([]modadminauth.ReturnRoute, len(h.registry.Routes))
	for j, r := range h.registry.Routes {
		routes[j] = modadminauth.ReturnRoute{Method: r.Method, Path: r.Path, Page: r.Page}
	}
	service := modadminauth.New(adminConfig(h.config), hooks)
	return service.Handler(h.invitation, routes, h.registry.Pages, h.registry.Modules[panelweb.AppearanceID])
}

func (p *Panel) newInvitationPanel(c *config.Config, prefix string) (*invitationPanel, error) {
	return p.adminService().NewInvitationPanel(c, prefix)
}

func (h *panelHandler) configureIndependentSession(r *laravel.Registrar, prefix string) error {
	var err error
	h.operations.adminSessionCookie, err = modadminauth.SessionCookie(r, prefix)
	return err
}

func independentProfileModule(c panelConfig) Module {
	return modadminauth.ProfileModule(adminConfig(c))
}

func validateAdminSetup(c panelConfig) error { return modadminauth.ValidateSetup(adminConfig(c)) }

func (p *Panel) adminProvisionCommands(prefix string) []laravel.Command {
	return p.adminService().ProvisionCommands(prefix)
}

func authText(lang, text string) string { return modadminauth.Text(lang, text) }

func (h *panelHandler) bindIndependentAdmission(r *web.Request, id int64) (*web.Request, error) {
	principal := Principal{Namespace: panel.AdminNamespace, Subject: strconv.FormatInt(id, 10)}
	r = withAccessPanel(r.WithContext(WithPrincipal(r.Context(), principal)), h.panel)
	if err := h.panelAdmission(r); err != nil {
		return r, err
	}
	ctx, err := h.panel.bindAccess(r.Context(), principal)
	return r.WithContext(ctx), err
}

func (p *Panel) setupUsesBuiltInAccess() bool {
	return p.config.access != nil && p.config.access.Source == nil
}

func (p *Panel) publishAdminOwnerChange(ctx context.Context, prefix string, generation uint64) {
	if generation == 0 {
		return
	}
	if runtime := p.accessRuntime(); runtime != nil {
		if err := runtime.PublishChange(ctx, generation); err != nil {
			slog.WarnContext(ctx, "Flint owner change committed. The access catalog will refresh on schedule.")
		}
		return
	}
	bus, err := p.accessBus(ctx, prefix)
	if err != nil || rbaccache.Publish(ctx, bus, generation) != nil {
		slog.WarnContext(ctx, "Flint owner change committed. The access catalog will refresh on schedule.")
	}
}

func (p *Panel) independentRealtimeContext(ctx context.Context) (context.Context, error) {
	if !p.config.independentAuth {
		return nil, resource.ErrForbidden
	}
	ops := p.operations.Load()
	if ops == nil || ops.app != config.From(ctx) {
		return nil, ErrPanelNotRegistered
	}
	ctx = panelstore.WithPrefix(ctx, ops.prefix)
	return adminauth.WithSessionCookie(ctx, ops.adminSessionCookie), nil
}

// GuestAuthView applies Flint's public brand and guest preferences to a host-owned form.
func GuestAuthView(r *web.Request, tablePrefix, name string, data any) *web.Response {
	return modadminauth.GuestAuthView(r, tablePrefix, name, data)
}

func (p *Panel) RunAuthMail(ctx context.Context) error {
	return p.adminService().RunAuthMail(ctx)
}

func (p *Panel) RunAuthMailCleanup(ctx context.Context) error {
	return p.adminService().RunAuthMailCleanup(ctx)
}

func (p *Panel) AuthMailReady() bool {
	return p.adminService().AuthMailReady()
}

func (p *Panel) ReportAdminRecovery(ctx context.Context) error {
	return p.adminService().ReportAdminRecovery(ctx)
}

func (p *Panel) ReportAdminSetup(ctx context.Context) error {
	return p.adminService().ReportAdminSetup(ctx)
}

func (p *Panel) IndependentSessionMiddleware(r *web.Request, next web.Next) *web.Response {
	return p.adminService().IndependentSessionMiddleware(r, next)
}

func (p *Panel) IndependentRealtimeIdentity(r *web.Request) (IndependentRealtimeSession, error) {
	return p.adminService().IndependentRealtimeIdentity(r)
}

func (p *Panel) ReadIndependentRealtimeSession(
	ctx context.Context, reference string,
) (IndependentRealtimeSession, error) {
	return p.adminService().ReadIndependentRealtimeSession(ctx, reference)
}

func (p *Panel) AdminSSOCallbackPath() string {
	return p.adminService().AdminSSOCallbackPath()
}

func (p *Panel) ReadyAdminSSO(ctx context.Context) error {
	return p.adminService().ReadyAdminSSO(ctx)
}

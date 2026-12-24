package flint

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"time"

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
	"github.com/assurrussa/flint/sociallogin"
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
		settings.SocialProviders = slices.Clone(settings.SocialProviders)
		settings.Providers = slices.Clone(settings.Providers)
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
	if !ctx.bundle.DevHMR {
		for _, page := range []string{modadminauth.AccountSecurityPage, modadminauth.GuestPage} {
			if !slices.Contains(ctx.bundle.Pages, page) {
				return fmt.Errorf("independent authentication requires page %q in the selected client", page)
			}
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
	// AdminSecurityConfig configures optional security features of IndependentAuth.
	AdminSecurityConfig = modadminauth.AdminSecurityConfig
	// MFAPolicy defines when independent password sign-in needs a second factor.
	MFAPolicy               = modadminauth.MFAPolicy
	EmailVerificationPolicy = adminauth.EmailPolicy
	// AuthMailSender is the host's explicitly selected transportation for auth mail.
	AuthMailSender = modadminauth.AuthMailSender
	// AuthMailDelivery is an immutable delivery attempt, including its expiry and ID.
	AuthMailDelivery = modadminauth.AuthMailDelivery
	// AdminSSO is the explicit browser identity integration for IndependentAuth.
	AdminSSO = modadminauth.SSOProvider
	// SSOProvider names one adapter in IndependentAuthConfig.Providers.
	SSOProvider = modadminauth.Provider
	// SocialProvider selects a Laravel Social driver for independent sign-in.
	SocialProvider = sociallogin.Provider
	// AdminSSOWithCallback is supported by providers that can move their browser
	// callback route when the panel is mounted away from /admin.
	AdminSSOWithCallback = modadminauth.SSOWithCallback
	// SSOProof contains verified identity and the provider session ownership fence.
	// Transient carries provider-owned callback state and is excluded from sessions.
	SSOProof = modadminauth.SSOProof
	// IndependentRealtimeSession is an observation of a server-side Flint session.
	// SessionRef is for a trusted authorization service. Keep it out of browser responses.
	IndependentRealtimeSession = modadminauth.RealtimeSession
	invitationPanel            = modadminauth.InvitationPanel
)

const (
	EmailVerificationOff      = adminauth.EmailOff
	EmailVerificationNew      = adminauth.EmailNew
	EmailVerificationRequired = adminauth.EmailRequired
	MFAOff                    = modadminauth.MFAOff
	MFAOptional               = modadminauth.MFAOptional
	MFARequired               = modadminauth.MFARequired
	AdminSSOCallback          = modadminauth.AdminSSOCallback
	// AdminInvitationsRecover permits recovering a missing native workflow for a persisted invitation.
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
		Providers: c.adminSSO, Locales: c.locales,
		Options: modadminauth.Options{
			Security: c.adminSecurity, FirstAdminSetupToken: c.firstAdminSetupToken,
			Profile: c.adminProfile, Invitations: c.adminInvitations,
		},
	}
}

const ownerSyncTimeout = 2 * time.Second

func (p *Panel) adminHooks() modadminauth.HostHooks {
	return modadminauth.HostHooks{
		UsesBuiltInAccess:  p.setupUsesBuiltInAccess,
		PublishOwnerChange: p.publishAdminOwnerChange,
		NotifyAccessChange: p.notifyInvitationAccessChange,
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
	hooks.SSOFailure = h.ssoFailure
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
		waitCtx, cancel := context.WithTimeout(ctx, ownerSyncTimeout)
		defer cancel()
		if err := runtime.WaitGeneration(waitCtx, generation); err != nil {
			slog.WarnContext(ctx, "Flint owner change committed. The local access snapshot will refresh on schedule.")
		}
		return
	}
	bus, err := p.accessBus(ctx, prefix)
	if err != nil || rbaccache.Publish(ctx, bus, generation) != nil {
		slog.WarnContext(ctx, "Flint owner change committed. The access catalog will refresh on schedule.")
	}
}

func (p *Panel) notifyInvitationAccessChange(ctx context.Context, generation uint64) error {
	err := p.Access().NotifyChange(ctx, generation)
	if runtime := p.accessRuntime(); runtime != nil && generation > 0 {
		waitCtx, cancel := context.WithTimeout(ctx, ownerSyncTimeout)
		defer cancel()
		_ = runtime.WaitGeneration(waitCtx, generation)
	}
	return err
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

// AuthService exposes independent authentication lifecycle, mail outbox, SSO and realtime session helpers.
type AuthService struct {
	panel *Panel
}

// Auth returns the independent authentication operations for this panel.
func (p *Panel) Auth() AuthService { return AuthService{panel: p} }

// RunMail runs the independent authentication outbox until ctx is canceled.
// The caller supplies the server's Laravel application context and joins on shutdown.
func (s AuthService) RunMail(ctx context.Context) error {
	return s.panel.adminService().RunAuthMail(ctx)
}

// RunMailCleanup clears expired outbox payloads without sending mail.
// Run it instead of RunMail when independent authentication has no transport.
// Supply the server's Laravel application context and join it on shutdown.
func (s AuthService) RunMailCleanup(ctx context.Context) error {
	return s.panel.adminService().RunAuthMailCleanup(ctx)
}

// MailReady reports the outbox database's last observed status.
func (s AuthService) MailReady() bool {
	return s.panel.adminService().AuthMailReady()
}

// ReportRecovery reports a spent recovery token in the server configuration.
func (s AuthService) ReportRecovery(ctx context.Context) error {
	return s.panel.adminService().ReportAdminRecovery(ctx)
}

// ReportSetup checks the startup status after migrations. A retained
// token is safe to ignore once the persistent setup fence has closed.
func (s AuthService) ReportSetup(ctx context.Context) error {
	return s.panel.adminService().ReportAdminSetup(ctx)
}

// SessionMiddleware loads the separate Flint cookie and checks its
// CSRF token on a bare HTTP route beneath BasePath, such as its broadcasting/auth route.
func (s AuthService) SessionMiddleware(r *web.Request, next web.Next) *web.Response {
	return s.panel.adminService().IndependentSessionMiddleware(r, next)
}

// RealtimeIdentity admits only durable sessions loaded by Flint's
// middleware. A pending MFA session and a Laravel host session both deny.
func (s AuthService) RealtimeIdentity(r *web.Request) (IndependentRealtimeSession, error) {
	return s.panel.adminService().IndependentRealtimeIdentity(r)
}

// ReadRealtimeSession checks a previous binding using the writer
// database and the caller's registered Laravel application context.
func (s AuthService) ReadRealtimeSession(
	ctx context.Context, reference string,
) (IndependentRealtimeSession, error) {
	return s.panel.adminService().ReadIndependentRealtimeSession(ctx, reference)
}

// SSOCallbackPath returns the browser callback route for this panel.
func (s AuthService) SSOCallbackPath() string {
	return s.panel.adminService().AdminSSOCallbackPath()
}

// ReadySSO retires removed SSO providers and checks configured provider readiness.
func (s AuthService) ReadySSO(ctx context.Context) error {
	return s.panel.adminService().ReadyAdminSSO(ctx)
}

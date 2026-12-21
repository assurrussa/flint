// Package adminauth integrates independent account flows with the panel shell.
package adminauth

import (
	"context"
	"sync/atomic"

	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/modules/profile"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/sociallogin"
)

// Options configures Flint's separate administrator accounts,
// browser sessions, MFA, optional SSO, invitations and default profile.
type Options struct {
	// Security configures independent login, MFA, recovery and optional mail.
	Security AdminSecurityConfig
	// SSO is an optional external browser identity provider for IndependentAuth.
	SSO SSOProvider
	// Providers registers multiple independent SSO methods in display order.
	// Use default for an existing SSO provider when switching to this list.
	Providers *ProviderList
	// SocialProviders explicitly enables Laravel Social drivers for the panel.
	SocialProviders []sociallogin.Provider
	// Invitations enables owner-issued invitations for independent accounts.
	Invitations bool
	// FirstAdminSetupToken enables one-time browser setup for an empty installation.
	FirstAdminSetupToken string
	// Profile adds host-owned fields to the built-in independent profile.
	// For a host-owned profile, install flint.Profile instead.
	Profile *profile.Editor
}

type Config struct {
	Enabled                         bool
	BasePath, LoginURL, TablePrefix string
	Options
	Providers Providers // Resolved once, including the single-provider shorthand.
}

type HostHooks struct {
	UsesBuiltInAccess  func() bool
	BindAdmission      func(*web.Request, int64) (*web.Request, error)
	RenderPanel        func(*web.Request, web.Next, bool) *web.Response
	SSOFailure         func(*web.Request) *web.Response
	PublishOwnerChange func(context.Context, string, uint64)
	NotifyAccessChange func(context.Context, uint64) error
	RealtimeContext    func(context.Context) (context.Context, error)
	Registration       func() (prefix string, registered bool)
	MailReady          *atomic.Bool
}

type Service struct {
	config Config
	host   HostHooks
}

func New(cfg Config, host HostHooks) *Service { return &Service{config: cfg, host: host} }

// ReturnRoute describes the registered path without exposing its handler or policy.
type ReturnRoute struct {
	Method, Path, Page string
}

type ReturnValidator struct {
	basePath string
	routes   []ReturnRoute
	pages    map[string]string
}

func (h *ReturnValidator) url(path string) string { return panelweb.URL(h.basePath, path) }

type Handler struct {
	*Service
	ReturnValidator
	invitation    *InvitationPanel
	hasAppearance bool
}

// Handler always supplies return validation, including panels with host-owned login.
func (p *Service) Handler(
	invitation *InvitationPanel, routes []ReturnRoute, pages map[string]string, hasAppearance bool,
) *Handler {
	return &Handler{
		Service: p, invitation: invitation, hasAppearance: hasAppearance,
		ReturnValidator: ReturnValidator{basePath: p.config.BasePath, routes: routes, pages: pages},
	}
}

func (h *Handler) RegisterRoutes(group *routing.Router, initialize, sessionsForPanel web.MiddlewareFunc) *routing.Router {
	group = group.Middleware(web.MiddlewareFunc(privateAdminResponse), web.MiddlewareFunc(h.PresentAdminAuth))
	sessions := web.MiddlewareFunc(adminauth.Sessions)
	csrf := web.MiddlewareFunc(adminauth.CSRF)
	guestCSRF := web.MiddlewareFunc(h.guestAuthCSRF)
	authGroup := group.Middleware(sessions, guestCSRF)
	h.registerAdminSignIn(group.Middleware(initialize, sessions, guestCSRF))
	h.registerAdminSecurity(authGroup)
	h.registerAdminSSO(authGroup)
	h.registerAdminSetup(authGroup)
	if h.invitation != nil {
		h.invitation.registerGuest(authGroup)
	}
	panel := group.Middleware(initialize, sessionsForPanel, web.MiddlewareFunc(PanelFormCSRF))
	group.Middleware(sessions, csrf).Post(panelweb.AdminLogoutPath, h.signOutAdmin).Name("flint.admin.logout")
	return panel
}

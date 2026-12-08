package flint

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/schedule"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/appearance"
	"github.com/assurrussa/flint/internal/invitations"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/workflows/admininvite"
)

const (
	adminInvitationSettings = "/settings/admin-invitations"
	adminInvitationRecovery = adminInvitationSettings + "/recovery"
	adminInvitationResend   = adminInvitationSettings + "/resend"
	// AdminInvitationsRecover permits recovering a missing native workflow for a persisted invitation.
	AdminInvitationsRecover = "admin-invitations:recover"
	adminInvitationAccept   = "/auth/invitation"
	invitationAcceptRoute   = adminInvitationAccept + "/{invitation}"
	invitationsRecovery     = "flint:invitations:recover"
	invitationActionKey     = "action"
	invitationBackKey       = "back"
	invitationFeedbackKey   = "feedback"
)

type invitationPanel struct {
	panel   *Panel
	service *invitations.Service
	shell   bool
}

func (p *Panel) newInvitationPanel(cfg *config.Config, prefix string) (*invitationPanel, error) {
	if !p.config.IndependentAuth || p.config.Access == nil || p.config.Access.Source != nil ||
		p.config.AdminSecurity.Mail == nil {
		return nil, errors.New("flint: administrator invitations require independent auth, built-in access and an auth mail sender")
	}
	if cfg.Workflow.Store != "database" {
		return nil, errors.New("flint: administrator invitations require WORKFLOW_STORE=database")
	}
	origin, err := url.Parse(cfg.App.URL)
	if err != nil || origin.Host == "" || origin.User != nil || origin.RawQuery != "" ||
		origin.Fragment != "" || origin.Path != "" && origin.Path != "/" {
		return nil, errors.New("flint: administrator invitations require an absolute APP_URL origin")
	}
	origin.Path = panelweb.URL(p.config.BasePath, adminInvitationAccept)
	return &invitationPanel{panel: p, service: &invitations.Service{
		Prefix: prefix, AcceptURL: *origin,
	}}, nil
}

func (i *invitationPanel) register(app *laravel.Registrar) error {
	if err := admininvite.New(i.service).Register(app); err != nil {
		return err
	}
	app.Schedule(func(_ context.Context, s *schedule.Schedule) {
		s.Command(invitationsRecovery).EveryMinute().WithoutOverlapping()
		s.Command("workflow:recover").EveryMinute().WithoutOverlapping()
	})
	return nil
}

func (i *invitationPanel) module() Module {
	base := i.panel.config.BasePath
	module := Module{
		ID: "flint.admin-invitations", Requires: []string{panelweb.SettingsID},
		Migrations: []db.Migration{invitations.Migration()},
		Routes: []Route{
			{Method: http.MethodGet, Path: adminInvitationSettings, Authorize: invitationOwner, Handler: i.showIssue},
			{Method: http.MethodPost, Path: adminInvitationSettings, Authorize: invitationOwner, Handler: i.issue},
			// Native history restores a POST document with a safe GET.
			{Method: http.MethodGet, Path: adminInvitationResend, Authorize: invitationOwner, Handler: i.redirectResend},
			{Method: http.MethodPost, Path: adminInvitationResend, Authorize: invitationOwner, Handler: i.resend},
			{
				Method: http.MethodGet, Path: adminInvitationRecovery, Permission: AdminInvitationsRecover,
				Authorize: invitationAdmin, Handler: i.showRecovery,
			},
			{
				Method: http.MethodPost, Path: adminInvitationRecovery, Permission: AdminInvitationsRecover,
				Authorize: invitationAdmin, Handler: i.recoverOne,
			},
		},
		Settings: []Setting{{
			ID: "flint.settings.admin-invitations", Group: SettingSecurity, Title: "Administrator invitations",
			Titles: map[string]string{"ru": "Приглашения администраторов"}, Order: 80,
			URL: panelweb.URL(base, adminInvitationSettings), Authorize: invitationOwner,
		}, {
			ID: "flint.settings.admin-invitations-recovery", Group: SettingSecurity, Title: "Recover invitation workflows",
			Titles: map[string]string{"ru": "Восстановление запусков приглашений"}, Order: 81,
			URL: panelweb.URL(base, adminInvitationRecovery), Authorize: canRecoverInvitations,
		}},
	}
	panelweb.DeclareNativePage(&module, adminInvitationSettings)
	panelweb.DeclareNativePage(&module, adminInvitationRecovery)
	panelweb.DeclareNativePage(&module, adminInvitationResend)
	if i.shell {
		module.Pages = []string{invitationSettingsPage}
		for n := range module.Routes {
			route := &module.Routes[n]
			if route.Method == http.MethodGet && route.Path != adminInvitationResend {
				route.Page = invitationSettingsPage
			}
		}
	}
	return module
}

func invitationAdmin(r *web.Request) error {
	ctx := r.Context()
	decision, ok := accesscheck.From(ctx).(accessDecision)
	if !ok || !accesscheck.AllowsMutation(ctx) || decision.principal.Namespace != panel.AdminNamespace {
		return resource.ErrForbidden
	}
	return nil
}

func canRecoverInvitations(r *web.Request) error {
	if err := invitationAdmin(r); err != nil {
		return err
	}
	return accesscheck.From(r.Context()).Check(r.Context(), AdminInvitationsRecover)
}

func (i *invitationPanel) showRecovery(r *web.Request) *web.Response {
	rows, err := i.service.RecoveryCandidates(r.Context())
	if err != nil {
		slog.WarnContext(r.Context(), "Flint invitation workflow recovery lookup failed")
		return web.Abort(http.StatusServiceUnavailable)
	}
	notice, _ := r.Session().Pull[string]("flint.invitation.recovery.notice")
	if i.shell {
		return i.settingsPage(r, adminInvitationRecovery, notice, rows, false)
	}
	return web.View("flint::admin_invitation", map[string]any{
		"recovery": true, "candidates": rows, invitationFeedbackKey: notice,
		invitationActionKey: panelweb.URL(i.panel.config.BasePath, adminInvitationRecovery),
		invitationBackKey:   panelweb.URL(i.panel.config.BasePath, panelweb.SettingsPath),
	}).WithHeader("Cache-Control", "private, no-store").WithHeader("Referrer-Policy", "no-referrer")
}

func (i *invitationPanel) recoverOne(r *web.Request) *web.Response {
	p, _ := PrincipalFrom(r)
	actor, _ := strconv.ParseInt(p.Subject, 10, 64)
	var form struct {
		ID string `json:"id"`
	}
	if err := r.BindInto(&form); err != nil {
		return i.recoveryRejection(r, http.StatusUnprocessableEntity)
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
	defer cancel()
	err := i.service.RecoverOne(ctx, actor, form.ID)
	switch {
	case errors.Is(err, invitations.ErrUnavailable):
		return i.recoveryRejection(r, http.StatusConflict)
	case err != nil:
		slog.WarnContext(ctx, "Flint invitation workflow recovery failed")
		return web.Abort(http.StatusServiceUnavailable)
	}
	r.Session().Flash("flint.invitation.recovery.notice", "Invitation workflow recovery requested.")
	return web.Redirect(panelweb.URL(i.panel.config.BasePath, adminInvitationRecovery)).WithStatus(http.StatusSeeOther)
}

func invitationOwner(r *web.Request) error {
	ctx := r.Context()
	decision, ok := accesscheck.From(ctx).(accessDecision)
	if !ok || !accesscheck.AllowsMutation(ctx) || decision.principal.Namespace != panel.AdminNamespace {
		return resource.ErrForbidden
	}
	owner, err := decision.view.Superuser()
	if err != nil {
		return err
	}
	if !owner {
		return resource.ErrForbidden
	}
	return nil
}

func (i *invitationPanel) issuePage(r *web.Request, message string, status int) *web.Response {
	// This native page is available only to a verified installation owner.
	candidates, err := i.resendCandidates(r)
	return web.View("flint::admin_invitation", map[string]any{
		invitationActionKey: panelweb.URL(i.panel.config.BasePath, adminInvitationSettings), "issue": true,
		invitationBackKey: panelweb.URL(i.panel.config.BasePath, panelweb.SettingsPath), invitationFeedbackKey: message,
		"resendAction":     panelweb.URL(i.panel.config.BasePath, adminInvitationResend),
		"resendCandidates": candidates, "resendUnavailable": err != nil,
	}).WithStatus(status).WithHeader("Cache-Control", "private, no-store").WithHeader("Referrer-Policy", "no-referrer")
}

func (i *invitationPanel) redirectResend(_ *web.Request) *web.Response {
	return web.Redirect(panelweb.URL(i.panel.config.BasePath, adminInvitationSettings)).WithStatus(http.StatusSeeOther).
		WithHeader("Cache-Control", "private, no-store")
}

func (i *invitationPanel) resend(r *web.Request) *web.Response {
	p, _ := PrincipalFrom(r)
	actor, _ := strconv.ParseInt(p.Subject, 10, 64)
	var form struct {
		ID string `json:"id"`
	}
	if err := r.BindInto(&form); err != nil {
		if i.shellForm(r) {
			return i.settingsFeedback(r, adminInvitationSettings, "This invitation can no longer be resent.")
		}
		return web.Abort(http.StatusUnprocessableEntity)
	}
	err := i.service.Resend(r.Context(), actor, form.ID)
	switch {
	case errors.Is(err, invitations.ErrResendPending):
		return i.issueRejection(r, "The previous invitation email is still in progress or was sent recently.", http.StatusConflict)
	case errors.Is(err, invitations.ErrUnavailable):
		return i.issueRejection(r, "This invitation can no longer be resent.", http.StatusConflict)
	case errors.Is(err, rbac.ErrDenied):
		return web.Abort(http.StatusForbidden)
	case err != nil:
		slog.WarnContext(r.Context(), "Flint invitation resend could not be queued")
		return web.Abort(http.StatusServiceUnavailable)
	}
	r.Session().Flash("flint.invitation.notice", "Invitation email queued again without changing its expiry.")
	return web.Redirect(panelweb.URL(i.panel.config.BasePath, adminInvitationSettings)).WithStatus(http.StatusSeeOther)
}

func (i *invitationPanel) showIssue(r *web.Request) *web.Response {
	message, _ := r.Session().Pull[string]("flint.invitation.notice")
	if i.shell {
		candidates, err := i.resendCandidates(r)
		return i.settingsPage(r, adminInvitationSettings, message, candidates, err != nil)
	}
	return i.issuePage(r, message, http.StatusOK)
}

func (i *invitationPanel) issue(r *web.Request) *web.Response {
	p, _ := PrincipalFrom(r)
	ownerID, _ := strconv.ParseInt(p.Subject, 10, 64)
	var form struct {
		Email string `json:"email"`
	}
	if err := r.BindInto(&form); err != nil {
		return i.issueRejection(r, "Enter a valid email address.", http.StatusUnprocessableEntity)
	}
	brand := "Flint"
	if saved, err := appearance.ReadBrand(r.Context()); err == nil {
		brand = saved.Name
	}
	invite, err := i.service.Issue(r.Context(), ownerID, form.Email, guestLanguage(r), brand)
	switch {
	case errors.Is(err, invitations.ErrEmail):
		return i.issueRejection(r, "Enter a valid email address.", http.StatusUnprocessableEntity)
	case errors.Is(err, invitations.ErrDuplicate):
		return i.issueRejection(r, "This address already has an account or pending invitation.", http.StatusConflict)
	case errors.Is(err, rbac.ErrDenied):
		return web.Abort(http.StatusForbidden)
	case err != nil:
		return web.Fail(err)
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
	defer cancel()
	if err := i.service.Start(ctx, invite); err != nil {
		slog.WarnContext(ctx, "Flint invitation saved; workflow dispatch needs recovery")
	}
	r.Session().Flash("flint.invitation.notice", "Invitation saved for email delivery.")
	return web.Redirect(panelweb.URL(i.panel.config.BasePath, adminInvitationSettings)).WithStatus(http.StatusSeeOther)
}

func (i *invitationPanel) registerGuest(routes *routing.Router) {
	routes.Get(invitationAcceptRoute, i.showAccept).Name("flint.admin.invitation")
	routes.Post(invitationAcceptRoute, i.accept).
		Middleware(middleware.ThrottlePerMinute(8).WithBucket("flint.admin.invitation")).Name("flint.admin.invitation.accept")
}

func (i *invitationPanel) acceptPage(r *web.Request, proof, message string, status int) *web.Response {
	return web.View("flint::admin_invitation", map[string]any{
		invitationActionKey: r.URL.Path, "proof": proof, invitationBackKey: i.panel.config.LoginURL, invitationFeedbackKey: message,
	}).WithStatus(status)
}

func (i *invitationPanel) showAccept(r *web.Request) *web.Response {
	return i.acceptPage(r, "", "", http.StatusOK)
}

func (i *invitationPanel) accept(r *web.Request) *web.Response {
	var form struct {
		Proof        string `json:"proof"`
		Password     string `json:"password"`
		Confirmation string `json:"confirmation"`
	}
	if err := r.BindInto(&form); err != nil {
		return i.acceptPage(r, "", "This invitation is invalid or no longer available.", http.StatusUnprocessableEntity)
	}
	if len(form.Proof) != 64 {
		return i.acceptPage(r, "", "This invitation is invalid or no longer available.", http.StatusUnprocessableEntity)
	}
	if form.Password != form.Confirmation {
		return i.acceptPage(r, form.Proof, "The passwords do not match.", http.StatusUnprocessableEntity)
	}
	id := r.PathValue("invitation")
	generation, err := i.service.Accept(r.Context(), id, form.Proof, form.Password)
	switch {
	case errors.Is(err, invitations.ErrUnavailable), errors.Is(err, rbac.ErrDenied):
		return i.acceptPage(r, "", "This invitation is invalid or no longer available.", http.StatusUnprocessableEntity)
	case errors.Is(err, invitations.ErrPassword):
		return i.acceptPage(r, form.Proof, "Enter a password of at least 12 characters.", http.StatusUnprocessableEntity)
	case err != nil:
		return web.Fail(err)
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
	defer cancel()
	if err := i.panel.NotifyAccessChange(ctx, generation); err != nil {
		slog.WarnContext(ctx, "Flint invitation accepted; access catalog will refresh on schedule")
	}
	if _, err := admininvite.NotifyDecided(ctx, id); err != nil {
		slog.WarnContext(ctx, "Flint invitation accepted; workflow will reconcile at its next wake")
	}
	r.Session().Invalidate()
	return web.Redirect(i.panel.config.LoginURL).WithStatus(http.StatusSeeOther)
}

type invitationRecoveryCommand struct{ service *invitations.Service }

func (invitationRecoveryCommand) Name() string { return invitationsRecovery }
func (invitationRecoveryCommand) Description() string {
	return "Dispatch saved Flint administrator invitations missing a workflow"
}

func (c invitationRecoveryCommand) Run(ctx context.Context, _ *console.Console) error {
	return c.service.Recover(ctx)
}

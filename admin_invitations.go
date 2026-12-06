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
	adminInvitationAccept   = "/auth/invitation"
	invitationAcceptRoute   = adminInvitationAccept + "/{invitation}"
	invitationsRecovery     = "flint:invitations:recover"
)

type invitationPanel struct {
	panel   *Panel
	service *invitations.Service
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
	return &invitationPanel{p, &invitations.Service{
		Prefix: prefix, AcceptURL: *origin,
	}}, nil
}

func (i *invitationPanel) register(app *laravel.Registrar) error {
	if err := admininvite.New(i.service).Register(app); err != nil {
		return err
	}
	app.Commands(invitationRecoveryCommand{i.service})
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
		},
		Settings: []Setting{{
			ID: "flint.settings.admin-invitations", Group: SettingSecurity, Title: "Administrator invitations",
			Titles: map[string]string{"ru": "Приглашения администраторов"}, Order: 80,
			URL: panelweb.URL(base, adminInvitationSettings), Authorize: invitationOwner,
		}},
	}
	panelweb.DeclareNativePage(&module, adminInvitationSettings)
	return module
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

func (i *invitationPanel) issuePage(message string, status int) *web.Response {
	// This is a native document; the panel already checked admission and access.
	return web.View("flint::admin_invitation", map[string]any{
		"action": panelweb.URL(i.panel.config.BasePath, adminInvitationSettings), "issue": true,
		"back": panelweb.URL(i.panel.config.BasePath, panelweb.SettingsPath), "feedback": message,
	}).WithStatus(status).WithHeader("Referrer-Policy", "no-referrer")
}

func (i *invitationPanel) showIssue(r *web.Request) *web.Response {
	message, _ := r.Session().Pull[string]("flint.invitation.notice")
	return i.issuePage(message, http.StatusOK)
}

func (i *invitationPanel) issue(r *web.Request) *web.Response {
	p, _ := PrincipalFrom(r)
	ownerID, _ := strconv.ParseInt(p.Subject, 10, 64)
	var form struct {
		Email string `json:"email"`
	}
	if err := r.BindInto(&form); err != nil {
		return i.issuePage("Enter a valid email address.", http.StatusUnprocessableEntity)
	}
	brand := "Flint"
	if saved, err := appearance.ReadBrand(r.Context()); err == nil {
		brand = saved.Name
	}
	invite, err := i.service.Issue(r.Context(), ownerID, form.Email, guestLanguage(r), brand)
	switch {
	case errors.Is(err, invitations.ErrEmail):
		return i.issuePage("Enter a valid email address.", http.StatusUnprocessableEntity)
	case errors.Is(err, invitations.ErrDuplicate):
		return i.issuePage("This address already has an account or pending invitation.", http.StatusConflict)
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
		"action": r.URL.Path, "proof": proof, "back": i.panel.config.LoginURL, "feedback": message,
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

package flint

import (
	"context"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/rate"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	mcpSettings    = "/settings/mcp-keys"
	mcpCode        = mcpSettings + "/code"
	mcpDestination = "flint.settings.mcp-keys"
	mcpActive      = "active"
	mcpPage        = "Flint/Settings/MCPKeys"
)

func (s *mcpService) settings(mod Module) Module {
	identity := func(r *web.Request) error {
		if !accesscheck.AllowsMutation(r.Context()) {
			return resource.ErrForbidden
		}
		return nil
	}
	const title = "MCP keys"
	titles := map[string]string{"ru": "Ключи MCP"}
	mod.Settings = []Setting{{
		ID: mcpDestination, Group: SettingSecurity, Title: title, Titles: titles, Order: 65,
		URL: s.panel.URL(mcpSettings), Authorize: identity, SettingsPage: true,
	}}
	mod.Routes = []Route{
		(Route{Method: http.MethodGet, Path: mcpSettings, Page: mcpPage, Authorize: identity, Handler: s.show}).
			WithNavigation(Navigation{ID: mcpDestination, Parent: panelweb.SettingsID, Hidden: true, Title: title, Titles: titles}),
		{
			Method: http.MethodPost, Path: mcpCode,
			Destination: mcpDestination, Permission: MCPUse, Authorize: identity, Handler: s.sendCode,
		},
		{
			Method: http.MethodPost, Path: mcpSettings,
			Destination: mcpDestination, Permission: MCPUse, Authorize: identity, Handler: s.create,
		},
		{
			Method: http.MethodPost, Path: mcpSettings + "/{id}/revoke",
			Destination: mcpDestination, Authorize: identity, Handler: s.revoke,
		},
	}
	return mod
}

type mcpKeyView struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Resources []string  `json:"resources"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
	Status    string    `json:"status"`
	RevokeURL string    `json:"revokeUrl,omitempty"`
}

type mcpScreen struct {
	Keys        []mcpKeyView  `json:"keys"`
	Resources   []MCPResource `json:"resources"`
	CanIssue    bool          `json:"canIssue"`
	IssueURL    string        `json:"issueUrl"`
	CodeLabel   string        `json:"codeLabel,omitempty"`
	SendCodeURL string        `json:"sendCodeUrl,omitempty"`
	Back        string        `json:"back"`
	BackLabel   string        `json:"backLabel"`
}

func (key mcpKey) view(r *web.Request, account adminauth.Account) mcpKeyView {
	out := mcpKeyView{
		ID: key.ID, Name: key.Name, Resources: []string{},
		CreatedAt: time.Unix(key.CreatedAt, 0).UTC(), ExpiresAt: time.Unix(key.ExpiresAt, 0).UTC(),
	}
	var grant mcpGrant
	invalid := json.Unmarshal([]byte(key.GrantJSON), &grant) != nil
	for _, spec := range grant.Resources {
		out.Resources = append(out.Resources, spec.Key)
	}
	switch {
	case key.RevokedAt != 0:
		out.Status = "revoked"
	case key.ExpiresAt <= date.Now(r).Unix():
		out.Status = "expired"
	case invalid || key.SecurityVersion != account.SecurityVersion:
		out.Status = "invalid"
	default:
		out.Status = mcpActive
		out.RevokeURL = PanelURL(r, mcpSettings+"/"+key.ID+"/revoke")
	}
	return out
}

// Routes have already authenticated the independent session, including SSO.
// Keep the session's exact security version when taking a fresh writer read.
func mcpAccountFor(r *web.Request) (adminauth.Account, error) {
	actor, err := verifiedPrincipal(r.Context())
	if err != nil || !accesscheck.AllowsMutation(r.Context()) {
		return adminauth.Account{}, resource.ErrForbidden
	}
	id, err := strconv.ParseInt(actor.Subject, 10, 64)
	if err != nil || id <= 0 || actor != (mcpKey{AccountID: id}).actor() {
		return adminauth.Account{}, resource.ErrForbidden
	}
	account, err := adminauth.Find(r.Context(), id)
	if err != nil {
		return adminauth.Account{}, err
	}
	version, ok := r.Session().Value[int64](adminVersionKey)
	if !ok || version != account.SecurityVersion {
		return adminauth.Account{}, resource.ErrForbidden
	}
	return account, nil
}

func (s *mcpService) show(r *web.Request) *web.Response {
	account, err := mcpAccountFor(r)
	if err != nil {
		return web.Abort(adminAdmissionStatus(err))
	}
	rows, err := mcpKeys(r).WhereEq(mcpAccount, account.ID).OrderByDesc("created_at").OrderByDesc("id").Get[mcpKey](r)
	if err != nil {
		return web.Fail(err)
	}
	screen := mcpScreen{Keys: make([]mcpKeyView, 0, len(rows)), Resources: []MCPResource{}, IssueURL: PanelURL(r, mcpSettings)}
	for _, key := range rows {
		screen.Keys = append(screen.Keys, key.view(r, account))
	}
	if err = s.issuanceOptions(r, account, &screen); err != nil {
		return web.Abort(adminAdmissionStatus(err))
	}
	screen.Back, screen.BackLabel = settingsReturn(r)
	items, _ := panelweb.RequestSettings(r)
	return inertia.Render(mcpPage, inertia.Props{settingsItemsProp: items, "mcpKeys": screen})
}

func (s *mcpService) issuanceOptions(r *web.Request, account adminauth.Account, screen *mcpScreen) error {
	ctx, _, err := s.authorize(operationWriter(r.Context()), (mcpKey{AccountID: account.ID}).actor())
	if errors.Is(err, resource.ErrForbidden) || errors.Is(err, ErrAccessDenied) {
		return nil
	}
	if err != nil {
		return err
	}
	factor, err := accountFactorControls(r, s.security, account.ID)
	if err != nil || factor.Locked {
		return err
	}
	for _, spec := range s.specs {
		err = s.plans[spec.Key].Authorize(ctx)
		if errors.Is(err, resource.ErrForbidden) || errors.Is(err, resource.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		screen.Resources = append(screen.Resources, spec)
	}
	screen.CanIssue = len(screen.Resources) > 0
	if factor.CodeLabel != "" {
		screen.CodeLabel = authText(panelweb.NoticeLocale(r), factor.CodeLabel)
	}
	if factor.SendCode {
		screen.SendCodeURL = PanelURL(r, mcpCode)
	}
	return nil
}

func mcpRequest(r *web.Request) (adminauth.Account, *web.Response) {
	ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if ct != "application/json" || r.Header.Get("X-Inertia") != "" || !r.ExpectsJSON() {
		return adminauth.Account{}, web.Abort(http.StatusBadRequest)
	}
	account, err := mcpAccountFor(r)
	if err != nil {
		return account, mcpError(r, err)
	}
	return account, nil
}

func (s *mcpService) issuanceContext(r *web.Request, a adminauth.Account) (context.Context, uint64, error) {
	actor := (mcpKey{AccountID: a.ID}).actor()
	key := "flint:mcp:issue:" + panelstore.Table(r, mcpTable) + ":" + actor.Subject
	if _, err := rate.Attempt(r, key, rate.PerMinute(8)); err != nil {
		return nil, 0, err
	}
	return s.authorize(operationWriter(r.Context()), actor)
}

func (s *mcpService) create(r *web.Request) *web.Response {
	a, failure := mcpRequest(r)
	if failure != nil {
		return failure
	}
	form, failure := panelweb.ReadJSON[mcpIssueForm](r)
	if failure != nil {
		return failure
	}
	ctx, generation, err := s.issuanceContext(r, a)
	if err != nil {
		return mcpError(r, err)
	}
	key, token, err := s.issue(ctx, a, generation, form)
	if err != nil {
		return mcpError(r, err)
	}
	return web.JSON(map[string]any{"token": token, "key": key.view(r, a)}).WithHeader("Cache-Control", "private, no-store")
}

func (s *mcpService) sendCode(r *web.Request) *web.Response {
	a, failure := mcpRequest(r)
	if failure != nil {
		return failure
	}
	form, failure := panelweb.ReadJSON[struct {
		Current string `json:"current"`
	}](r)
	if failure != nil {
		return failure
	}
	ctx, _, err := s.issuanceContext(r, a)
	if err == nil {
		err = adminauth.BeginReauth(ctx, s.security, a, form.Current)
	}
	if err != nil {
		return mcpError(r, err)
	}
	return web.JSON(map[string]bool{"ok": true})
}

func (s *mcpService) revoke(r *web.Request) *web.Response {
	a, failure := mcpRequest(r)
	if failure != nil {
		return failure
	}
	if _, failure = panelweb.ReadJSON[struct{}](r); failure != nil {
		return failure
	}
	if err := revokeMCPKey(r.Context(), a.ID, r.PathValue("id")); err != nil {
		return mcpError(r, err)
	}
	return web.JSON(map[string]bool{"ok": true})
}

func mcpError(r *web.Request, err error) *web.Response {
	_, limited := errors.AsType[*rate.TooManyAttemptsError](err)
	switch {
	case limited || errors.Is(err, adminauth.ErrSendLimited):
		return panelweb.ResponseError(r, http.StatusTooManyRequests, "Too many attempts. Try again later.")
	case errors.Is(err, resource.ErrNotFound):
		return web.Abort(http.StatusNotFound)
	case errors.Is(err, resource.ErrForbidden), errors.Is(err, ErrAccessDenied):
		return web.Abort(http.StatusForbidden)
	case errors.Is(err, ErrAccessConflict):
		return panelweb.ResponseError(r, http.StatusConflict, "Access has changed. Reload the page.")
	case adminauth.IsDenied(err), errors.Is(err, resource.ErrInvalidQuery):
		return panelweb.ResponseError(r, http.StatusUnprocessableEntity, "Check your details and try again.")
	default:
		return web.Abort(http.StatusServiceUnavailable)
	}
}

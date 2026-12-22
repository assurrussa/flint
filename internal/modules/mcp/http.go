package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"net/url"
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
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

const (
	mcpSuspended   = "suspended"
	mcpUnavailable = "unavailable"
	mcpSettings    = "/settings/mcp-keys"
	mcpCode        = mcpSettings + "/code"
	mcpDestination = "flint.settings.mcp-keys"
	mcpActive      = "active"
	mcpPage        = "Flint/Settings/MCPKeys"
)

func requestURL(r *web.Request, path string) string {
	return panelweb.URL(panelweb.BasePath(r.Context()), path)
}

func mcpSettingsIdentity(r *web.Request) error {
	if !accesscheck.AllowsMutation(r.Context()) {
		return resource.ErrForbidden
	}
	return nil
}

func (s *Service) settings(mod panelweb.Module) panelweb.Module {
	identity := mcpSettingsIdentity
	const title = "MCP keys"
	titles := map[string]string{"ru": "Ключи MCP"}
	mod.Settings = append(mod.Settings, panelweb.Setting{
		ID: mcpDestination, Group: panelweb.SettingSecurity, Title: title, Titles: titles, Order: 65,
		URL: s.host.URL(mcpSettings), Authorize: identity, SettingsPage: true,
	})
	mod.Routes = append(mod.Routes,
		(panelweb.Route{Method: http.MethodGet, Path: mcpSettings, Page: mcpPage, Authorize: identity, Handler: s.show}).
			WithNavigation(panelweb.Navigation{
				ID: mcpDestination, Parent: panelweb.SettingsID, Hidden: true, Title: title, Titles: titles,
			}),
		panelweb.Route{
			Method: http.MethodPost, Path: mcpCode,
			Destination: mcpDestination, Permission: MCPUse, Authorize: identity, Handler: s.sendCode,
		},
		panelweb.Route{
			Method: http.MethodPost, Path: mcpSettings,
			Destination: mcpDestination, Permission: MCPUse, Authorize: identity, Handler: s.create,
		},
		panelweb.Route{
			Method: http.MethodPost, Path: mcpSettings + "/{id}/revoke",
			Destination: mcpDestination, Authorize: identity, Handler: s.revoke,
		},
	)
	return mod
}

type mcpKeyView struct {
	operationView
	ProposeCreate map[string][]string `json:"proposeCreate,omitempty"`
	ProposeUpdate map[string][]string `json:"proposeUpdate,omitempty"`
	ID            string              `json:"id"`
	Name          string              `json:"name"`
	Resources     []string            `json:"resources"`
	CreatedAt     time.Time           `json:"createdAt"`
	ExpiresAt     time.Time           `json:"expiresAt"`
	Status        string              `json:"status"`
	RevokeURL     string              `json:"revokeUrl,omitempty"`
}

type mcpOption struct {
	Resource
	RequiredCreate []string `json:"requiredCreate,omitempty"`
	CreateRequires []string `json:"createRequires,omitempty"`
}

type mcpScreen struct {
	Lifetime     grantPolicy       `json:"lifetime"`
	ProposalsURL string            `json:"proposalsUrl,omitempty"`
	Keys         []mcpKeyView      `json:"keys"`
	Resources    []mcpOption       `json:"resources"`
	CanIssue     bool              `json:"canIssue"`
	IssueURL     string            `json:"issueUrl"`
	CodeLabel    string            `json:"codeLabel,omitempty"`
	CodeLabels   map[string]string `json:"codeLabels,omitempty"`
	SendCodeURL  string            `json:"sendCodeUrl,omitempty"`
	Back         string            `json:"back"`
	BackLabel    string            `json:"backLabel"`
	PreviousURL  string            `json:"previousUrl,omitempty"`
	NextURL      string            `json:"nextUrl,omitempty"`
	PageSize     int               `json:"pageSize"`
	readOnly     []string
	partition    string
	needsMFA     bool
	unavailable  bool
}

// Evaluate every key against the same access view. A key for a different
// partition cannot be evaluated from the current browser session.
func (screen *mcpScreen) keyStatus(grant mcpGrant, verifiedMFA bool) string {
	if screen == nil { // The issuance transaction has just checked the grant.
		return mcpActive
	}
	if screen.unavailable {
		return mcpUnavailable
	}
	if !screen.CanIssue || !verifiedMFA && screen.needsMFA {
		return mcpSuspended
	}
	if screen.partition != grant.Partition {
		return mcpUnavailable
	}
	for _, current := range screen.Resources {
		if _, ok := grant.effective(current.Resource); ok {
			return mcpActive
		}
	}
	return mcpSuspended
}

func (key mcpKey) view(r *web.Request, account adminauth.Account, screen *mcpScreen) mcpKeyView {
	out := mcpKeyView{
		ID: key.ID, Name: key.Name, Resources: []string{},
		CreatedAt: time.Unix(key.CreatedAt, 0).UTC(), ExpiresAt: time.Unix(key.ExpiresAt, 0).UTC(),
	}
	var grant mcpGrant
	invalid := json.Unmarshal([]byte(key.GrantJSON), &grant) != nil
	if screen != nil {
		grant.limitLocal(screen.readOnly)
	}
	for _, spec := range grant.Resources {
		out.Resources = append(out.Resources, spec.Key)
		out.add(spec)
		if len(spec.ProposeCreate) > 0 {
			if out.ProposeCreate == nil {
				out.ProposeCreate = make(map[string][]string)
			}
			out.ProposeCreate[spec.Key] = spec.ProposeCreate
		}
		if len(spec.ProposeUpdate) > 0 {
			if out.ProposeUpdate == nil {
				out.ProposeUpdate = make(map[string][]string)
			}
			out.ProposeUpdate[spec.Key] = spec.ProposeUpdate
		}
	}
	switch {
	case key.RevokedAt != 0:
		out.Status = "revoked"
	case key.ExpiresAt <= date.Now(r).Unix():
		out.Status = "expired"
	case invalid || key.SecurityVersion != account.SecurityVersion:
		out.Status = "invalid"
	default:
		out.Status = screen.keyStatus(grant, key.VerifiedMFA)
		out.RevokeURL = requestURL(r, mcpSettings+"/"+key.ID+"/revoke")
	}
	return out
}

// Routes have already authenticated the independent session, including SSO.
// Keep the session's exact security version when taking a fresh writer read.
func mcpAccountFor(r *web.Request) (adminauth.Account, error) {
	actor, err := panelweb.VerifiedPrincipal(r.Context())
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
	version, ok := r.Session().Value[int64](adminauth.SessionVersionKey)
	if !ok || version != account.SecurityVersion {
		return adminauth.Account{}, resource.ErrForbidden
	}
	return account, nil
}

func (s *Service) show(r *web.Request) *web.Response {
	account, err := mcpAccountFor(r)
	if err != nil {
		return web.Abort(panelweb.AdmissionStatus(err))
	}
	page := r.Page(25)
	page.URL = &url.URL{Path: requestURL(r, mcpSettings)}
	rows, err := mcpKeys(r).WhereEq(mcpAccount, account.ID).
		Select("id", mcpNameColumn, "security_version", "verified_mfa", "grant_json", "created_at", "expires_at", mcpRevoked).
		OrderByDesc("created_at").OrderByDesc("id").SimplePaginate[mcpKey](r, page)
	if err != nil {
		return web.Fail(err)
	}
	screen := mcpScreen{
		Lifetime: s.lifetimePolicy,
		Keys:     make([]mcpKeyView, 0, len(rows.Items())), Resources: []mcpOption{}, IssueURL: requestURL(r, mcpSettings),
		PreviousURL: rows.PreviousPageURL(), NextURL: rows.NextPageURL(), PageSize: page.Size,
	}
	// A failing resource policy must never block access to personal revocation.
	if s.remote != nil {
		screen.readOnly = s.remote.StdioReadOnly
	}
	if err = s.issuanceOptions(r, account, &screen); err != nil {
		screen.Resources, screen.unavailable = []mcpOption{}, true
	}
	for _, key := range rows.Items() {
		screen.Keys = append(screen.Keys, key.view(r, account, &screen))
	}
	screen.Back, screen.BackLabel = panelweb.SettingsReturn(r)
	items, _ := panelweb.RequestSettings(r)
	return inertia.Render(mcpPage, inertia.Props{panelweb.SettingsItemsProp: items, "mcpKeys": screen})
}

func (s *Service) issuanceOptions(r *web.Request, account adminauth.Account, screen *mcpScreen) error {
	actor := (mcpKey{AccountID: account.ID}).actor()
	ctx, _, err := s.host.Authorize(panelstore.OperationWriter(r.Context()), actor)
	if accesscheck.IsPolicyDenial(err) {
		return nil
	}
	if err != nil {
		return err
	}
	factor, err := adminauth.FactorControls(r.Context(), s.security, account.ID)
	if err != nil || factor.Locked {
		return err
	}
	screen.partition, err = s.partition(ctx, actor)
	if err != nil {
		return err
	}
	for _, spec := range s.localSpecs {
		err = s.plans[spec.Key].Authorize(ctx)
		if accesscheck.IsPolicyDenial(err) || errors.Is(err, resource.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		option, err := s.proposalOption(ctx, spec)
		if accesscheck.IsPolicyDenial(err) || errors.Is(err, resource.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if len(option.List)+len(option.Detail) == 0 {
			continue
		}
		if hasProposals(option.Resource) {
			screen.ProposalsURL = requestURL(r, mcpProposalsPath)
		}
		screen.Resources = append(screen.Resources, option)
	}
	screen.CanIssue = len(screen.Resources) > 0
	if factor.CodeLabel != "" {
		screen.needsMFA = true
		screen.CodeLabel, screen.CodeLabels = s.mcpCodeLabels(r, factor.CodeLabel)
	}
	if factor.SendCode {
		screen.SendCodeURL = requestURL(r, mcpCode)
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

func (s *Service) issuanceContext(r *web.Request, a adminauth.Account) (context.Context, uint64, error) {
	actor := (mcpKey{AccountID: a.ID}).actor()
	key := "flint:mcp:issue:" + panelstore.Table(r, mcpTable) + ":" + actor.Subject
	if _, err := rate.Attempt(r, key, rate.PerMinute(8)); err != nil {
		return nil, 0, err
	}
	return s.host.Authorize(panelstore.OperationWriter(r.Context()), actor)
}

func (s *Service) create(r *web.Request) *web.Response {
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
	// The new item can displace the last key on page one. Supply a location
	// for that item without counting or reloading the user's key history.
	return web.JSON(map[string]any{
		"token": token, "key": key.view(r, a, nil), "nextUrl": requestURL(r, mcpSettings) + "?page=2",
	}).WithHeader("Cache-Control", "private, no-store")
}

func (s *Service) sendCode(r *web.Request) *web.Response {
	return s.sendMCPCode(r, false)
}

func (s *Service) sendRemoteCode(r *web.Request) *web.Response {
	return s.sendMCPCode(r, true)
}

func (s *Service) sendMCPCode(r *web.Request, remote bool) *web.Response {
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
	if err == nil && remote {
		err = s.remotePermission(ctx)
	}
	if err == nil {
		err = adminauth.BeginReauth(ctx, s.security, a, form.Current)
	}
	if err != nil {
		return mcpError(r, err)
	}
	return web.JSON(map[string]bool{"ok": true})
}

func (s *Service) revoke(r *web.Request) *web.Response {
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

// Keep the localized string for existing bundles. New clients can switch
// language without reloading a credential form or a one-time key.
func (s *Service) mcpCodeLabels(r *web.Request, label string) (string, map[string]string) {
	return s.host.TranslateAuthText(panelweb.NoticeLocale(r), label),
		map[string]string{"en": label, "ru": s.host.TranslateAuthText("ru", label)}
}

func mcpError(r *web.Request, err error) *web.Response {
	_, limited := errors.AsType[*rate.TooManyAttemptsError](err)
	switch {
	case limited || errors.Is(err, adminauth.ErrSendLimited):
		return panelweb.ResponseError(r, http.StatusTooManyRequests, "Too many attempts. Try again later.")
	case errors.Is(err, resource.ErrNotFound):
		return web.Abort(http.StatusNotFound)
	case errors.Is(err, resource.ErrForbidden), errors.Is(err, rbac.ErrDenied):
		return web.Abort(http.StatusForbidden)
	case errors.Is(err, rbac.ErrConflict):
		return panelweb.ResponseError(r, http.StatusConflict, "Access has changed. Reload the page.")
	case adminauth.IsDenied(err), errors.Is(err, resource.ErrInvalidQuery):
		return panelweb.ResponseError(r, http.StatusUnprocessableEntity, "Check your details and try again.")
	default:
		return web.Abort(http.StatusServiceUnavailable)
	}
}

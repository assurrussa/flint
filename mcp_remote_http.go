package flint

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	remoteSettingsPath = "/settings/mcp-clients"
	remoteCodePath     = remoteSettingsPath + "/code"
	remoteDestination  = "flint.settings.mcp-clients"
	remotePage         = "Flint/Settings/MCPClients"
)

func (s *mcpService) remoteSettings(mod *Module) {
	const title = "MCP clients"
	titles := map[string]string{"ru": "Клиенты MCP"}
	identity := func(r *web.Request) error {
		if !accesscheck.AllowsMutation(r.Context()) {
			return resource.ErrForbidden
		}
		return nil
	}
	mod.Settings = append(mod.Settings, Setting{
		ID: remoteDestination, Group: SettingSecurity, Title: title, Titles: titles, Order: 66,
		URL: s.panel.URL(remoteSettingsPath), Authorize: identity, SettingsPage: true,
	})
	mod.Routes = append(mod.Routes,
		(Route{Method: http.MethodGet, Path: remoteSettingsPath, Page: remotePage, Authorize: identity, Handler: s.showRemote}).
			WithNavigation(Navigation{ID: remoteDestination, Parent: panelweb.SettingsID, Hidden: true, Title: title, Titles: titles}),
		Route{
			Method: http.MethodPost, Path: remoteCodePath, Destination: remoteDestination,
			Permission: MCPRemote, Authorize: identity, Handler: s.sendRemoteCode,
		},
		Route{
			Method: http.MethodPost, Path: remoteSettingsPath, Destination: remoteDestination,
			Permission: MCPRemote, Authorize: identity, Handler: s.createRemote,
		},
		Route{
			Method: http.MethodPost, Path: remoteSettingsPath + "/{id}/revoke", Destination: remoteDestination,
			Authorize: identity, Handler: s.revokeRemote,
		},
	)
}

type remoteClientView struct {
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	Resources []MCPResource `json:"resources"`
}

type remoteGrantView struct {
	ID         string     `json:"id"`
	ClientID   string     `json:"clientId"`
	Name       string     `json:"name"`
	Resources  []string   `json:"resources"`
	CreatedAt  time.Time  `json:"createdAt"`
	ExpiresAt  time.Time  `json:"expiresAt"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
	Status     string     `json:"status"`
	RevokeURL  string     `json:"revokeUrl,omitempty"`
}

type remoteScreen struct {
	ResourceURL           string             `json:"resourceUrl"`
	Grants                []remoteGrantView  `json:"grants"`
	Clients               []remoteClientView `json:"clients"`
	CanIssue              bool               `json:"canIssue"`
	IssueURL              string             `json:"issueUrl"`
	CodeLabel             string             `json:"codeLabel,omitempty"`
	SendCodeURL           string             `json:"sendCodeUrl,omitempty"`
	Back                  string             `json:"back"`
	BackLabel             string             `json:"backLabel"`
	PreviousURL           string             `json:"previousUrl,omitempty"`
	NextURL               string             `json:"nextUrl,omitempty"`
	PageSize              int                `json:"pageSize"`
	partition, subject    string
	needsMFA, unavailable bool
}

func (s *mcpService) showRemote(r *web.Request) *web.Response {
	account, err := mcpAccountFor(r)
	if err != nil {
		return web.Abort(adminAdmissionStatus(err))
	}
	page := r.Page(25)
	page.URL = &url.URL{Path: PanelURL(r, remoteSettingsPath)}
	rows, err := remoteGrants(r).WhereEq(mcpAccount, account.ID).
		OrderByDesc("created_at").OrderByDesc("id").SimplePaginate[mcpRemoteRow](r, page)
	if err != nil {
		return web.Fail(err)
	}
	screen := remoteScreen{
		Grants: make([]remoteGrantView, 0, len(rows.Items())), Clients: []remoteClientView{},
		ResourceURL: s.remote.URL, IssueURL: PanelURL(r, remoteSettingsPath),
		PreviousURL: rows.PreviousPageURL(), NextURL: rows.NextPageURL(), PageSize: page.Size,
	}
	if err = s.remoteOptions(r, account, &screen); err != nil {
		screen.Clients, screen.unavailable = []remoteClientView{}, !isPolicyDenial(err)
	}
	for _, row := range rows.Items() {
		screen.Grants = append(screen.Grants, s.grantView(r, row, account, &screen))
	}
	screen.Back, screen.BackLabel = settingsReturn(r)
	items, _ := panelweb.RequestSettings(r)
	return inertia.Render(remotePage, inertia.Props{settingsItemsProp: items, "mcpClients": screen})
}

func (s *mcpService) remoteOptions(r *web.Request, account adminauth.Account, screen *remoteScreen) error {
	actor := mcpActor(account.ID)
	ctx, _, err := s.authorize(operationWriter(r.Context()), actor)
	if err != nil {
		return err
	}
	if err = s.remotePermission(ctx); err != nil {
		return err
	}
	screen.subject, err = s.remote.ResolveAccount(ctx, actor)
	if err != nil || !validMCPLabel(screen.subject, 4096) {
		return resource.ErrForbidden
	}
	screen.partition, err = s.partition(ctx, actor)
	if err != nil {
		return err
	}
	factor, err := accountFactorControls(r, s.security, account.ID)
	if err != nil || factor.Locked {
		return err
	}
	for _, client := range s.remote.Clients {
		view := remoteClientView{ID: client.ID, Name: client.Name}
		for _, key := range client.Read {
			err = s.plans[key].Authorize(ctx)
			if isPolicyDenial(err) || errors.Is(err, resource.ErrNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			spec := s.spec(key)
			spec.ProposeCreate, spec.ProposeUpdate = nil, nil
			view.Resources = append(view.Resources, spec)
		}
		if len(view.Resources) > 0 {
			screen.Clients = append(screen.Clients, view)
		}
	}
	screen.CanIssue = len(screen.Clients) > 0
	if factor.CodeLabel != "" {
		screen.needsMFA = true
		screen.CodeLabel = authText(panelweb.NoticeLocale(r), factor.CodeLabel)
	}
	if factor.SendCode {
		screen.SendCodeURL = PanelURL(r, remoteCodePath)
	}
	return nil
}

func (s *mcpService) grantView(r *web.Request, row mcpRemoteRow, a adminauth.Account, screen *remoteScreen) remoteGrantView {
	out := remoteGrantView{
		ID: row.ID, ClientID: row.ClientID, Name: row.Name, Resources: []string{},
		CreatedAt: time.Unix(row.CreatedAt, 0).UTC(), ExpiresAt: time.Unix(row.ExpiresAt, 0).UTC(),
	}
	if row.LastUsedAt != 0 {
		last := time.Unix(row.LastUsedAt, 0).UTC()
		out.LastUsedAt = &last
	}
	var grant mcpGrant
	invalid := json.Unmarshal([]byte(row.GrantJSON), &grant) != nil
	for _, spec := range grant.Resources {
		out.Resources = append(out.Resources, spec.Key)
	}
	switch {
	case row.RevokedAt != 0:
		out.Status = "revoked"
	case row.ExpiresAt <= date.Now(r).Unix():
		out.Status = "expired"
	default:
		out.RevokeURL = PanelURL(r, remoteSettingsPath+"/"+row.ID+"/revoke")
		switch {
		case invalid || row.SecurityVersion != a.SecurityVersion:
			out.Status = "invalid"
		case screen == nil:
			out.Status = mcpActive
		default:
			out.Status = screen.status(row, grant, s.remote.clientKey(row.ClientID))
		}
	}
	return out
}

func (screen *remoteScreen) status(row mcpRemoteRow, grant mcpGrant, key string) string {
	if screen.unavailable || row.ClientKey != key || screen.CanIssue && screen.partition != grant.Partition {
		return mcpUnavailable
	}
	if !screen.CanIssue || screen.needsMFA && !row.VerifiedMFA ||
		row.IdentityKey != operationHash(key, screen.subject) {
		return mcpSuspended
	}
	for _, client := range screen.Clients {
		if client.ID != row.ClientID {
			continue
		}
		for _, spec := range client.Resources {
			if _, ok := grant.effective(spec); ok {
				return mcpActive
			}
		}
	}
	return mcpSuspended
}

func (s *mcpService) createRemote(r *web.Request) *web.Response {
	a, failure := mcpRequest(r)
	if failure != nil {
		return failure
	}
	form, failure := panelweb.ReadJSON[mcpRemoteForm](r)
	if failure != nil {
		return failure
	}
	ctx, generation, err := s.issuanceContext(r, a)
	if err == nil {
		err = s.remotePermission(ctx)
	}
	if err != nil {
		return mcpError(r, err)
	}
	row, replaced, err := s.issueRemote(ctx, a, generation, form)
	if err != nil {
		return mcpError(r, err)
	}
	return web.JSON(map[string]any{
		"grant": s.grantView(r, row, a, nil), "replacedId": replaced, "nextUrl": PanelURL(r, remoteSettingsPath) + "?page=2",
	}).WithHeader("Cache-Control", "private, no-store")
}

func (s *mcpService) revokeRemote(r *web.Request) *web.Response {
	a, failure := mcpRequest(r)
	if failure != nil {
		return failure
	}
	if _, failure = panelweb.ReadJSON[struct{}](r); failure != nil {
		return failure
	}
	ctx := adminauth.WithOperation(r.Context())
	id := r.PathValue("id")
	err := db.Transaction(ctx, func(tx context.Context) error { return retireRemote(tx, a.ID, id) })
	if err != nil {
		return mcpError(r, err)
	}
	adminauth.LogSecurity(ctx, remoteRevoked, "accepted", slog.String("grant", id))
	return web.JSON(map[string]bool{"ok": true})
}

package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/assurrussa/gowebsocket/pusher"
	"go.laravel.com/auth"
	"go.laravel.com/broadcast"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	laravelmiddleware "go.laravel.com/middleware"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/session"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/examples/starter/policies"
	"github.com/assurrussa/flint/realtime"
	"github.com/assurrussa/flint/resource"
)

const (
	categoryLivePermission = "starter.category.live"
	categoryScopeKind      = "category"
	categoryChannel        = "category."
	livePrincipalNamespace = "laravel"
	liveSessionPrefix      = "starter-session:"
	categoryAccessWindow   = 5 * time.Second
)

var (
	browserDNSHost    = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)*[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.?$`)
	errCategoryOrigin = errors.New("flint starter realtime requires an exact http or https APP_URL origin")
)

type categoryLivePilot struct {
	panel   *flint.Panel
	gateway RealtimeGateway
}

func webScheme(scheme string) bool {
	return scheme == "http" || scheme == "https"
}

// RealtimeBrowserOrigin validates and canonicalizes the same-origin gateway setting.
func RealtimeBrowserOrigin(value string) (string, error) {
	base, err := url.Parse(value)
	if err != nil || !webScheme(base.Scheme) ||
		base.User != nil || base.ForceQuery || base.RawQuery != "" || strings.Contains(value, "#") ||
		(base.EscapedPath() != "" && base.EscapedPath() != "/") {
		return "", errCategoryOrigin
	}
	host := strings.ToLower(base.Hostname())
	if address, err := netip.ParseAddr(host); err == nil && address.Zone() == "" {
		if strings.HasPrefix(base.Host, "[") != address.Is6() {
			return "", errCategoryOrigin
		}
		host = address.String()
	} else if len(host) > 253 || strings.HasPrefix(base.Host, "[") || !browserDNSHost.MatchString(host) {
		return "", errCategoryOrigin
	}
	port, err := categoryBrowserPort(base)
	if err != nil {
		return "", err
	}
	switch {
	case port != "":
		host = net.JoinHostPort(host, port)
	case strings.Contains(host, ":"):
		host = "[" + host + "]"
	}
	return base.Scheme + "://" + host, nil
}

func categoryBrowserPort(origin *url.URL) (string, error) {
	port := origin.Port()
	if port == "" && !strings.HasSuffix(origin.Host, ":") {
		return "", nil
	}
	number, err := strconv.ParseUint(port, 10, 16)
	if err != nil || number == 0 {
		return "", errCategoryOrigin
	}
	if (origin.Scheme == "https" && number == 443) || (origin.Scheme == "http" && number == 80) {
		return "", nil
	}
	return strconv.FormatUint(number, 10), nil
}

func (p *categoryLivePilot) bareRoutes(router *routing.Router) {
	// Background reads must not refresh a database session's idle deadline.
	router.Get("/categories/{id}/live/state", p.state).Middleware(laravelmiddleware.EncryptCookies{})
}

// AuthorizeRealtimeGateway maps the gateway's trusted access batch onto Flint.
func AuthorizeRealtimeGateway(
	ctx context.Context, module *realtime.Module, requests []pusher.AccessRequest,
) ([]pusher.AccessDecision, error) {
	batch := make([]realtime.AccessRequest, len(requests))
	for i, request := range requests {
		var event *realtime.Event
		if request.Event != nil {
			event = new(realtime.Event(*request.Event))
		}
		batch[i] = realtime.AccessRequest{
			AppID: request.AppID, SocketID: request.SocketID, Channel: request.Channel,
			Principal: request.Principal, SessionRef: request.SessionRef, PresenceUserID: request.PresenceUserID,
			MinGeneration: request.MinGeneration, Event: event,
		}
	}
	decisions, err := module.Authorize(ctx, batch)
	if err != nil {
		return nil, err
	}
	result := make([]pusher.AccessDecision, len(decisions))
	for i, decision := range decisions {
		result[i] = pusher.AccessDecision(decision)
	}
	return result, nil
}

func (p *categoryLivePilot) publish(ctx context.Context, id int64) error {
	channel := broadcast.Private(categoryChannel + strconv.FormatInt(id, 10))
	return p.gateway.Publish(ctx, channel, "CategoryUpdated")
}

func liveIdentity(r *web.Request) (realtime.Identity, error) {
	id := auth.ID(r)
	if id == "" || !r.HasSession() || !session.ValidID(r.Session().ID()) {
		return realtime.Identity{}, auth.ErrUnauthenticated
	}
	// The embedded gateway gets a server-side DB reference. Laravel's web
	// middleware encrypts its browser cookie separately.
	return realtime.Identity{
		Principal:  flint.Principal{Namespace: livePrincipalNamespace, Subject: id},
		SessionRef: liveSessionPrefix + r.Session().ID(),
	}, nil
}

func readLiveSession(ctx context.Context, reference string) (realtime.Session, error) {
	observed := time.Now()
	id, valid := strings.CutPrefix(reference, liveSessionPrefix)
	if !valid || !session.ValidID(id) {
		return realtime.Session{}, resource.ErrForbidden
	}
	cfg := config.From(ctx).Session
	if cfg.Connection != "" {
		ctx = db.Connection(ctx, cfg.Connection)
	}
	type row struct {
		UserID       *string
		LastActivity time.Time
	}
	current, err := db.Table(cfg.Table).Select("user_id", "last_activity").WhereEq("id", id).First[row](db.Writer(ctx))
	if db.IsNotFound(err) {
		return realtime.Session{}, resource.ErrForbidden
	}
	if err != nil {
		return realtime.Session{}, err
	}
	deadline := current.LastActivity.Add(cfg.Lifetime)
	if current.UserID == nil || *current.UserID == "" || !date.Now(ctx).Before(deadline) {
		return realtime.Session{}, resource.ErrForbidden
	}
	return realtime.Session{
		Principal:  flint.Principal{Namespace: livePrincipalNamespace, Subject: *current.UserID},
		ObservedAt: observed, ExpiresAt: deadline,
	}, nil
}

func liveChannel(_ context.Context, channel string) (realtime.ChannelAccess, error) {
	id, valid := strings.CutPrefix(channel, "private-"+categoryChannel)
	if _, err := liveID(id); !valid || err != nil {
		return realtime.ChannelAccess{}, resource.ErrForbidden
	}
	return realtime.ChannelAccess{
		Permission: categoryLivePermission,
		Scopes:     []flint.ScopeRef{{Kind: categoryScopeKind, ID: id}},
	}, nil
}

// categoryLiveAccess only applies when the pilot is enabled. The ordinary
// category operations continue to use the starter's model-level policy.
func categoryLiveAccess() *flint.AccessConfig {
	return &flint.AccessConfig{
		Permissions: []string{categoryLivePermission},
		VerifyBootstrapTarget: func(ctx context.Context, principal flint.Principal) error {
			if _, err := livePrincipalID(principal); err != nil {
				return err
			}
			return policies.PanelPrincipal(db.Writer(ctx), principal)
		},
		Policies: &flint.AccessPolicies{
			Admission: func(ctx context.Context, request flint.AdmissionRequest, _ flint.SnapshotView) (flint.AdmissionDecision, error) {
				observed := time.Now()
				id, err := livePrincipalID(request.Principal)
				if err != nil {
					return flint.AdmissionDecision{}, err
				}
				user, err := model.Query[models.User]().WhereEq("id", id).First(db.Writer(ctx))
				if db.IsNotFound(err) {
					return flint.AdmissionDecision{}, resource.ErrForbidden
				}
				return flint.AdmissionDecision{Allowed: user.Admin, ObservedAt: observed}, err
			},
			ByPermission: map[string]flint.BusinessAccessPolicy{categoryLivePermission: checkLiveCategory},
			Default: func(_ context.Context, request flint.AccessRequest, _ flint.SnapshotView) (flint.AccessDecision, error) {
				if request.Socket != nil {
					return flint.AccessDecision{}, resource.ErrForbidden
				}
				return flint.AccessDecision{Mode: flint.AccessAll, ObservedAt: time.Now()}, nil
			},
			AllowColdStart: true,
		},
	}
}

func checkLiveCategory(ctx context.Context, request flint.AccessRequest, _ flint.SnapshotView) (flint.AccessDecision, error) {
	observed := time.Now()
	if len(request.Scopes) != 1 || request.Scopes[0].Kind != categoryScopeKind {
		return flint.AccessDecision{}, resource.ErrForbidden
	}
	id, err := liveID(request.Scopes[0].ID)
	if err != nil {
		return flint.AccessDecision{}, err
	}
	if _, err := loadLiveCategory(ctx, request.Principal, id); err != nil {
		return flint.AccessDecision{}, err
	}
	return flint.AccessDecision{Mode: flint.AccessScopes, Scopes: request.Scopes, ObservedAt: observed}, nil
}

type liveCategory struct {
	ID       int64  `json:"id"`
	Name     string `json:"name" db:"display_name"`
	Revision int64  `json:"revision,string"`
}

// The category team and current user's admin flag are checked in the same
// query that loads the record. Both the state endpoint and the socket lease
// use the writer so the pilot cannot renew from a stale replica.
func loadLiveCategory(ctx context.Context, principal flint.Principal, id int64) (liveCategory, error) {
	user, err := livePrincipalID(principal)
	if err != nil {
		return liveCategory{}, err
	}
	category, err := db.Table("categories").
		Select("categories.id", "categories.display_name", "categories.revision").
		Join("users", "users.team_id", "=", "categories.team_id").
		Where("users.id", "=", user).Where("users.admin", "=", true).
		Where("categories.id", "=", id).First[liveCategory](db.Writer(ctx))
	if db.IsNotFound(err) {
		return liveCategory{}, resource.ErrForbidden
	}
	return category, err
}

func livePrincipalID(principal flint.Principal) (int64, error) {
	if principal.Namespace != livePrincipalNamespace {
		return 0, resource.ErrForbidden
	}
	return liveID(principal.Subject)
}

func liveID(value string) (int64, error) {
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != value {
		return 0, resource.ErrForbidden
	}
	return id, nil
}

func (p *categoryLivePilot) webRoutes(router *routing.Router) {
	router.Get("/categories/{id}/live", p.page)
}

func (p *categoryLivePilot) page(r *web.Request) *web.Response {
	identity, err := liveIdentity(r)
	if err != nil {
		return liveHTTPError(err)
	}
	category, err := categoryForBrowser(r, identity.Principal)
	if err != nil {
		return liveHTTPError(err)
	}
	return web.View("category-live", map[string]any{
		"appKey": p.gateway.Key(), "category": category.ID,
		"categoriesURL": p.panel.URL("/categories"), "stateURL": fmt.Sprintf("/categories/%d/live/state", category.ID),
	}).WithHeader("Cache-Control", "private, no-store")
}

func (p *categoryLivePilot) state(r *web.Request) *web.Response {
	principal, err := liveStatePrincipal(r)
	if err != nil {
		return liveHTTPError(err)
	}
	category, err := categoryForBrowser(r, principal)
	if err != nil {
		return liveHTTPError(err)
	}
	return web.JSON(category).WithHeader("Cache-Control", "private, no-store")
}

func liveStatePrincipal(r *web.Request) (flint.Principal, error) {
	name := config.From(r).Session.Cookie
	if len(r.CookiesNamed(name)) != 1 {
		return flint.Principal{}, auth.ErrUnauthenticated
	}
	cookie, err := r.Cookie(name)
	if err != nil || !session.ValidID(cookie.Value) {
		return flint.Principal{}, auth.ErrUnauthenticated
	}
	current, err := readLiveSession(r, liveSessionPrefix+cookie.Value)
	if errors.Is(err, resource.ErrForbidden) {
		return flint.Principal{}, auth.ErrUnauthenticated
	}
	return current.Principal, err
}

func categoryForBrowser(r *web.Request, principal flint.Principal) (liveCategory, error) {
	id, err := liveID(r.PathValue("id"))
	if err != nil {
		return liveCategory{}, err
	}
	return loadLiveCategory(r, principal, id)
}

func liveHTTPError(err error) *web.Response {
	if errors.Is(err, auth.ErrUnauthenticated) {
		return web.Abort(http.StatusUnauthorized).WithHeader("Cache-Control", "private, no-store")
	}
	if errors.Is(err, resource.ErrForbidden) {
		return web.Abort(http.StatusForbidden).WithHeader("Cache-Control", "private, no-store")
	}
	return web.Fail(err).WithHeader("Cache-Control", "private, no-store")
}

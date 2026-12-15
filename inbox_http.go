package flint

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	inboxUnread       = "unread"
	inboxURLKey       = "url"
	inboxTitle        = "Notifications"
	inboxRussianTitle = "Уведомления"
	inboxSummaryPath  = inboxPath + "/summary"
	inboxItemsPath    = inboxPath + "/items"
	inboxReadAllPath  = inboxPath + "/read-all"
	inboxScopeParam   = "scope"
)

func inboxRoutes() []Route {
	identity := func(r *web.Request) error {
		if !accesscheck.AllowsMutation(r.Context()) {
			return resource.ErrForbidden
		}
		if _, err := verifiedPrincipal(r.Context()); err != nil {
			return resource.ErrForbidden
		}
		return nil
	}
	document := (Route{Method: http.MethodGet, Path: inboxPath, Page: inboxPage, Authorize: identity}).WithNavigation(Navigation{
		ID: inboxModule, Title: inboxTitle, Titles: map[string]string{"ru": inboxRussianTitle}, Hidden: true,
	})
	panelweb.PrepareRoute(&document, prepareInbox)
	api := func(method, path string, fn func(inboxRequest) *web.Response) Route {
		return panelweb.APIRoute(Route{Method: method, Path: path, Authorize: identity, Handler: inboxHandler(fn)})
	}
	return []Route{
		document,
		api(http.MethodGet, inboxSummaryPath, inboxSummary),
		api(http.MethodGet, inboxItemsPath, inboxItems),
		api(http.MethodPost, inboxPath+"/{id}/read", inboxMark),
		api(http.MethodPost, inboxReadAllPath, inboxMarkAll),
	}
}

type inboxViewer struct{}

func prepareInbox(r *web.Request, _ func(string) string) (*web.Request, *web.Response) {
	ctx := r.Context()
	recipient, err := From(ctx).operations.Load().inbox.recipient(ctx)
	if err != nil {
		return r, web.Abort(http.StatusForbidden)
	}
	return r.WithContext(context.WithValue(ctx, inboxViewer{}, recipient)), nil
}

func shareInbox(r *web.Request, state *PanelState) error {
	ctx := operationWriter(r.Context())
	in := From(ctx).operations.Load().inbox
	recipient, ok := ctx.Value(inboxViewer{}).(inboxRecipient)
	var err error
	if !ok {
		recipient, err = in.recipient(ctx)
	}
	if unavailableOwner(err) || err != nil && in.scope != nil {
		return nil
	}
	if err != nil {
		return err
	}
	owner := recipient.key()
	count, err := inboxCount(ctx, owner)
	if err != nil {
		return err
	}
	binding := "?" + inboxScopeParam + "=" + inboxScopeTag(ctx, owner)
	state.Props["notificationCenter"] = inertia.Props{
		inboxURLKey: PanelURL(r, inboxPath), "itemsUrl": PanelURL(r, inboxItemsPath) + binding,
		"summaryUrl": PanelURL(r, inboxSummaryPath) + binding,
		inboxUnread:  count, "intervalSeconds": in.seconds,
	}
	return nil
}

// Bind the document's polling URLs to the original inbox without exposing a
// subject or tenant. This tag detects stale tabs. It never grants access.
func inboxScopeTag(ctx context.Context, owner string) string {
	mac := hmac.New(sha256.New, []byte(config.From(ctx).App.Key))
	_, _ = mac.Write([]byte("flint/inbox/v1/" + owner))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

type inboxRequest struct {
	*web.Request
	service *inboxService
	owner   string
}

func inboxHandler(handler func(inboxRequest) *web.Response) web.Handler {
	return func(r *web.Request) *web.Response {
		in := From(r.Context()).operations.Load().inbox
		recipient, err := in.recipient(r.Context())
		if err != nil {
			return web.Abort(http.StatusForbidden)
		}
		owner := recipient.key()
		if q := r.URL.Query(); q.Has(inboxScopeParam) && q.Get(inboxScopeParam) != inboxScopeTag(r.Context(), owner) {
			return web.JSON(map[string]string{"code": "inbox_scope_changed"}).WithStatus(http.StatusForbidden)
		}
		return handler(inboxRequest{Request: r, service: in, owner: owner})
	}
}

func inboxSummary(r inboxRequest) *web.Response {
	unread, err := inboxCount(r.Context(), r.owner)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]int{inboxUnread: unread})
}

func inboxMark(r inboxRequest) *web.Response { return r.acknowledge(r.PathValue("id"), false) }
func inboxMarkAll(r inboxRequest) *web.Response {
	through := r.URL.Query().Get("through")
	if len(through) != 64 {
		return web.Abort(http.StatusBadRequest)
	}
	return r.acknowledge(through, true)
}

func (r inboxRequest) acknowledge(id string, all bool) *web.Response {
	if len(id) != 64 {
		return web.Abort(http.StatusNotFound)
	}
	err := acknowledgeInbox(r.Context(), r.owner, id, all)
	if errors.Is(err, resource.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	return inboxSummary(r)
}

type inboxItem struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Message   string `json:"message"`
	CreatedAt string `json:"createdAt"`
	ReadAt    string `json:"readAt,omitempty"`
	URL       string `json:"url,omitempty"`
	ReadURL   string `json:"readUrl"`
}

func (r inboxRequest) item(row inboxRow, available map[string]NavigationItem) inboxItem {
	item := inboxItem{
		ID: row.ID, Kind: row.Kind, Title: row.Title, Message: row.Message,
		CreatedAt: inboxTime(row.CreatedAt), ReadURL: PanelMutationURL(r.Request, inboxPath+"/"+row.ID+"/read"),
	}
	if row.ReadAt != 0 {
		item.ReadAt = inboxTime(row.ReadAt)
	}
	target, ok := available[row.Destination]
	if !ok || target.Group || target.URL == "" {
		return item
	}
	if row.Reference == "" {
		item.URL = target.URL
		return item
	}
	if resolve := r.service.resolve; resolve != nil {
		link := resolve(r.Request, row.Destination, row.Reference)
		if inboxPanelLink(r.Request, link) {
			item.URL = link
		}
	}
	return item
}

func inboxPanelLink(r *web.Request, link string) bool {
	u, err := url.Parse(link)
	if err != nil || !strings.HasPrefix(link, "/") || strings.HasPrefix(link, "//") ||
		u.Host != "" || u.Scheme != "" || path.Clean(u.Path) != u.Path || strings.ContainsAny(u.Path, "\\%\x00\r\n\t") {
		return false
	}
	base := PanelURL(r, "/")
	return base == "/" || u.Path == base || strings.HasPrefix(u.Path, base+"/")
}

func inboxTime(ms int64) string { return time.UnixMilli(ms).UTC().Format(time.RFC3339Nano) }

func inboxItems(r inboxRequest) *web.Response {
	query := r.URL.Query()
	limit := 25
	if query.Has("limit") {
		n, err := strconv.Atoi(query.Get("limit"))
		if err != nil || n < 1 || n > 100 {
			return web.Abort(http.StatusBadRequest)
		}
		limit = n
	}
	cursor, err := parseInboxCursor(query.Get("after"))
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	ctx := r.Context()
	rows, err := readInbox(ctx, r.owner, cursor, limit, query.Get(inboxUnread) == "1")
	if errors.Is(err, resource.ErrInvalidQuery) {
		return web.Abort(http.StatusBadRequest)
	}
	if err != nil {
		return web.Fail(err)
	}
	unread, err := inboxCount(ctx, r.owner)
	if err != nil {
		return web.Fail(err)
	}
	if cursor.through == "" && len(rows) > 0 {
		cursor.through = rows[0].ID
	}
	data := map[string]any{inboxUnread: unread, "readAllUrl": ""}
	if len(rows) > limit {
		rows = rows[:limit]
		data["next"] = fmt.Sprintf("%s.%d", cursor.through, rows[limit-1].PositionNo)
	}
	if cursor.through != "" {
		data["readAllUrl"] = PanelMutationURL(r.Request, inboxReadAllPath+"?through="+cursor.through)
	}
	available := r.service.registry.availableDestinations(r.Request)
	items := make([]inboxItem, len(rows))
	for i, row := range rows {
		items[i] = r.item(row, available)
	}
	data["items"] = items
	return web.JSON(data)
}

func readInbox(ctx context.Context, owner string, cursor inboxCursor, limit int, unread bool) ([]inboxRow, error) {
	q := inboxRows(ctx, owner)
	if unread {
		q = q.WhereEq(inboxRead, 0)
	}
	if cursor.before > 0 {
		top, err := inboxPosition(ctx, owner, cursor.through)
		if errors.Is(err, resource.ErrNotFound) || err == nil && top < cursor.before {
			return nil, resource.ErrInvalidQuery
		}
		if err != nil {
			return nil, err
		}
		q = q.WhereLt(inboxSeq, cursor.before)
	}
	return q.OrderByDesc(inboxSeq).Limit(limit + 1).Get[inboxRow](ctx)
}

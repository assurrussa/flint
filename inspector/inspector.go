// Package inspector measures authorized Flint page preparation and the SQL
// inside individual table reads. The host owns the policy and query listener.
package inspector

import (
	"context"
	"maps"
	"net/http"
	"regexp"
	"sync"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

// Mode limits what may be collected for a scope.
type Mode uint8

const (
	Off Mode = iota
	Basic
	Detailed
	Debug
)

// Settings replaces the less specific configuration as a unit. A zero
// Slow threshold uses 100 ms. HideHeader and HideFooter are independent.
type Settings struct {
	Mode                   Mode
	Slow                   time.Duration
	HideHeader, HideFooter bool
}

// Table identifies a declared table on a panel-relative route template.
// Neither field is derived from URL parameters.
type Table struct {
	Page string
	Key  string
}

// Scope describes a registered route, optional resource and optional table.
type Scope struct {
	Page, Resource, Table string
}

// Access limits the effective mode. ProductionDebug is a second, independent
// permission required for Debug outside development.
type Access struct {
	Max             Mode
	ProductionDebug bool
}

// Config enables the inspector explicitly. Precedence from lowest to highest
// is Default, Resources, Pages, Tables. Default is Debug in development and
// Off elsewhere. Only an explicit scoped Debug can reveal SQL in production.
type Config struct {
	Enabled, Development bool
	Default              *Settings
	Resources            map[string]Settings
	Pages                map[string]Settings
	Tables               map[Table]Settings
	Authorize            func(*web.Request, Scope) Access
}

// Inspector holds immutable configuration shared by panel requests.
type Inspector struct {
	cfg        Config
	base       Settings
	tablePages map[string]bool
	queries    bool
}

// New freezes the configuration. A missing policy denies all access.
func New(cfg Config) *Inspector {
	if !cfg.Enabled || cfg.Authorize == nil {
		return nil
	}
	i := &Inspector{cfg: cfg, tablePages: make(map[string]bool)}
	if cfg.Development {
		i.base.Mode = Debug
	}
	if cfg.Default != nil {
		i.base = *cfg.Default
	}
	if !cfg.Development && i.base.Mode == Debug {
		i.base.Mode = Detailed
	}
	i.cfg.Default = nil
	i.cfg.Pages = maps.Clone(cfg.Pages)
	i.cfg.Resources = maps.Clone(cfg.Resources)
	i.cfg.Tables = maps.Clone(cfg.Tables)
	active := false
	enable := func(s Settings) {
		if !s.visible() {
			return
		}
		active = true
		i.queries = i.queries || s.Mode >= Detailed
	}
	enable(i.base)
	for _, s := range cfg.Pages {
		enable(s)
	}
	for _, s := range cfg.Resources {
		enable(s)
	}
	for table, s := range cfg.Tables {
		if s.visible() && validKey.MatchString(table.Key) {
			i.tablePages[table.Page] = true
			enable(s)
		}
	}
	if !active {
		return nil
	}
	return i
}

// Install composes Laravel's existing listener once, before application boot.
// A fully disabled or Basic-only inspector leaves it untouched.
func (i *Inspector) Install(options *laravel.Options) {
	if i == nil || !i.queries {
		return
	}
	host := options.QueryListener
	options.QueryListener = func(ctx context.Context, q db.ExecutedQuery) {
		if host != nil {
			host(ctx, q)
		}
		if table, ok := ctx.Value(tableKey{}).(*selection); ok && table.owner == i {
			table.record(q)
		}
	}
}

func (s Settings) visible() bool {
	return s.Mode > Off && s.Mode <= Debug && (!s.HideFooter || !s.HideHeader)
}

func (i *Inspector) configured(scope Scope) Settings {
	s := i.base
	if item, ok := i.cfg.Resources[scope.Resource]; ok && scope.Resource != "" {
		s = item
	}
	if item, ok := i.cfg.Pages[scope.Page]; ok {
		s = item
	}
	if item, ok := i.cfg.Tables[Table{scope.Page, scope.Table}]; ok && scope.Table != "" {
		s = item
	}
	return s
}

func (i *Inspector) settings(r *web.Request, scope Scope) Settings {
	s := i.configured(scope)
	if !s.visible() {
		return Settings{}
	}
	access := i.cfg.Authorize(r, scope)
	if access.Max == Off || access.Max > Debug {
		return Settings{}
	}
	s.Mode = min(access.Max, s.Mode)
	if s.Mode == Debug && !i.cfg.Development && !access.ProductionDebug {
		s.Mode = Detailed
	}
	if s.Slow <= 0 {
		s.Slow = 100 * time.Millisecond
	}
	return s
}

type (
	pageKey  struct{}
	tableKey struct{}
)

type visit struct {
	owner    *Inspector
	request  *web.Request
	scope    Scope
	settings Settings
	start    time.Time
	mu       sync.Mutex
	tables   []*selection
}

// Begin starts a page after route authorization and before shared props.
// Unselected routes pass through without a timer or a new request context.
func (i *Inspector) Begin(r *web.Request, scope Scope) *web.Request {
	if i == nil || r.Method != http.MethodGet || !r.HasSession() {
		return r
	}
	scope.Table = ""
	// A table can inherit the page mode and have its own grant. The table
	// keys become known only when ForTable authorizes each selection.
	if !i.configured(scope).visible() && !i.tablePages[scope.Page] {
		return r
	}
	base := i.settings(r, scope)
	v := &visit{owner: i, request: r, scope: scope, settings: base, start: time.Now()}
	return r.WithContext(context.WithValue(r.Context(), pageKey{}, v))
}

var validKey = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_.-]{0,79}$`)

// ForTable derives the context for a single selection, including its
// pagination and eager loading. Keep the original context for other work.
func (i *Inspector) ForTable(ctx context.Context, key string) context.Context {
	if i == nil {
		return ctx
	}
	// A nested table, including a hidden one, must never contribute to
	// the enclosing selection.
	if _, nested := ctx.Value(tableKey{}).(*selection); nested {
		ctx = context.WithValue(ctx, tableKey{}, struct{}{})
	}
	v, ok := ctx.Value(pageKey{}).(*visit)
	if !ok || v.owner != i || !validKey.MatchString(key) {
		return ctx
	}
	scope := v.scope
	scope.Table = key
	settings := i.settings(v.request, scope)
	if !settings.visible() {
		return ctx
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.tables) >= maxTables {
		return ctx
	}
	table := &selection{
		owner: i, settings: settings,
		info: tableReport{Key: key, Header: !settings.HideHeader, Footer: !settings.HideFooter},
	}
	v.tables = append(v.tables, table)
	if settings.Mode < Detailed {
		return ctx
	}
	return context.WithValue(ctx, tableKey{}, table)
}

const flashKey = "flintInspector"

// Document finishes preparation immediately after the declared page handler
// returns. Laravel serializes Inertia later in web.Handler.Respond. Flash data
// is consumed by this render and excluded from history and partial prop merges.
func (i *Inspector) Document(handler web.Handler) web.Handler {
	if i == nil {
		return handler
	}
	return func(r *web.Request) *web.Response {
		v, ok := r.Context().Value(pageKey{}).(*visit)
		if !ok || v.owner != i {
			return handler(r)
		}
		res := handler(r)
		if res == nil || res.Status != http.StatusOK || len(res.Body) != 0 ||
			res.Header.Get("Content-Type") != "text/html; charset=utf-8" {
			return res
		}
		report := v.report()
		if report == nil {
			return res
		}
		inertia.Flash(r, flashKey, report)
		// Laravel Go's Inertia render consumes inertia.flash_data. A deferred
		// HTML view can also finish with 200 and a body, leaving it untouched.
		// Remove only our entry on every exit and preserve host notifications.
		defer r.Session().Forget("inertia.flash_data." + flashKey)
		return web.Handler(func(*web.Request) *web.Response { return res }).Respond(r)
	}
}

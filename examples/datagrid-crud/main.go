// This local-only Laravel application uses DataGrid without installing Flint.
package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/datagrid"
	gridmodel "github.com/assurrussa/flint/datagrid/laravel"
)

//go:embed products.html
var views embed.FS

type Product struct {
	ID        int64
	Name      string
	Price     int64
	Status    string
	DeletedAt *time.Time
}

const (
	nameField   = "name"
	priceField  = "price"
	statusField = "status"
	active      = "active"
	archived    = "archived"
	edit        = "edit"
	trash       = "trash"
	restore     = "restore"
	purge       = "purge"
)

func (p Product) allows(action string) bool {
	switch action {
	case edit:
		return p.DeletedAt == nil
	case trash:
		return p.DeletedAt == nil && p.Status != archived
	case restore, purge:
		return p.DeletedAt != nil
	default:
		return false
	}
}

// The view gets only presentation data. These callbacks don't mutate rows.
func productActions() []datagrid.Action[Product] {
	build := func(key, label string) datagrid.Action[Product] {
		return datagrid.Action[Product]{
			RowAction: datagrid.RowAction{Key: key, Label: label},
			Visible:   func(_ context.Context, p Product) (bool, error) { return p.allows(key), nil },
		}
	}
	return []datagrid.Action[Product]{
		build(edit, "Edit"), build(trash, "Move to trash"), build(restore, "Restore"), build(purge, "Delete permanently"),
	}
}

func productSource(trashed bool) (datagrid.Source[Product], error) {
	return gridmodel.Model(gridmodel.Options[Product]{
		Key: "id", SearchColumns: []string{nameField},
		SortColumns:   map[string]string{nameField: nameField, priceField: priceField},
		FilterColumns: map[string]string{statusField: statusField},
		Scope: func(_ context.Context, q *model.Builder[Product]) (*model.Builder[Product], error) {
			if trashed {
				return q.WhereNotNull("deleted_at"), nil
			}
			return q.WhereNull("deleted_at"), nil
		},
	})
}

type catalog struct {
	live, deleted datagrid.Source[Product]
	mu            sync.Mutex
	lastEvent     string
}

func (c *catalog) record(message string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastEvent = message
}

func (c *catalog) recentEvent() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastEvent
}

func (c *catalog) options(port string) laravel.Options {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	host := net.JoinHostPort("127.0.0.1", port)
	return laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV": "local", "APP_URL": "http://" + host, "APP_KEY": "base64:" + base64.StdEncoding.EncodeToString(key),
			"SERVER_HOST": "127.0.0.1", "SERVER_PORT": port, "SESSION_DRIVER": "memory", "DATABASE_URL": "sqlite::memory:",
		}),
		Drivers: []db.Driver{sqlite.Driver}, Views: views,
		Register: func(reg *laravel.Registrar) error {
			reg.Listeners(
				laravel.Listen(func(_ context.Context, e model.Created[Product]) error {
					c.record("Created: " + e.Model.Name)
					return nil
				}),
				laravel.Listen(func(_ context.Context, e model.Updated[Product]) error {
					action := "Updated: "
					if _, changed := e.Changed("deleted_at"); changed {
						action = "Restored: "
						if e.Model.DeletedAt != nil {
							action = "Moved to trash: "
						}
					}
					c.record(action + e.Model.Name)
					return nil
				}),
				laravel.Listen(func(_ context.Context, e model.Deleted[Product]) error {
					c.record("Deleted permanently: " + e.Model.Name)
					return nil
				}),
			)
			return nil
		},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Global.Append(web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
				peer, _, err := net.SplitHostPort(r.RemoteAddr)
				if err != nil || peer != "127.0.0.1" || r.Host != host {
					return web.Abort(http.StatusForbidden)
				}
				return next(r)
			}))
		},
		Routes: laravel.Routes{Web: func(router *routing.Router, _ *config.Config) {
			router.Get("/", c.index)
			router.Post("/products", c.create)
			router.Post("/products/{id}/{action}", c.change)
		}},
	}
}

func newCatalog() (*catalog, error) {
	live, err := productSource(false)
	if err != nil {
		return nil, err
	}
	deleted, err := productSource(true)
	if err != nil {
		return nil, err
	}
	return &catalog{live: live, deleted: deleted}, nil
}

func seed(ctx context.Context) error {
	if err := db.From(ctx).Schema().Create(ctx, "products", func(t *db.Blueprint) {
		t.ID()
		t.String(nameField)
		t.Integer(priceField)
		t.String(statusField)
		t.Timestamp("deleted_at").Nullable()
	}); err != nil {
		return err
	}
	for _, p := range []Product{
		{Name: "Notebook", Price: 450, Status: active},
		{Name: "Retired planner", Price: 950, Status: archived},
		{Name: "Pencil", Price: 125, Status: active},
	} {
		if err := model.Create(ctx, &p); err != nil {
			return err
		}
	}
	return nil
}

type productRow struct {
	Product
	Actions []datagrid.RowAction
}

func (c *catalog) index(r *web.Request) *web.Response {
	q := r.URL.Query()
	load := c.live
	trashed := q.Get("view") == "trash"
	if trashed {
		load = c.deleted
	}
	status := q.Get(statusField)
	if status != "" && status != active && status != archived {
		return web.Abort(http.StatusBadRequest)
	}
	filters := map[string]string{}
	if status != "" {
		filters[statusField] = status
	}
	number := 1
	if value := q.Get("page"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 {
			return web.Abort(http.StatusBadRequest)
		}
		number = parsed
	}
	sort := q.Get("sort")
	// The form can submit Descending with Default selected. Default has no explicit direction.
	desc := sort != "" && q.Get("direction") == "desc"
	if sort == "" {
		q.Del("direction")
	}
	page, err := load(r.Context(), datagrid.Query{
		Page: number, PageSize: 3, Search: q.Get("search"), Sort: sort, Desc: desc, Filters: filters,
	})
	if errors.Is(err, gridmodel.ErrInvalidQuery) {
		return web.Abort(http.StatusBadRequest)
	}
	if err != nil {
		return web.Fail(err)
	}
	rows := make([]productRow, 0, len(page.Rows))
	actions := productActions()
	for _, p := range page.Rows {
		allowed, err := datagrid.ResolveActions(r.Context(), p, actions...)
		if err != nil {
			return web.Fail(err)
		}
		rows = append(rows, productRow{Product: p, Actions: allowed})
	}
	links := map[string]string{}
	if page.Page > 1 {
		links["Previous"] = pageURL(q, page.Page-1)
	}
	if page.Page*page.PageSize < page.Total {
		links["Next"] = pageURL(q, page.Page+1)
	}
	return web.View("products", map[string]any{
		"Rows": rows, "Trash": trashed, "Search": q.Get("search"),
		"Sort": sort, "Desc": desc, "Filter": status,
		"Event": c.recentEvent(), "Total": page.Total, "Links": links,
	})
}

func pageURL(q url.Values, page int) string {
	q.Set("page", strconv.Itoa(page))
	return "/?" + q.Encode()
}

func input(r *web.Request) (Product, bool) {
	if err := r.ParseForm(); err != nil {
		return Product{}, false
	}
	p := Product{Name: strings.TrimSpace(r.PostForm.Get(nameField)), Status: r.PostForm.Get(statusField)}
	var err error
	p.Price, err = strconv.ParseInt(r.PostForm.Get(priceField), 10, 32)
	return p, err == nil && p.Price >= 0 && p.Name != "" && len(p.Name) <= 100 && (p.Status == active || p.Status == archived)
}

func (c *catalog) create(r *web.Request) *web.Response {
	p, ok := input(r)
	if !ok {
		return web.Abort(http.StatusUnprocessableEntity)
	}
	if err := model.Create(r.Context(), &p); err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/").WithStatus(http.StatusSeeOther)
}

var errForbidden = errors.New("action unavailable for this product")

func (c *catalog) change(r *web.Request) *web.Response {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return web.Abort(http.StatusNotFound)
	}
	action := r.PathValue("action")
	var update db.Values
	switch action {
	case edit:
		p, ok := input(r)
		if !ok {
			return web.Abort(http.StatusUnprocessableEntity)
		}
		update = db.Values{nameField: p.Name, priceField: p.Price, statusField: p.Status}
	case trash:
		update = db.Values{"deleted_at": time.Now().UTC()}
	case restore:
		update = db.Values{"deleted_at": nil}
	case purge:
		if err := r.ParseForm(); err != nil || r.PostForm.Get("confirm") != "yes" {
			return web.Abort(http.StatusUnprocessableEntity)
		}
	default:
		return web.Abort(http.StatusNotFound)
	}
	err = db.Transaction(r.Context(), func(ctx context.Context) error {
		p, err := model.Query[Product]().Find(ctx, id)
		if err != nil {
			return err
		}
		if !p.allows(action) {
			return errForbidden
		}
		if action == purge {
			return model.Delete(ctx, &p)
		}
		return model.Update(ctx, &p, update)
	})
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return web.Abort(http.StatusNotFound)
	case errors.Is(err, errForbidden):
		return web.Abort(http.StatusForbidden)
	case err != nil:
		return web.Fail(err)
	}
	destination := "/"
	if action == trash || action == purge {
		destination = "/?view=trash"
	}
	return web.Redirect(destination).WithStatus(http.StatusSeeOther)
}

func main() {
	if len(os.Args) != 1 {
		_, _ = fmt.Fprintln(os.Stderr, "Run the local-only example without CLI arguments.")
		os.Exit(1)
	}
	if err := run(); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	port := os.Getenv("DATAGRID_DEMO_PORT")
	if port == "" {
		port = "8000"
	}
	c, err := newCatalog()
	if err != nil {
		return err
	}
	app, err := laravel.New(c.options(port))
	if err != nil {
		return err
	}
	defer app.Close()
	ctx := context.Background()
	if err := seed(app.Context(ctx)); err != nil {
		return err
	}
	return app.Run(ctx)
}

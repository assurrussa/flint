package benchmarks_test

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

const (
	orderPageSize = 50
	orderIndex    = "CREATE INDEX orders_list ON profile_orders (organization_id, status, placed DESC, id ASC)"
)

type profileOrder struct {
	ID, OrganizationID, Placed, SellerID int
	Status, Note                         string
	Seller                               *profileSeller `model:"belongs_to"`
}

type profileSeller struct {
	ID   int
	Name string
}

func (profileOrder) TableName() string  { return "profile_orders" }
func (profileSeller) TableName() string { return "profile_sellers" }

func orderList(strategy string) flint.Registration {
	return flint.Model(flint.Resource[profileOrder]{
		Key: strategy, Title: "Orders " + strategy,
		Pagination: datagrid.Pagination{Strategy: strategy, DefaultSize: orderPageSize},
		Fields: []flint.Field{
			fields.Integer("id", "ID"),
			fields.Integer("placed", "Placed", fields.Sortable()),
			fields.Text("status", "Status", fields.Filterable()),
			fields.Text("seller.name", "Seller", fields.Filterable()),
			fields.Text("note", "Note", fields.Searchable()),
		},
	}, flint.ModelOptions[profileOrder]{
		Scope: func(_ context.Context, q *model.Builder[profileOrder]) *model.Builder[profileOrder] {
			return q.WhereEq("organization_id", 1)
		},
		Authorize: func(_ context.Context, op resource.Operation, row *profileOrder) error {
			if op != resource.List || row != nil && row.OrganizationID != 1 {
				return resource.ErrForbidden
			}
			return nil
		},
	})
}

func orderApp(t *testing.T, dsn string, listen db.Listener) *laraveltest.Client {
	t.Helper()
	if dsn == "" {
		dsn = "sqlite:" + filepath.Join(t.TempDir(), "orders.sqlite")
	} else if u, err := url.Parse(dsn); err != nil || u.Hostname() != "127.0.0.1" || u.Port() == "" ||
		u.Path != "/flint_orders" || u.Scheme != "postgres" && u.Scheme != "mysql" {
		t.Fatal("use make profile-orders to create a disposable database")
	}
	panel := flint.New(flint.Config{
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) {
			return flint.Principal{Namespace: "staff", Subject: "reader"}, true, nil
		},
		Authorize: func(context.Context, flint.Principal) error { return nil },
	}, flint.CRUD(orderList(datagrid.Counted), orderList(datagrid.Simple), orderList(datagrid.Cursor)))
	return laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver},
		Packages: []laravel.Package{panel}, QueryListener: listen,
	}, laraveltest.Env(map[string]string{
		"APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "DATABASE_URL": dsn, "SESSION_DRIVER": "memory",
	}))
}

func orderSQL(t *testing.T, ctx context.Context, sql string) {
	t.Helper()
	if _, err := db.Exec(ctx, sql); err != nil {
		t.Fatal(err)
	}
}

func sellerName(id int) string { return fmt.Sprintf("Seller %04d", id) }

// Each organization has all four statuses. Twelve paid orders share a timestamp
// within an organization, including the two sides of the deep page boundary.
func seedOrders(t *testing.T, ctx context.Context, n int) []profileOrder {
	t.Helper()
	orderSQL(t, ctx, "CREATE TABLE profile_sellers (id INTEGER PRIMARY KEY, name VARCHAR(64) NOT NULL)")
	orderSQL(t, ctx, `CREATE TABLE profile_orders (id INTEGER PRIMARY KEY, organization_id INTEGER NOT NULL,
		status VARCHAR(16) NOT NULL, placed INTEGER NOT NULL, seller_id INTEGER NOT NULL, note VARCHAR(128) NOT NULL)`)
	sellers := make([]db.Values, 4*251)
	for i := range sellers {
		sellers[i] = db.Values{"id": i + 1, "name": sellerName(i + 1)}
	}
	if err := db.Table("profile_sellers").Insert(ctx, sellers...); err != nil {
		t.Fatal(err)
	}
	statuses := [...]string{"paid", "new", "shipped", "cancelled"}
	paid := make([]profileOrder, 0, n/16)
	batch := make([]db.Values, 0, 500)
	for i := range n {
		note := "desk chair"
		if i%13 == 0 {
			note = "desk lamp"
		}
		o := profileOrder{
			ID: i + 1, OrganizationID: i%4 + 1, Status: statuses[i/4%4],
			Placed: 1700000000 + i/192, SellerID: (i/4*37%251)*4 + i%4 + 1, Note: note,
		}
		batch = append(batch, db.Values{
			"id": o.ID, "organization_id": o.OrganizationID,
			"status": o.Status, "placed": o.Placed, "seller_id": o.SellerID, "note": note,
		})
		if o.OrganizationID == 1 && o.Status == "paid" {
			paid = append(paid, o)
		}
		if len(batch) == cap(batch) || i == n-1 {
			if err := db.Table("profile_orders").Insert(ctx, batch...); err != nil {
				t.Fatal(err)
			}
			batch = batch[:0]
		}
	}
	slices.SortFunc(paid, func(a, b profileOrder) int {
		return cmp.Or(cmp.Compare(b.Placed, a.Placed), cmp.Compare(a.ID, b.ID))
	})
	return paid
}

type orderCase struct {
	name, path string
	want       []profileOrder
	total      int
	extra      []any
}

func orderCases(orders []profileOrder, offset int) []orderCase {
	const query = "?filter.status=paid&sort=-placed"
	const first = "/admin/counted" + query
	deep := "&page=" + strconv.Itoa(1+offset/orderPageSize)
	prev := orders[offset-1]
	cursor := pagination.Cursor{Values: map[string]any{
		"profile_orders.placed": prev.Placed, "profile_orders.id": prev.ID,
	}}.String()
	related := slices.DeleteFunc(slices.Clone(orders), func(o profileOrder) bool { return o.SellerID != 1 })
	search := slices.DeleteFunc(slices.Clone(orders), func(o profileOrder) bool { return o.Note != "desk lamp" })
	return []orderCase{
		{"first", first, orders, len(orders), nil},
		{"deep", first + deep, orders[offset:], len(orders), nil},
		{"simple", "/admin/simple" + query + deep, orders[offset:], 0, nil},
		{
			"cursor", "/admin/cursor" + query + "&cursor=" + url.QueryEscape(cursor), orders[offset:], 0,
			[]any{prev.Placed, prev.Placed, prev.Placed, prev.ID},
		},
		{"seller", first + "&filter.seller.name=Seller+0001", related, len(related), []any{sellerName(1)}},
		{"search", first + "&filter.search=lamp", search, len(search), []any{"%lamp%"}},
	}
}

func (c orderCase) verify(t *testing.T, res *webtest.Response, queries []db.ExecutedQuery) {
	t.Helper()
	res.AssertOK()
	statements := 2 // page and one eager load
	if c.total != 0 {
		res.AssertProp("total", c.total)
		statements++
	}
	if len(queries) != statements {
		t.Fatalf("%s ran %d queries, want %d", c.name, len(queries), statements)
	}
	rows := res.Prop[[]struct {
		Values map[string]string `json:"values"`
	}]("rows")
	if len(rows) != min(orderPageSize, len(c.want)) || len(rows) == 0 {
		t.Fatalf("%s returned %d rows", c.name, len(rows))
	}
	for i, row := range rows {
		want := c.want[i]
		if row.Values["id"] != strconv.Itoa(want.ID) || row.Values["seller.name"] != sellerName(want.SellerID) {
			t.Fatalf("%s row %d got %v, expected %+v", c.name, i, row.Values, want)
		}
	}
}

type orderSample struct {
	WallNS    int64  `json:"wallNs"`
	SQLNS     int64  `json:"sqlNs"`
	Allocated uint64 `json:"allocatedBytes"`
	Queries   int    `json:"queries"`
}

func (c orderCase) measure(t *testing.T, app *laraveltest.Client, queries *[]db.ExecutedQuery) orderSample {
	t.Helper()
	*queries = (*queries)[:0]
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	res := app.Get(c.path)
	wall := time.Since(start)
	runtime.ReadMemStats(&after)
	c.verify(t, res, *queries)
	sample := orderSample{WallNS: wall.Nanoseconds(), Allocated: after.TotalAlloc - before.TotalAlloc, Queries: len(*queries)}
	for _, q := range *queries {
		sample.SQLNS += q.Duration.Nanoseconds()
	}
	return sample
}

// Normal tests check the same page boundaries and SQL replays on a short SQLite fixture.
// make profile-orders provisions two isolated servers for timing and executed plans.
func TestOrderListProfile(t *testing.T) {
	dsn := os.Getenv("FLINT_PROFILE_ORDERS_URL")
	count, offset, samples := 4096, 150, 1
	if dsn != "" {
		n, err := strconv.Atoi(os.Getenv("FLINT_PROFILE_SAMPLES"))
		if err != nil || n < 1 {
			t.Fatal("missing positive FLINT_PROFILE_SAMPLES")
		}
		count, offset, samples = 100_000, 5000, n
	}
	var queries []db.ExecutedQuery
	app := orderApp(t, dsn, func(_ context.Context, q db.ExecutedQuery) {
		queries = append(queries, q)
	})
	ctx := app.Context()
	orders := seedOrders(t, ctx, count)
	if len(orders) != count/16 || orders[offset-1].Placed != orders[offset].Placed {
		t.Fatal("expected a tie across the deep page boundary")
	}
	cases := orderCases(orders, offset)
	for _, stage := range []string{"primary", "composite"} {
		if stage == "composite" {
			orderSQL(t, ctx, orderIndex)
		}
		if db.From(ctx).Dialect() == db.MySQL {
			orderSQL(t, ctx, "ANALYZE TABLE profile_orders, profile_sellers")
		} else {
			orderSQL(t, ctx, "ANALYZE profile_orders")
			orderSQL(t, ctx, "ANALYZE profile_sellers")
		}
		status := "[WARN]"
		if stage == "composite" {
			status = "[OK]"
		}
		app.Command("flint:doctor --index-prefix=profile_orders:organization_id,status,placed,id").
			AssertSuccessful().AssertOutputContains(status + " database.index-prefix")
		for _, c := range cases {
			c.measure(t, app, &queries)
			plans := c.plans(t, ctx, queries)
			if dsn == "" {
				continue
			}
			for range 2 {
				c.measure(t, app, &queries)
			}
			rows := make([]orderSample, samples)
			for i := range rows {
				rows[i] = c.measure(t, app, &queries)
			}
			data, err := json.Marshal(map[string]any{"series": stage + "/" + c.name, "samples": rows, "plans": plans})
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("FLINT_ORDERS %s", data)
		}
	}
}

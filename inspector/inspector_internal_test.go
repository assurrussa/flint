package inspector

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/web"
)

func TestPolicyModes(t *testing.T) {
	scope := Scope{Page: "/orders", Resource: "orders", Table: "main"}
	debug := Settings{Mode: Debug}
	for _, tc := range []struct {
		dev, explicit, grant bool
		maximum, want        Mode
	}{
		{true, false, false, Debug, Debug},
		{true, false, false, Off, Off},
		{false, false, false, Debug, Off},
		{false, false, true, Debug, Off},
		{false, true, false, Debug, Detailed},
		{false, true, true, Debug, Debug},
		{false, true, true, Detailed, Detailed},
		{false, true, true, Basic, Basic},
		{true, true, true, Mode(99), Off},
	} {
		cfg := Config{
			Enabled: true, Development: tc.dev,
			Authorize: func(*web.Request, Scope) Access { return Access{tc.maximum, tc.grant} },
		}
		if tc.explicit {
			cfg.Resources = map[string]Settings{"orders": debug}
		}
		i := New(cfg)
		var got Mode
		if i != nil {
			got = i.settings(nil, scope).Mode
		}
		if got != tc.want {
			t.Errorf("case %+v: mode %d", tc, got)
		}
	}
	cfg := Config{
		Enabled: true, Default: &debug, Resources: map[string]Settings{"orders": {Mode: Basic}},
		Pages:     map[string]Settings{"/orders": debug},
		Tables:    map[Table]Settings{{"/orders", "main"}: {Mode: Off}},
		Authorize: func(*web.Request, Scope) Access { return Access{Debug, true} },
	}
	i := New(cfg)
	delete(cfg.Tables, Table{"/orders", "main"})
	if i.settings(nil, scope).Mode != Off {
		t.Error("explicit table opt-out lost")
	}
	scope.Table = "other"
	if i.settings(nil, scope).Mode != Debug {
		t.Error("page should override resource")
	}
	scope.Page = "/detail"
	if i.settings(nil, scope).Mode != Basic {
		t.Error("resource should override default")
	}
	scope.Resource = ""
	if i.settings(nil, scope).Mode != Detailed {
		t.Error("global production debug exposed text")
	}
	cfg.Enabled = false
	options := laravel.Options{QueryListener: func(context.Context, db.ExecutedQuery) {}}
	before := reflect.ValueOf(options.QueryListener).Pointer()
	off := New(cfg)
	off.Install(&options)
	if off != nil || reflect.ValueOf(options.QueryListener).Pointer() != before {
		t.Fatal("disabled installer modified application")
	}
}

func TestQueryShapes(t *testing.T) {
	cases := []struct {
		sql, want string
		counted   bool
	}{
		{
			`select count(*) as "secret" from "orders" where "secret" = 'select ''secret'' here'`,
			"SELECT COUNT(*) AS _ FROM _ WHERE _ = ?", true,
		},
		{`SELECT secret, 81295 FROM secret WHERE token = $1 LIMIT 25`, "SELECT _, ? FROM _ WHERE _ = ? LIMIT ?", false},
		{"SELECT * FROM \x60secret\x60 WHERE name IN (?, ?)", "SELECT * FROM _ WHERE _ IN (?, ?)", false},
		{`SELECT "COUNT" FROM "orders" WHERE title='COUNT(*)'`, "SELECT _ FROM _ WHERE _ = ?", false},
		{"SELECT count(*) FROM secret /* secret */", "", true},
		{"SELECT $$private$$", "", false},
		{"SELECT 'secret", "", false},
		{"SELECT a -- secret", "", false},
		{"DELETE FROM secret", "", false},
		{"SELECT 1; SELECT 2", "", false},
		{"SELECT " + strings.Repeat("x", 8193), "", false},
	}
	for _, c := range cases {
		got, counted := shape(c.sql, true)
		if got != c.want || counted != c.counted {
			t.Errorf("got %q/%t; want %q/%t", got, counted, c.want, c.counted)
		}
		if text, _ := shape(c.sql, false); text != "" {
			t.Fatal("metrics-only scan emitted SQL")
		}
	}
}

func TestNestedOptOutCannotLeakToParent(t *testing.T) {
	i := New(Config{
		Enabled: true, Development: true, Tables: map[Table]Settings{{"/orders", "hidden"}: {Mode: Off}},
		Authorize: func(*web.Request, Scope) Access { return Access{Max: Debug} },
	})
	var options laravel.Options
	i.Install(&options)
	v := &visit{owner: i, start: time.Now(), scope: Scope{Page: "/orders"}}
	ctx := context.WithValue(t.Context(), pageKey{}, v)
	selected := i.ForTable(ctx, "orders")
	options.QueryListener(i.ForTable(selected, "hidden"), db.ExecutedQuery{SQL: "select count(*) from hidden"})
	if v.report().Tables[0].SQL != nil {
		t.Fatal("a denied nested query was captured under its parent")
	}
}

func TestConcurrentSelectionsRemainLocal(t *testing.T) {
	i := New(Config{Enabled: true, Development: true, Authorize: func(*web.Request, Scope) Access { return Access{Max: Debug} }})
	var options laravel.Options
	i.Install(&options)
	var wg sync.WaitGroup
	for user := range 16 {
		wg.Go(func() {
			visit := &visit{owner: i, start: time.Now(), scope: Scope{Page: "/orders"}}
			ctx := context.WithValue(t.Context(), pageKey{}, visit)
			selected := i.ForTable(ctx, fmt.Sprintf("grid-%d", user))
			options.QueryListener(ctx, db.ExecutedQuery{SQL: "select count(*) from unobserved"})
			for range user + 1 {
				options.QueryListener(selected, db.ExecutedQuery{
					SQL: "select * from private", Dialect: db.MySQL, Duration: 101 * time.Millisecond,
				})
			}
			report := visit.report()
			s := report.Tables[0].SQL
			if s.Count != user+1 || s.Counted || !s.Queries[0].Slow || s.Dialect != "mysql" || s.Elapsed != float64(user+1)*101 {
				t.Errorf("user %d got %+v", user, s)
			}
		})
	}
	wg.Wait()
}

func BenchmarkListener(b *testing.B) {
	for _, name := range []string{"baseline", "off", "exception", "detailed", "debug"} {
		b.Run(name, func(b *testing.B) {
			cfg := Config{
				Enabled: name != "off", Resources: map[string]Settings{"orders": {Mode: Detailed}},
				Authorize: func(*web.Request, Scope) Access { return Access{Max: Debug} },
			}
			app := laravel.Options{QueryListener: func(context.Context, db.ExecutedQuery) {}}
			ctx := b.Context()
			i := New(cfg)
			if name != "baseline" {
				i.Install(&app)
			}
			var s *selection
			if name == "detailed" || name == "debug" {
				mode := Detailed
				if name == "debug" {
					mode = Debug
				}
				s = &selection{owner: i, settings: Settings{Mode: mode}}
				ctx = context.WithValue(ctx, tableKey{}, s)
			}
			q := db.ExecutedQuery{SQL: `SELECT * FROM "orders" WHERE "id" = $1 LIMIT 25`, Duration: time.Millisecond, Dialect: db.Postgres}
			b.ReportAllocs()
			for b.Loop() {
				if s != nil {
					s.info.SQL = nil
				}
				app.QueryListener(ctx, q)
			}
		})
	}
}

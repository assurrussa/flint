package e2etest_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	flintaccess "github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/ext"
	"github.com/assurrussa/flint/mcp"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func developerModel(key, component string) flint.Registration {
	name := fields.Text("name", "Name")
	name.Component = component
	return flint.Model(flint.Resource[accessFixtureRecord]{
		Key: key, Title: key, Fields: []flint.Field{name},

		Scope: func(context.Context, *model.Builder[accessFixtureRecord]) *model.Builder[accessFixtureRecord] {
			panic("unexpected read scope")
		},
		Authorize: func(context.Context, resource.Operation, *accessFixtureRecord) error {
			panic("unexpected record policy")
		},
	},
	)
}

func developerApp(t *testing.T, panel *flint.Panel) context.Context {
	t.Helper()
	opts := appearanceAppOptions(t, panel, "dev_")
	opts.QueryListener = func(context.Context, db.ExecutedQuery) { t.Error("developer metadata issued SQL") }
	return laraveltest.New(t, opts, laraveltest.Env(map[string]string{"APP_ENV": "local"})).Context()
}

func developerModule(a *mcp.DeveloperAccess, keys ...string) flint.Module {
	return mcp.DeveloperModule(mcp.DeveloperConfig{
		Resources: keys, ClientContract: true,
		Authorize: func(context.Context, string) (mcp.DeveloperAccess, error) { return *a, nil },
	}, testMCPPackage{})
}

func TestDeveloperMCPRegistration(t *testing.T) {
	t.Parallel()
	verify := func(context.Context, string) (mcp.DeveloperAccess, error) { return mcp.DeveloperAccess{}, nil }
	crud := flint.CRUD(developerModel("books", ""))
	for _, tc := range []struct {
		cfg  mcp.DeveloperConfig
		want string
	}{
		{mcp.DeveloperConfig{ClientContract: true}, "an authorizer"},
		{mcp.DeveloperConfig{Authorize: verify}, "at least one capability"},
		{mcp.DeveloperConfig{Authorize: verify, Resources: []string{"unknown"}}, "unknown or duplicate"},
		{mcp.DeveloperConfig{Authorize: verify, Resources: []string{"books", "books"}}, "unknown or duplicate"},
		{mcp.DeveloperConfig{Authorize: verify, ClientContract: true}, "APP_ENV=local"},
	} {
		m := mcp.DeveloperModule(tc.cfg, testMCPPackage{})
		assertStartupError(t, flint.New(panelConfig(), crud, m), tc.want)
	}
	noDeveloper := flint.New(panelConfig(), crud)
	if _, err := ext.MCP(noDeveloper).OpenDeveloper(
		developerApp(t, noDeveloper), "key",
	); !errors.Is(err, flint.ErrOperationUnavailable) {
		t.Fatalf("disabled: %v", err)
	}
}

func TestDeveloperMCPCustomBundle(t *testing.T) {
	for _, client := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(client), func(t *testing.T) {
			checkDeveloperCustomBundle(t, client)
		})
	}
}

func checkDeveloperCustomBundle(t *testing.T, client flint.Client) {
	t.Helper()
	cfg := panelConfig()
	cfg.Client = client
	manifest := fmt.Sprintf(`{"client":%q,"contract":9,"htmlEditor":true,
		"components":["book.field","tag.field","private.control"],
		"pages":["Flint/Root","Flint/Error","Flint/Resources/Index","Flint/Resources/Form","Secret/Page"],
		"slots":["flint.search","flint.resource.books.detail","flint.resource.tags.detail","private.slot"]}`, client)
	cfg.ClientFS = fstest.MapFS{
		"app.js": {Data: []byte("// test")}, "style.css": {Data: []byte("/* test */")},
		"flint-manifest.json": {Data: []byte(manifest)},
	}
	access := mcp.DeveloperAccess{Subject: "dev", Resources: []string{"books", "hidden"}, ClientContract: true}
	keys := []string{"tags", "books"}
	module := developerModule(&access, keys...)
	keys[1] = "hidden"
	panel := flint.New(cfg, module, flint.CRUD(
		developerModel("books", "book.field"), developerModel("tags", "tag.field"), developerModel("hidden", "private.control")))
	ctx := developerApp(t, panel)
	s, err := ext.MCP(panel).OpenDeveloper(ctx, "key")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"tags", "hidden", "unknown"} {
		if _, err = s.Describe(ctx, key); !errors.Is(err, resource.ErrNotFound) {
			t.Fatalf("%s: %v", key, err)
		}
	}
	for range 2 {
		c, e := s.ClientContract(ctx)
		if e != nil || c.Client != client || !slices.Equal(c.FieldComponents, []string{"book.field"}) ||
			!slices.Equal(c.SlotComponents, []string{"flint.resource.books.detail", "flint.search"}) ||
			len(c.Pages) != 4 || slices.Contains(c.Pages, "Secret/Page") || !c.HTMLEditor {
			t.Fatalf("client %v: %v", c, e)
		}
		c.Pages[0], c.SlotComponents[0], c.FieldComponents[0] = "Secret/Page", "private.slot", "private.control"
		d, e := s.Describe(ctx, "books")
		if e != nil || len(d.Fields) != 1 || d.Fields[0].Component != "book.field" {
			t.Fatalf("description %v: %v", d, e)
		}
		d.Fields[0].Component = "private.control"
		items, e := s.Catalog(ctx)
		if e != nil || len(items) != 1 || items[0].Key != "books" {
			t.Fatalf("catalog %v: %v", items, e)
		}
		items[0].Key = "hidden"
	}
	access.Resources = nil
	c, err := s.ClientContract(ctx)
	if err != nil || len(c.FieldComponents) != 0 || !slices.Equal(c.SlotComponents, []string{"flint.search"}) {
		t.Fatalf("resource extensions after revocation: %v %v", c, err)
	}
	access.Resources = []string{"books"}
	access.ClientContract = false
	if _, err = s.ClientContract(ctx); !errors.Is(err, resource.ErrNotFound) {
		t.Fatal(err)
	}
	d, err := s.Describe(ctx, "books")
	if err != nil || len(d.FieldComponents()) != 0 {
		t.Fatalf("components disclosed without permission: %v %v", d, err)
	}
	access.Resources = []string{"tags", "books", "tags"}
	items, err := s.Catalog(ctx)
	if err != nil || len(items) != 2 || items[0].Key != "books" || items[1].Key != "tags" {
		t.Fatal(items, err)
	}
}

func TestDeveloperMCPIsolatedPanels(t *testing.T) {
	t.Parallel()
	access := mcp.DeveloperAccess{Subject: "dev", Resources: []string{"one", "two"}, ClientContract: true}
	makePanel := func(key string, client flint.Client) *flint.Panel {
		cfg := panelConfig()
		cfg.Client, cfg.ClientFS = client, nil
		return flint.New(cfg, flint.CRUD(developerModel(key, "")), developerModule(&access, key))
	}
	first, second := makePanel("one", flint.React), makePanel("two", flint.Vue)
	a, b := developerApp(t, first), developerApp(t, second)
	s, err := ext.MCP(first).OpenDeveloper(a, "key")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ext.MCP(first).OpenDeveloper(b, "key"); !errors.Is(err, flint.ErrPanelNotRegistered) {
		t.Fatal(err)
	}
	if _, err = s.Catalog(b); !errors.Is(err, flint.ErrPanelNotRegistered) {
		t.Fatal(err)
	}
	if _, err = s.Describe(a, "two"); !errors.Is(err, resource.ErrNotFound) {
		t.Fatal(err)
	}
	other, err := ext.MCP(second).OpenDeveloper(b, "key")
	if err != nil {
		t.Fatal(err)
	}
	contract, err := other.ClientContract(b)
	if err != nil || contract.Client != flint.Vue || contract.Contract != 9 {
		t.Fatal(contract, err)
	}
	items, err := other.Catalog(b)
	if err != nil || len(items) != 1 || items[0].Key != "two" {
		t.Fatal(items, err)
	}
	_ = developerApp(t, first)
	if _, err = s.Catalog(a); !errors.Is(err, flint.ErrPanelNotRegistered) {
		t.Fatalf("stale session: %v", err)
	}
}

func TestDeveloperMCPRechecksGrant(t *testing.T) {
	t.Parallel()
	access := mcp.DeveloperAccess{Subject: "dev"}
	var failure error
	var count, shrinkAt int
	module := mcp.DeveloperModule(mcp.DeveloperConfig{
		Resources: []string{"books"}, ClientContract: true,
		Authorize: func(_ context.Context, token string) (mcp.DeveloperAccess, error) {
			if token != "key" {
				t.Error("invalid token reached verifier")
			}
			count++
			if count == shrinkAt {
				access.Resources = nil
			}
			return access, failure
		},
	}, testMCPPackage{})
	panel := flint.New(panelConfig(), module, flint.CRUD(developerModel("books", "")))
	ctx := developerApp(t, panel)
	for _, token := range []string{"", "flint_mcp_personal", "key"} {
		if _, err := ext.MCP(panel).OpenDeveloper(ctx, token); err == nil {
			t.Fatalf("empty grant accepted for %q", token)
		}
	}
	access.Resources = []string{"books"}
	s, err := ext.MCP(panel).OpenDeveloper(ctx, "key")
	if err != nil {
		t.Fatal(err)
	}
	shrinkAt = count + 2
	d, err := s.Describe(ctx, "books")
	if !errors.Is(err, resource.ErrNotFound) || d.Key != "" {
		t.Fatalf("grant shrank during projection: %v %v", d, err)
	}
	access.ClientContract = true
	caps, err := s.Capabilities(ctx)
	if err != nil || caps.Resources || !caps.ClientContract {
		t.Fatal(caps, err)
	}
	failure = errors.New("secret diagnostic")
	if _, err = s.ClientContract(ctx); !errors.Is(err, flintaccess.ErrUnavailable) || strings.Contains(err.Error(), "secret") {
		t.Fatal(err)
	}
	failure = nil
	access.Subject = "switched"
	if _, err = s.ClientContract(ctx); !errors.Is(err, flint.ErrUnauthenticated) {
		t.Fatal(err)
	}
	access.Subject = "dev"
	select {
	case <-s.Done():
	default:
		t.Fatal("subject change did not end session")
	}
	if _, err = s.ClientContract(ctx); !errors.Is(err, flint.ErrUnauthenticated) {
		t.Fatal(err)
	}
}

func TestDeveloperMCPRevocationDuringConcurrentCall(t *testing.T) {
	t.Parallel()
	checking, resume := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	cfg := mcp.DeveloperConfig{
		Resources: []string{"books"},
		Authorize: func(ctx context.Context, _ string) (mcp.DeveloperAccess, error) {
			switch calls.Add(1) {
			case 3: // Capture a successful final check, but hold its reply until revocation.
				close(checking)
				select {
				case <-ctx.Done():
					return mcp.DeveloperAccess{}, ctx.Err()
				case <-resume:
				}
			case 4:
				return mcp.DeveloperAccess{}, flint.ErrUnauthenticated
			}
			return mcp.DeveloperAccess{Subject: "dev", Resources: []string{"books"}}, nil
		},
	}
	panel := flint.New(panelConfig(), mcp.DeveloperModule(cfg, testMCPPackage{}),
		flint.CRUD(developerModel("books", "")))
	ctx := developerApp(t, panel)
	s, err := ext.MCP(panel).OpenDeveloper(ctx, "key")
	if err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() {
		d, problem := s.Describe(ctx, "books")
		if d.Key != "" {
			problem = errors.New("revoked session disclosed a resource")
		}
		result <- problem
	}()
	select {
	case <-checking:
	case err = <-result:
		t.Fatalf("missing final access check: %v", err)
	}
	_, err = s.Capabilities(ctx)
	close(resume)
	if problem := <-result; !errors.Is(problem, flint.ErrUnauthenticated) || !errors.Is(err, flint.ErrUnauthenticated) {
		t.Fatalf("concurrent revocation: %v, %v", problem, err)
	}
}

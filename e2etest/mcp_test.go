package e2etest_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	flintaccess "github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/ext"
	"github.com/assurrussa/flint/mcp"
	"github.com/assurrussa/flint/resource"
)

const (
	mcpPath       = "/panel/settings/mcp-keys"
	mcpPassword   = "bootstrap-operator-test-password"
	mcpStaffEmail = "operator@example.test"
)

type testMCPPackage struct{}

func (testMCPPackage) Register(*laravel.Registrar) error { return nil }

func TestMCPStartupContracts(t *testing.T) {
	spec := mcp.Resource{Key: exportKey, List: []string{"id"}}
	module := mcp.Module(mcp.Config{}, testMCPPackage{}, spec)
	access := flintaccess.Module(flintaccess.Config{Headless: true})
	assertStartupError(t, flint.New(flint.Config{}, access, flint.Settings(), module), "MCP requires independent authentication")
	assertStartupError(t, flint.New(flint.Config{}, adminauth.Module(), flint.Settings(), module), "built-in Access")
	assertStartupError(t, flint.New(flint.Config{}, adminauth.Module(), access, flint.Settings(), module),
		"unknown or duplicate MCP resource")
	def, opts := reportDefinition(1024, nil, nil)
	crud := flint.CRUD(flint.Model(withOptions(def, opts)))
	twice := mcp.Module(mcp.Config{}, testMCPPackage{}, spec, spec)
	assertStartupError(t, flint.New(flint.Config{}, adminauth.Module(), access, flint.Settings(), crud, twice),
		"unknown or duplicate MCP resource")
}

type mcpPartition struct {
	remote      *mcp.RemoteConfig
	current     string
	beforeRow   func()
	beforeGrant func()
	detach      bool
	listErr     error
	listPolicy  flintaccess.BusinessPolicy
	section     *mcp.Section
}

func (s *mcpPartition) Current(context.Context, flint.Principal) (string, error) {
	if hook := s.beforeGrant; hook != nil {
		s.beforeGrant = nil
		hook()
	}
	return s.current, nil
}

func (s *mcpPartition) Restore(ctx context.Context, _ flint.Principal, _ string) (context.Context, error) {
	if s.detach {
		return context.WithoutCancel(ctx), nil
	}
	return ctx, nil
}

func testMCPPanel(scope *mcpPartition, spec mcp.Resource, security adminauth.SecurityConfig) *flint.Panel {
	def, opts := reportDefinition(1024, func() {
		if hook := scope.beforeRow; hook != nil {
			scope.beforeRow = nil
			hook()
		}
	}, nil)
	opts.Export = nil
	opts.Authorize = func(ctx context.Context, op resource.Operation, _ *historyProduct) error {
		if op != resource.List {
			return errors.New("unexpected mutation policy")
		}
		return flint.From(ctx).Access().Check(ctx, "reports.related")
	}
	extra := def
	extra.Key = "private-reports"
	extraOpts := opts
	primary := opts.Authorize
	opts.Authorize = func(ctx context.Context, op resource.Operation, row *historyProduct) error {
		if scope.listErr != nil {
			return scope.listErr
		}
		return primary(ctx, op, row)
	}
	module := mcp.Module(mcp.Config{Scope: scope}, testMCPPackage{}, spec,
		mcp.Resource{Key: extra.Key, Detail: []string{"id"}})
	if scope.section != nil {
		module = mcp.Module(mcp.Config{Scope: scope}.WithSection("custom", *scope.section),
			testMCPPackage{}, mcp.Resource{Key: "custom", List: []string{"title"}, Detail: []string{"title"}})
	}
	if scope.remote != nil {
		module = mcp.RemoteModule(mcp.Config{Scope: scope}, *scope.remote, testMCPPackage{}, spec,
			mcp.Resource{Key: extra.Key, Detail: []string{"id"}})
	}
	// Even an unconditional business rule must not substitute for mcp.use.
	policies := &flintaccess.Policies{ByPermission: map[string]flintaccess.BusinessPolicy{
		mcp.Use: func(context.Context, flintaccess.Request, flintaccess.SnapshotView) (flintaccess.Decision, error) {
			return flintaccess.Decision{Mode: flintaccess.All, ObservedAt: time.Now()}, nil
		},
	}}
	if scope.listPolicy != nil {
		policies.ByPermission[flint.ResourcePermission(exportKey, resource.List)] = scope.listPolicy
	}
	return flint.New(flint.Config{BasePath: "/panel"},
		adminauth.Module(adminauth.Config{Security: security}),
		flintaccess.Module(flintaccess.Config{Headless: true, Permissions: []string{"reports.related", "ai.use"}, Policies: policies}),
		flint.Dashboard(), flint.Settings(),
		flint.CRUD(flint.Model(withOptions(def, opts)), flint.Model(withOptions(extra, extraOpts))), module)
}

type mcpFixture struct {
	p             *flint.Panel
	app           *laraveltest.Client
	member, owner flint.Principal
	cookie        *http.Cookie
	scope         *mcpPartition
}

func (f mcpFixture) change(t *testing.T, change flintaccess.Change) {
	t.Helper()
	ctx := flint.WithPrincipal(f.app.Context(), f.owner)
	current, err := f.p.Access().Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	change.ExpectedGeneration = current.Generation
	gen, err := f.p.Access().Change(ctx, change)
	if err != nil {
		t.Fatal(err)
	}
	waitAccessGeneration(t, f.p, gen)
}

func (f mcpFixture) permissions(t *testing.T, permissions ...string) {
	t.Helper()
	f.change(t, flintaccess.Change{Operation: flintaccess.PutRole, Role: flintaccess.Role{
		ID: "mcp", Name: "MCP", Permissions: permissions,
	}})
}

func mcpSetup(t *testing.T, dsn string, driver db.Driver) (mcpFixture, laravel.Options) {
	t.Helper()
	return setupMCPTransports(t, dsn, driver, nil)
}

func setupMCPTransports(t *testing.T, dsn string, driver db.Driver, remote *mcp.RemoteConfig) (mcpFixture, laravel.Options) {
	t.Helper()
	return setupMCPFixture(t, dsn, driver, &mcpPartition{current: "north", remote: remote})
}

func setupMCPFixture(t *testing.T, dsn string, driver db.Driver, scope *mcpPartition) (mcpFixture, laravel.Options) {
	t.Helper()
	p := testMCPPanel(scope, mcp.Resource{
		Key: exportKey, List: []string{"id", "name"}, Detail: []string{"id", "price"}, Filters: []string{"name"},
	}, adminauth.SecurityConfig{})
	opts := appearanceAppOptions(t, p, bootstrapGuardPrefix)
	if dsn != "" {
		opts.Drivers = []db.Driver{driver}
		opts.Env = opts.Env.With(map[string]string{"DATABASE_URL": dsn})
	}
	opts.Env = opts.Env.With(map[string]string{"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4"})
	app := laraveltest.New(t, opts)
	app.Command("migrate --force").AssertSuccessful()
	seedReports(t, app.Context())
	f := mcpFixture{
		p: p, app: app, scope: scope, owner: bootstrapAdmin(t, app, recoveryEmail),
		member: bootstrapAdmin(t, app, mcpStaffEmail),
	}
	startInvitationTestAccess(t, app.Context(), p)
	f.change(t, flintaccess.Change{Operation: flintaccess.AddMember, Principal: f.member})
	f.permissions(t, mcp.Use, "reports.related")
	f.change(t, flintaccess.Change{Operation: flintaccess.AssignRole, Assignment: flintaccess.Assignment{
		Principal: f.member, RoleID: "mcp",
	}})
	f.change(t, flintaccess.Change{Operation: flintaccess.CreateRole, Role: flintaccess.Role{
		ID: "north", Name: "North", Permissions: []string{flint.ResourcePermission(exportKey, resource.List)},
	}})
	f.change(t, flintaccess.Change{Operation: flintaccess.AssignRole, Assignment: flintaccess.Assignment{
		Principal: f.member, RoleID: "north", Scope: flintaccess.ScopeRef{Kind: "team", ID: "north"},
	}})
	f.cookie = signInForInvitation(t, app.Client.WithoutRedirects(), mcpStaffEmail, mcpPassword)
	return f, opts
}

func (f mcpFixture) post(t *testing.T, cookie *http.Cookie, path, body string) *webtest.Response {
	t.Helper()
	return f.app.Client.WithoutRedirects().Do(f.request(t, cookie, path, body))
}

func (f mcpFixture) request(t *testing.T, cookie *http.Cookie, path, body string) *http.Request {
	t.Helper()
	client := f.app.Client.WithoutRedirects()
	settings := mcpPath
	if f.scope.remote != nil && !f.scope.remote.Stdio {
		settings = remotePath
	}
	page := sendAdminCookieRequest(t, client, http.MethodGet, settings, nil, cookie).AssertOK()
	if strings.Contains(page.Body, "flint_mcp_") {
		t.Fatal("token in settings document")
	}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, recoveryOrigin+path, strings.NewReader(body))
	req.AddCookie(cookie)
	req.Header.Set("X-CSRF-TOKEN", page.Request.Session().Token())
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	return req
}

type issuedMCPKey struct {
	Token string `json:"token"`
	Key   struct {
		ID        string    `json:"id"`
		RevokeURL string    `json:"revokeUrl"`
		ExpiresAt time.Time `json:"expiresAt"`
		CreatedAt time.Time `json:"createdAt"`
	} `json:"key"`
}

func (f mcpFixture) issue(t *testing.T) issuedMCPKey {
	t.Helper()
	body := "{\"name\":\"Client\",\"resources\":[\"reports\"],\"current\":\"" + mcpPassword + "\"}"
	resp := f.post(t, f.cookie, mcpPath, body).AssertOK()
	var result issuedMCPKey
	if json.Unmarshal([]byte(resp.Body), &result) != nil || result.Token == "" || result.Key.ID == "" ||
		result.Key.ExpiresAt.Sub(result.Key.CreatedAt) != 30*24*time.Hour {
		t.Fatal("invalid key response")
	}
	stored, err := db.Table("guard_mcp_keys").WhereEq("id", result.Key.ID).First[struct{ Digest, GrantJSON string }](f.app.Context())
	if err != nil || len(stored.Digest) != 64 || strings.Contains(stored.Digest+stored.GrantJSON, result.Token) {
		t.Fatal("key storage is invalid", err)
	}
	return result
}

func TestMCPAccess(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, env string
		driver    db.Driver
	}{
		{"sqlite", "", nil},
		{"postgres", "FLINT_TEST_MCP_POSTGRES_URL", postgres.Driver},
		{"mysql", "FLINT_TEST_MCP_MYSQL_URL", mysql.Driver},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dsn := os.Getenv(tc.env)
			if tc.env != "" && dsn == "" {
				t.Skip("provide an isolated database: " + tc.env)
			}
			f, _ := mcpSetup(t, dsn, tc.driver)
			checkMCPAccess(t, f)
		})
	}
}

func checkMCPAccess(t *testing.T, f mcpFixture) {
	t.Helper()
	ctx := f.app.Context()
	f.post(t, f.cookie, mcpPath, `{"name":"Client","resources":["reports"],"current":"wrong"}`).AssertStatus(422)
	f.post(t, f.cookie, mcpPath, `{"name":"Client","resources":["private-reports"],"current":"wrong"}`).AssertStatus(403)
	first := f.issue(t)
	second := f.issue(t)
	for _, token := range []string{"", first.Token[:43] + second.Token[43:]} {
		if _, err := ext.MCP(f.p).Open(ctx, token); !errors.Is(err, flint.ErrUnauthenticated) {
			t.Fatal("accepted forged key", err)
		}
	}
	r, err := ext.MCP(f.p).Open(ctx, first.Token)
	if err != nil {
		t.Fatal(err)
	}
	if create, update := r.ProposalTools(); create || update {
		t.Fatal("read-only key gained proposal tools")
	}
	if _, err = r.ProposeUpdate(ctx, exportKey, "1", map[string]any{"price": "200"}, "read-only"); err == nil {
		t.Fatal("read-only key prepared a change")
	}
	catalog, err := r.Catalog(ctx)
	if err != nil || len(catalog) != 1 || catalog[0].Key != exportKey {
		t.Fatal("catalogue", err)
	}
	page, err := r.List(ctx, exportKey, resource.Query{})
	if err != nil || len(page.Items) != 2 || page.Items[0]["id"] != "1" || len(page.Items[0]) != 2 {
		t.Fatal("list projection", err)
	}
	if _, err = r.Read(ctx, "private-reports", "1"); !errors.Is(err, resource.ErrNotFound) {
		t.Fatal("unselected resource", err)
	}
	for _, id := range []string{"2", "9"} {
		if _, err = r.Read(ctx, exportKey, id); !errors.Is(err, resource.ErrNotFound) {
			t.Fatal("hidden record", err)
		}
	}
	row, err := r.Read(ctx, exportKey, "1")
	if err != nil || len(row) != 2 || row["price"] != "10" {
		t.Fatal("detail", err)
	}
	f.scope.current = "south"
	if _, err = r.Read(ctx, exportKey, "1"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatal("changed membership", err)
	}
	f.scope.current = "north"
	owner := signInForInvitation(t, f.app.Client.WithoutRedirects(), recoveryEmail, mcpPassword)
	f.post(t, owner, first.Key.RevokeURL, "{}").AssertStatus(404)
	f.scope.beforeRow = func() { f.post(t, f.cookie, first.Key.RevokeURL, "{}").AssertOK() }
	if result, err := r.Read(ctx, exportKey, "1"); err == nil || result != nil {
		t.Fatal("released row after concurrent revocation")
	}
	if _, err = r.Catalog(ctx); !errors.Is(err, flint.ErrUnauthenticated) {
		t.Fatal("revoked key", err)
	}
	checkMCPGrantChanges(t, f, second)
}

func checkMCPGrantChanges(t *testing.T, f mcpFixture, second issuedMCPKey) {
	t.Helper()
	ctx := f.app.Context()
	r, err := ext.MCP(f.p).Open(ctx, second.Token)
	if err != nil {
		t.Fatal(err)
	}
	f.scope.beforeRow = func() { f.permissions(t, mcp.Use) }
	if page, err := r.List(ctx, exportKey, resource.Query{}); err == nil || len(page.Items) > 0 {
		t.Fatal("returned rows after role change")
	}
	if catalog, err := r.Catalog(ctx); err != nil || len(catalog) != 0 {
		t.Fatal("missing nested authorization", err)
	}
	f.permissions(t, "reports.related")
	if _, err = r.Catalog(ctx); err == nil {
		t.Fatal("access survived removal of mcp.use")
	}
	f.post(t, f.cookie, mcpPath, `{"name":"Client","resources":["reports"],"current":"`+mcpPassword+`"}`).AssertStatus(403)
	f.post(t, f.cookie, second.Key.RevokeURL, "{}").AssertOK()
	f.permissions(t, mcp.Use, "reports.related")
	third := f.issue(t)
	r, err = ext.MCP(f.p).Open(ctx, third.Token)
	if err != nil {
		t.Fatal(err)
	}
	f.change(t, flintaccess.Change{Operation: flintaccess.RemoveMember, Principal: f.member})
	if _, err = r.Catalog(ctx); err == nil {
		t.Fatal("access survived membership removal")
	}
}

func TestMCPPersonalRevocationSurvivesPolicyChanges(t *testing.T) {
	f, _ := mcpSetup(t, "", nil)
	key := f.issue(t)
	show := func(status string, canIssue bool) {
		t.Helper()
		page := sendAdminCookieRequest(t, f.app.Client.WithoutRedirects(), http.MethodGet, mcpPath, nil, f.cookie)
		page.AssertOK().AssertInertia("Flint/Settings/MCPKeys").
			AssertProp("mcpKeys.canIssue", canIssue).
			AssertProp("mcpKeys.keys.0.status", status).
			AssertProp("mcpKeys.keys.0.revokeUrl", key.Key.RevokeURL)
	}
	show("active", true)
	f.permissions(t, "reports.related")
	show("suspended", false)
	f.permissions(t, mcp.Use, "reports.related", flint.ResourcePermission("private-reports", resource.List))
	show("active", true)
	f.scope.listErr = flintaccess.ErrDenied
	show("suspended", true)
	f.scope.listErr = errors.New("resource service unavailable")
	show("unavailable", false)
	f.post(t, f.cookie, key.Key.RevokeURL, "{}").AssertOK()
	f.scope.listErr = nil
	if _, err := ext.MCP(f.p).Open(f.app.Context(), key.Token); !errors.Is(err, flint.ErrUnauthenticated) {
		t.Fatal("key recovered after revocation", err)
	}
}

func TestMCPKeyHistory(t *testing.T) {
	f, _ := mcpSetup(t, "", nil)
	key := f.issue(t)
	// A page of newer, revoked keys must not hide a remaining active key.
	for i := range 25 {
		_, err := db.Exec(f.app.Context(), `INSERT INTO guard_mcp_keys
			(id, name, account_id, digest, security_version, verified_mfa, grant_json, created_at, expires_at, revoked_at)
			SELECT ?, name, account_id, digest, security_version, verified_mfa, grant_json, created_at+1, expires_at, created_at
			FROM guard_mcp_keys WHERE id = ?`, fmt.Sprintf("%032x", i+1), key.Key.ID)
		if err != nil {
			t.Fatal(err)
		}
	}
	client := f.app.Client.WithoutRedirects()
	sendAdminCookieRequest(t, client, http.MethodGet, mcpPath, nil, f.cookie).AssertOK().
		AssertInertia("Flint/Settings/MCPKeys").AssertProp("mcpKeys.pageSize", 25).AssertProp("mcpKeys.nextUrl", mcpPath+"?page=2").
		AssertPropMissing("mcpKeys.previousUrl").AssertPropMissing("mcpKeys.keys.25")
	sendAdminCookieRequest(t, client, http.MethodGet, mcpPath+"?page=2", nil, f.cookie).AssertOK().
		AssertInertia("Flint/Settings/MCPKeys").AssertProp("mcpKeys.previousUrl", mcpPath+"?page=1").
		AssertPropMissing("mcpKeys.nextUrl").AssertProp("mcpKeys.keys.0.revokeUrl", key.Key.RevokeURL)
	f.post(t, f.cookie, key.Key.RevokeURL, "{}").AssertOK()
}

func TestMCPPartialCatalogue(t *testing.T) {
	f, _ := mcpSetup(t, "", nil)
	f.permissions(t, mcp.Use, "reports.related", flint.ResourcePermission("private-reports", resource.List))
	body := `{"name":"Both","resources":["reports","private-reports"],"current":"` + mcpPassword + `"}`
	resp := f.post(t, f.cookie, mcpPath, body).AssertOK()
	var issued issuedMCPKey
	if err := json.Unmarshal([]byte(resp.Body), &issued); err != nil {
		t.Fatal(err)
	}
	ctx := f.app.Context()
	r, err := ext.MCP(f.p).Open(ctx, issued.Token)
	if err != nil {
		t.Fatal(err)
	}
	f.scope.listErr = flintaccess.ErrDenied
	catalog, err := r.Catalog(ctx)
	if err != nil || len(catalog) != 1 || catalog[0].Key != "private-reports" {
		t.Fatal("denied resource hid a readable resource", err)
	}
}

func TestMCPGrantCeilingAndWriter(t *testing.T) {
	f, opts := mcpSetup(t, "", nil)
	key := f.issue(t)
	opts.Env = opts.Env.With(map[string]string{
		"DB_READ_HOSTS": "sqlite://" + filepath.Join(t.TempDir(), "empty.sqlite"), "DB_STICKY": "false",
	})
	spec := mcp.Resource{
		Key: exportKey, List: []string{"id", "price"}, Detail: []string{"id", "price", "name"}, Sorts: []string{"price"},
	}
	p := testMCPPanel(f.scope, spec, adminauth.SecurityConfig{})
	opts.Packages = []laravel.Package{p}
	client := laraveltest.New(t, opts)
	ctx := client.Context()
	// A separate CLI application has no access runtime and its replica is empty.
	r, err := ext.MCP(p).Open(ctx, key.Token)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := r.Catalog(ctx)
	if err != nil || len(catalog) != 1 || len(catalog[0].List) != 1 || len(catalog[0].Detail) != 2 ||
		len(catalog[0].Sorts)+len(catalog[0].Filters) != 0 {
		t.Fatal("grant expanded after restart", err)
	}
	page, err := r.List(ctx, exportKey, resource.Query{})
	if err != nil || len(page.Items) != 2 || len(page.Items[0]) != 1 || page.Items[0]["id"] != "1" {
		t.Fatal("list ceiling", err)
	}
	query := resource.Query{Sort: resource.Sort{Key: "price", Direction: resource.Ascending}}
	if _, err = r.List(ctx, exportKey, query); err == nil {
		t.Fatal("new sort silently enabled")
	}
	_, err = db.Exec(f.app.Context(), "UPDATE guard_admin_accounts SET security_version = security_version + 1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.Read(ctx, exportKey, "1"); !errors.Is(err, flint.ErrUnauthenticated) {
		t.Fatal("stale version admitted", err)
	}
}

func TestMCPStricterMFA(t *testing.T) {
	f, opts := mcpSetup(t, "", nil)
	key := f.issue(t)
	p := testMCPPanel(f.scope, mcp.Resource{Key: exportKey, List: []string{"id"}},
		adminauth.SecurityConfig{MFA: adminauth.MFARequired})
	opts.Packages = []laravel.Package{p}
	client := laraveltest.New(t, opts)
	if _, err := ext.MCP(p).Open(client.Context(), key.Token); !errors.Is(err, flint.ErrUnauthenticated) {
		t.Fatal("accepted a password-only key after requiring MFA", err)
	}
}

func (f mcpFixture) startCodeMail(t *testing.T, mailbox accountRecoveryMailbox) func(string) string {
	t.Helper()
	ctx, cancel := context.WithCancel(f.app.Context())
	done := make(chan error, 1)
	go func() { done <- f.p.Auth().RunMail(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Errorf("unexpected mail runner exit: %v", err)
		}
	})
	return func(event string) string {
		t.Helper()
		msg := mailbox.requireEvent(t, event)
		if msg.To != mcpStaffEmail || !msg.Secret {
			t.Fatal("code was not sent privately to the member")
		}
		return strings.TrimSuffix(strings.TrimPrefix(msg.Text, "Your Flint confirmation code is "), ".")
	}
}

func TestMCPKeyWithEmailMFA(t *testing.T) {
	f, opts := mcpSetup(t, "", nil)
	mailbox := make(accountRecoveryMailbox, 8)
	f.p = testMCPPanel(f.scope, mcp.Resource{Key: exportKey, List: []string{"id"}},
		adminauth.SecurityConfig{MFA: adminauth.MFARequired, EmailFactor: true, Mail: mailbox})
	opts.Packages = []laravel.Package{f.p}
	f.app = laraveltest.New(t, opts)
	ctx := f.app.Context()
	startInvitationTestAccess(t, ctx, f.p)
	code := f.startCodeMail(t, mailbox)

	const factor = "/panel/auth/factor"
	client := f.app.Client.WithoutRedirects()
	page := sendAdminCookieRequest(t, client, http.MethodGet, inviteLogin, nil).AssertOK()
	form := url.Values{"email": {mcpStaffEmail}, "password": {mcpPassword}, "_token": {page.Request.Session().Token()}}
	login := sendAdminCookieRequest(t, client, http.MethodPost, inviteLogin, form, flintWireCookie(t, page)).AssertRedirect(factor)
	pending := flintWireCookie(t, login)
	page = sendAdminCookieRequest(t, client, http.MethodGet, factor, nil, pending).AssertOK()
	form = url.Values{"action": {"setup"}, "kind": {"email"}, "_token": {page.Request.Session().Token()}}
	sendAdminCookieRequest(t, client, http.MethodPost, factor, form, pending).AssertRedirect(factor)
	form = url.Values{"action": {"send"}, "_token": {page.Request.Session().Token()}}
	sendAdminCookieRequest(t, client, http.MethodPost, factor, form, pending).AssertRedirect(factor)
	form.Set("action", "confirm")
	form.Set("code", code("factor_code"))
	f.cookie = flintWireCookie(t, sendAdminCookieRequest(t, client, http.MethodPost, factor, form, pending).AssertOK())

	f.post(t, f.cookie, mcpPath+"/code", `{"current":"`+mcpPassword+`"}`).AssertOK()
	issue := func(proof string) *http.Request {
		t.Helper()
		body := `{"name":"Client","resources":["reports"],"current":"` + mcpPassword + `","code":"` + proof + `"}`
		return f.request(t, f.cookie, mcpPath, body)
	}
	proof := code("reauth_code")
	wrong := "000000"
	if proof == wrong {
		wrong = "000001"
	}
	client.Do(issue(wrong)).AssertStatus(http.StatusUnprocessableEntity)
	// Change the catalogue after the grant decision but before taking the
	// locks. A conflict must roll back both the key and the one-time proof.
	request := issue(proof)
	f.scope.beforeGrant = func() {
		f.permissions(t, mcp.Use, "reports.related", flint.ResourcePermission("private-reports", resource.List))
	}
	client.Do(request).AssertStatus(http.StatusConflict)
	if exists, err := db.Table("guard_mcp_keys").Exists(ctx); err != nil || exists {
		t.Fatal("key committed on a stale grant", err)
	}
	response := client.Do(issue(proof)).AssertOK()
	var key issuedMCPKey
	if err := json.Unmarshal([]byte(response.Body), &key); err != nil {
		t.Fatal(err)
	}
	reader, err := ext.MCP(f.p).Open(ctx, key.Token)
	if err != nil {
		t.Fatal(err)
	}
	if page, err := reader.List(ctx, exportKey, resource.Query{}); err != nil || len(page.Items) != 2 {
		t.Fatal("MFA-verified key could not list reports", err)
	}
	client.Do(issue(proof)).AssertStatus(http.StatusUnprocessableEntity)
}

func TestMCPExpiry(t *testing.T) {
	f, _ := mcpSetup(t, "", nil)
	key := f.issue(t)
	reader, err := ext.MCP(f.p).Open(f.app.Context(), key.Token)
	if err != nil {
		t.Fatal(err)
	}
	bounded, cancel := context.WithTimeout(f.app.Context(), 5*time.Second)
	defer cancel()
	f.scope.detach = true
	if _, err = reader.Catalog(bounded); !errors.Is(err, resource.ErrForbidden) {
		t.Fatal("scope detached the deadline", err)
	}
	f.scope.detach = false
	f.scope.beforeRow = func() { f.app.Travel(30 * 24 * time.Hour) }
	if item, err := reader.Read(f.app.Context(), exportKey, "1"); err == nil || item != nil {
		t.Fatal("released a record after expiry")
	}
	if _, err = reader.Catalog(f.app.Context()); !errors.Is(err, flint.ErrUnauthenticated) {
		t.Fatal("expired key admitted", err)
	}
}

func TestMCPModuleContributions(t *testing.T) {
	def, opts := reportDefinition(1024, nil, nil)
	base := mcp.Module(mcp.Config{}, testMCPPackage{}, mcp.Resource{Key: exportKey, List: []string{"id"}})
	build := func(mod flint.Module) *flint.Panel {
		return flint.New(flint.Config{}, adminauth.Module(), flintaccess.Module(flintaccess.Config{Headless: true}),
			flint.Settings(), flint.CRUD(flint.Model(withOptions(def, opts))), mod)
	}
	t.Run("route conflict", func(t *testing.T) {
		mod := base
		mod.Routes = []flint.Route{{Method: http.MethodGet, Path: "/", Handler: testRoute}}
		assertStartupError(t, build(mod), "reserved route")
	})
	t.Run("invalid setting", func(t *testing.T) {
		mod := base
		mod.Settings = []flint.Setting{{ID: "host.setting"}}
		assertStartupError(t, build(mod), "invalid or duplicate setting")
	})
}

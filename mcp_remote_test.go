package flint_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/ext"
	"github.com/assurrussa/flint/resource"
)

const (
	remotePath     = "/panel/settings/mcp-clients"
	remoteResource = "https://inventory.example.test/mcp"
	remoteIssuer   = "https://identity.example.test"
	remoteBody     = `{"clientId":"stock","resources":["reports"],"current":"` + mcpPassword + `"}`
)

func remoteConfig() *flint.MCPRemoteConfig {
	return &flint.MCPRemoteConfig{
		URL: remoteResource, Issuer: remoteIssuer, Stdio: true,
		Clients: []flint.MCPRemoteClient{
			{ID: "stock", Name: "Inventory assistant", Read: []string{exportKey}},
			{ID: "analytics", Name: "Analytics", Read: []string{"private-reports"}},
		},
		ResolveAccount: func(_ context.Context, actor flint.Principal) (string, error) { return "sub-" + actor.Subject, nil },
	}
}

type remoteReceipt struct {
	Grant struct {
		ID        string    `json:"id"`
		RevokeURL string    `json:"revokeUrl"`
		CreatedAt time.Time `json:"createdAt"`
		ExpiresAt time.Time `json:"expiresAt"`
	} `json:"grant"`
	ReplacedID string `json:"replacedId"`
}

func TestRemoteMCPConsent(t *testing.T) {
	mapping := "first-subject"
	cfg := remoteConfig()
	cfg.ResolveAccount = func(context.Context, flint.Principal) (string, error) { return mapping, nil }
	f, _ := setupMCPTransports(t, "", nil, cfg)
	f.permissions(t, flint.MCPUse, flint.MCPRemote, "reports.related")
	_, token := f.remoteIssue(t)
	token.Subject = mapping
	body := f.remoteForm(t)
	mapping = "other-subject"
	f.post(t, f.cookie, remotePath, body).AssertStatus(http.StatusConflict)
	mapping = token.Subject
	f.scope.current = "south"
	f.post(t, f.cookie, remotePath, body).AssertStatus(http.StatusConflict)
	f.scope.current = "north"
	f.scope.listErr = flint.ErrAccessDenied
	f.post(t, f.cookie, remotePath, body).AssertStatus(http.StatusConflict)
	f.scope.listErr = nil
	f.post(t, f.cookie, remotePath, remoteBody).AssertStatus(http.StatusConflict)
	if _, err := ext.MCP(f.p).OpenRemote(f.app.Context(), token); err != nil {
		t.Fatal("failed consent check replaced a valid grant", err)
	}
}

func TestRemoteMCPUpdatedFieldsRequireConsent(t *testing.T) {
	f, opts := setupMCPTransports(t, "", nil, remoteConfig())
	f.permissions(t, flint.MCPUse, flint.MCPRemote, "reports.related")
	stale := f.remoteForm(t)
	panel := testMCPPanel(f.scope, flint.MCPResource{
		Key: exportKey, List: []string{"id", "name", "price"}, Detail: []string{"id", "price"}, Filters: []string{"name"},
	}, flint.AdminSecurityConfig{})
	opts.Packages = []laravel.Package{panel}
	f.app = laraveltest.New(t, opts)
	f.p = panel
	startInvitationTestAccess(t, f.app.Context(), f.p)
	f.cookie = signInForInvitation(t, f.app.Client.WithoutRedirects(), mcpStaffEmail, mcpPassword)
	f.post(t, f.cookie, remotePath, stale).AssertStatus(http.StatusConflict)
	f.remoteIssue(t)
}

func TestRemoteMCPActiveResources(t *testing.T) {
	cfg := remoteConfig()
	cfg.Clients[0].Read = append(cfg.Clients[0].Read, "private-reports")
	f, _ := setupMCPTransports(t, "", nil, cfg)
	f.permissions(t, flint.MCPUse, flint.MCPRemote, "reports.related", flint.ResourcePermission("private-reports", resource.List))
	form := strings.Replace(f.remoteForm(t), `["reports"]`, `["reports","private-reports"]`, 1)
	f.post(t, f.cookie, remotePath, form).AssertOK()
	f.scope.listErr = flint.ErrAccessDenied
	page := sendAdminCookieRequest(t, f.app.Client.WithoutRedirects(), http.MethodGet, remotePath, nil, f.cookie).AssertOK()
	var screen struct {
		Props struct {
			Clients struct {
				Grants []struct {
					Status    string   `json:"status"`
					Resources []string `json:"resources"`
				} `json:"grants"`
			} `json:"mcpClients"`
		} `json:"props"`
	}
	if err := json.Unmarshal([]byte(guestInertiaPayload(t, page.Body)), &screen); err != nil {
		t.Fatal(err)
	}
	grants := screen.Props.Clients.Grants
	if len(grants) != 1 || grants[0].Status != "active" || len(grants[0].Resources) != 1 ||
		grants[0].Resources[0] != "private-reports" {
		t.Fatal("active grant must only show resources that are still readable", grants)
	}
}

func (f mcpFixture) remoteForm(t *testing.T) string {
	t.Helper()
	return f.remoteClientForm(t, "stock")
}

func (f mcpFixture) remoteClientForm(t *testing.T, id string) string {
	t.Helper()
	client := f.app.Client.WithoutRedirects()
	page := sendAdminCookieRequest(t, client, http.MethodGet, remotePath, nil, f.cookie).AssertOK()
	var screen struct {
		Props struct {
			Clients struct {
				Options []struct {
					ID       string `json:"id"`
					Revision string `json:"revision"`
				} `json:"clients"`
			} `json:"mcpClients"`
		} `json:"props"`
	}
	if err := json.Unmarshal([]byte(guestInertiaPayload(t, page.Body)), &screen); err != nil {
		t.Fatal(err)
	}
	for _, option := range screen.Props.Clients.Options {
		if option.ID == id && option.Revision != "" {
			return strings.Replace(strings.Replace(remoteBody, "stock", id, 1), "{", `{"revision":"`+option.Revision+`",`, 1)
		}
	}
	t.Fatal("missing stock grant revision")
	return ""
}

func (f mcpFixture) remoteIssue(t *testing.T) (remoteReceipt, flint.MCPIdentity) {
	t.Helper()
	return f.issueRemoteForm(t, f.remoteForm(t))
}

func (f mcpFixture) issueRemoteForm(t *testing.T, body string) (remoteReceipt, flint.MCPIdentity) {
	t.Helper()
	resp := f.post(t, f.cookie, remotePath, body).AssertOK()
	var receipt remoteReceipt
	if json.Unmarshal([]byte(resp.Body), &receipt) != nil || receipt.Grant.ID == "" ||
		receipt.Grant.ExpiresAt.Sub(receipt.Grant.CreatedAt) != 30*24*time.Hour ||
		!strings.HasPrefix(receipt.Grant.RevokeURL, remotePath+"/") {
		t.Fatal("invalid grant response")
	}
	f.app.Travel(2 * time.Second)
	now := date.Now(f.app.Context())
	return receipt, flint.MCPIdentity{
		Issuer: remoteIssuer, Subject: "sub-" + f.member.Subject, ClientID: "stock",
		Audience: []string{remoteResource}, Scopes: []string{"flint.read"},
		IssuedAt: now.Truncate(time.Second), ExpiresAt: now.Add(time.Hour),
	}
}

func TestRemoteMCPGrant(t *testing.T) {
	for _, tc := range []struct {
		name, env string
		driver    db.Driver
	}{
		{"sqlite", "", nil},
		{"postgres", "FLINT_TEST_MCP_REMOTE_POSTGRES_URL", postgres.Driver},
		{"mysql", "FLINT_TEST_MCP_REMOTE_MYSQL_URL", mysql.Driver},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dsn := os.Getenv(tc.env)
			if tc.env != "" && dsn == "" {
				t.Skip("provide isolated fixture " + tc.env)
			}
			f, _ := setupMCPTransports(t, dsn, tc.driver, remoteConfig())
			f.post(t, f.cookie, remotePath, remoteBody).AssertStatus(http.StatusForbidden)
			f.permissions(t, flint.MCPUse, flint.MCPRemote, "reports.related")
			f.post(t, f.cookie, remotePath, strings.Replace(remoteBody, "stock", "analytics", 1)).AssertStatus(http.StatusForbidden)
			f.post(t, f.cookie, remotePath, strings.Replace(f.remoteForm(t), mcpPassword, "wrong", 1)).
				AssertStatus(http.StatusUnprocessableEntity)
			checkRemoteGrant(t, f)
		})
	}
}

func checkRemoteGrant(t *testing.T, f mcpFixture) {
	t.Helper()
	first, token := f.remoteIssue(t)
	ctx := f.app.Context()
	r, err := ext.MCP(f.p).OpenRemote(ctx, token)
	if err != nil {
		t.Fatal("open", err)
	}
	if row, e := r.Read(ctx, exportKey, "1"); e != nil || row["price"] != "10" {
		t.Fatal("read", e)
	}
	if _, e := r.Read(ctx, exportKey, "2"); !errors.Is(e, resource.ErrNotFound) {
		t.Fatal("hidden row", e)
	}
	if _, e := r.Read(ctx, "private-reports", "1"); !errors.Is(e, resource.ErrNotFound) {
		t.Fatal("other resource", e)
	}
	if _, e := r.ProposeCreate(ctx, exportKey, nil, "req"); e == nil {
		t.Fatal("remote proposal")
	}
	if _, e := r.ProposalStatus(ctx, "p_"+first.Grant.ID); e == nil {
		t.Fatal("remote status")
	}
	other := signInForInvitation(t, f.app.Client.WithoutRedirects(), recoveryEmail, mcpPassword)
	f.post(t, other, first.Grant.RevokeURL, "{}").AssertStatus(http.StatusNotFound)
	f.scope.current = "south"
	if e := r.CheckRemote(ctx); e == nil {
		t.Fatal("cross-partition access")
	}
	f.post(t, f.cookie, remotePath, f.remoteForm(t)).AssertStatus(http.StatusForbidden)
	f.scope.current = "north"
	next, fresh := f.remoteIssue(t)
	if next.ReplacedID != first.Grant.ID || next.Grant.ID == first.Grant.ID {
		t.Fatal("grant ID was reused")
	}
	if e := r.CheckRemote(ctx); e == nil {
		t.Fatal("reader switched grants")
	}
	if _, e := ext.MCP(f.p).OpenRemote(ctx, token); e == nil {
		t.Fatal("old bearer after reissue")
	}
	reader, err := ext.MCP(f.p).OpenRemote(ctx, fresh)
	if err != nil {
		t.Fatal("refresh", err)
	}
	f.scope.beforeRow = func() { f.post(t, f.cookie, next.Grant.RevokeURL, "{}").AssertOK() }
	if row, e := reader.Read(ctx, exportKey, "1"); e == nil || row != nil {
		t.Fatal("revoked during read")
	}
	if _, e := ext.MCP(f.p).OpenRemote(ctx, fresh); e == nil {
		t.Fatal("access after revocation")
	}
}

func TestRemoteMCPIdentity(t *testing.T) {
	f, opts := setupMCPTransports(t, "", nil, remoteConfig())
	f.permissions(t, flint.MCPUse, flint.MCPRemote, "reports.related")
	first, token := f.remoteIssue(t)
	ctx := f.app.Context()
	for _, mutate := range []func(*flint.MCPIdentity){
		func(i *flint.MCPIdentity) { i.Subject = "sub-" + f.owner.Subject },
		func(i *flint.MCPIdentity) { i.Issuer += "/other" },
		func(i *flint.MCPIdentity) { i.ClientID = "analytics" },
		func(i *flint.MCPIdentity) { i.Scopes = nil },
		func(i *flint.MCPIdentity) { i.Audience = []string{remoteResource + "/other"} },
		func(i *flint.MCPIdentity) { i.ExpiresAt = i.IssuedAt },
		func(i *flint.MCPIdentity) { i.IssuedAt = first.Grant.CreatedAt },
	} {
		invalid := token
		mutate(&invalid)
		if _, e := ext.MCP(f.p).OpenRemote(ctx, invalid); e == nil {
			t.Fatal("accepted invalid identity")
		}
	}
	p := testMCPPanel(f.scope, flint.MCPResource{Key: exportKey, List: []string{"id", "name", "price"}}, flint.AdminSecurityConfig{})
	opts.Packages = []laravel.Package{p}
	app := laraveltest.New(t, opts)
	app.Travel(5 * time.Second)
	r, err := ext.MCP(p).OpenRemote(app.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	page, err := r.List(app.Context(), exportKey, resource.Query{})
	if err != nil || len(page.Items) != 2 || len(page.Items[0]) != 2 || page.Items[0]["price"] != nil {
		t.Fatal("expanded fields", err)
	}
	f.scope.beforeRow = func() { f.permissions(t, flint.MCPUse, "reports.related") }
	if row, e := r.List(app.Context(), exportKey, resource.Query{}); e == nil || len(row.Items) > 0 {
		t.Fatal("removed permission during read")
	}
	if _, e := ext.MCP(f.p).OpenRemote(ctx, token); e == nil {
		t.Fatal("missing remote permission")
	}
	client := f.app.Client.WithoutRedirects()
	screen := sendAdminCookieRequest(t, client, http.MethodGet, remotePath, nil, f.cookie).AssertOK()
	if !strings.Contains(screen.Body, "suspended") || !strings.Contains(screen.Body, first.Grant.RevokeURL) {
		t.Fatal("missing suspension state or personal revocation after losing permission")
	}
	f.post(t, f.cookie, first.Grant.RevokeURL, "{}").AssertOK()
}

func TestRemoteMCPExpiry(t *testing.T) {
	f, _ := setupMCPTransports(t, "", nil, remoteConfig())
	f.permissions(t, flint.MCPUse, flint.MCPRemote, "reports.related")
	_, token := f.remoteIssue(t)
	ctx := f.app.Context()
	r, err := ext.MCP(f.p).OpenRemote(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	f.scope.beforeRow = func() { f.app.Travel(2 * time.Hour) }
	if row, e := r.Read(ctx, exportKey, "1"); e == nil || row != nil {
		t.Fatal("released data after token expired")
	}
}

func TestRemoteMCPLocalDenial(t *testing.T) {
	f, _ := setupMCPTransports(t, "", nil, remoteConfig())
	f.permissions(t, flint.MCPUse, flint.MCPRemote, "reports.related")
	_, token := f.remoteIssue(t)
	ctx := f.app.Context()
	if _, err := db.Exec(ctx, "UPDATE guard_admin_accounts SET security_version = security_version + 1"); err != nil {
		t.Fatal(err)
	}
	if _, err := ext.MCP(f.p).OpenRemote(ctx, token); !errors.Is(err, resource.ErrForbidden) {
		t.Fatal("local denial must not challenge OAuth credentials", err)
	}
}

func TestMCPEmailVerificationPolicy(t *testing.T) {
	f, opts := setupMCPTransports(t, "", nil, remoteConfig())
	f.permissions(t, flint.MCPUse, flint.MCPRemote, "reports.related")
	key := f.issue(t)
	_, token := f.remoteIssue(t)
	mailbox := make(accountRecoveryMailbox, 8)
	restart := func(policy flint.EmailVerificationPolicy) {
		t.Helper()
		f.p = testMCPPanel(f.scope, flint.MCPResource{Key: exportKey, List: []string{"id"}},
			flint.AdminSecurityConfig{EmailVerification: policy, Mail: mailbox})
		opts.Packages = []laravel.Package{f.p}
		f.app = laraveltest.New(t, opts)
		f.app.Travel(5 * time.Second)
	}
	check := func(local, remote error) {
		t.Helper()
		if _, err := ext.MCP(f.p).Open(f.app.Context(), key.Token); !errors.Is(err, local) {
			t.Errorf("stdio key: got %v, want %v", err, local)
		}
		if _, err := ext.MCP(f.p).OpenRemote(f.app.Context(), token); !errors.Is(err, remote) {
			t.Errorf("remote grant: got %v, want %v", err, remote)
		}
	}
	restart(flint.EmailVerificationNew)
	check(nil, nil)
	restart(flint.EmailVerificationRequired)
	check(flint.ErrUnauthenticated, resource.ErrForbidden)

	startInvitationTestAccess(t, f.app.Context(), f.p)
	code := f.startCodeMail(t, mailbox)
	client := f.app.Client.WithoutRedirects()
	const verify = "/panel/auth/verify-email"
	page := sendAdminCookieRequest(t, client, http.MethodGet, inviteLogin, nil).AssertOK()
	form := url.Values{"email": {mcpStaffEmail}, "password": {mcpPassword}, "_token": {page.Request.Session().Token()}}
	login := sendAdminCookieRequest(t, client, http.MethodPost, inviteLogin, form, flintWireCookie(t, page)).AssertRedirect(verify)
	pending := flintWireCookie(t, login)
	page = sendAdminCookieRequest(t, client, http.MethodGet, verify, nil, pending).AssertOK()
	form = url.Values{"action": {"send"}, "_token": {page.Request.Session().Token()}}
	sendAdminCookieRequest(t, client, http.MethodPost, verify, form, pending).AssertOK()
	form.Set("action", "confirm")
	form.Set("code", code("verify_email_code"))
	verified := sendAdminCookieRequest(t, client, http.MethodPost, verify, form, pending).AssertRedirect("/panel")
	f.cookie = flintWireCookie(t, verified)
	// Confirming the address must not reactivate earlier credentials.
	check(flint.ErrUnauthenticated, resource.ErrForbidden)
	key = f.issue(t)
	_, token = f.remoteIssue(t)
	check(nil, nil)
}

func TestRemoteMCPMappingAndMFA(t *testing.T) {
	mapping := "linked"
	cfg := remoteConfig()
	cfg.ResolveAccount = func(context.Context, flint.Principal) (string, error) { return mapping, nil }
	f, opts := setupMCPTransports(t, "", nil, cfg)
	f.permissions(t, flint.MCPUse, flint.MCPRemote, "reports.related")
	_, token := f.remoteIssue(t)
	token.Subject = mapping
	ctx := f.app.Context()
	r, err := ext.MCP(f.p).OpenRemote(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	f.scope.beforeRow = func() { mapping = "changed" }
	if row, e := r.Read(ctx, exportKey, "1"); e == nil || row != nil {
		t.Fatal("binding changed during read")
	}
	mapping = token.Subject
	p := testMCPPanel(f.scope, flint.MCPResource{Key: exportKey, List: []string{"id"}},
		flint.AdminSecurityConfig{MFA: flint.MFARequired})
	opts.Packages = []laravel.Package{p}
	app := laraveltest.New(t, opts)
	app.Travel(5 * time.Second)
	if _, err = ext.MCP(p).OpenRemote(app.Context(), token); !errors.Is(err, resource.ErrForbidden) {
		t.Fatal("stricter MFA", err)
	}
}

func TestRemoteMCPStartup(t *testing.T) {
	for _, clients := range [][]flint.MCPRemoteClient{
		nil,
		{{ID: "a", Name: "A", Read: []string{"unknown"}}},
		{{ID: "a", Name: "A", Read: []string{exportKey}, ProposeCreate: []string{exportKey}}},
		{{ID: "a", Name: "A", Read: []string{exportKey}, ProposeUpdate: []string{"private-reports"}}},
		{{ID: "a", Name: "A", Read: []string{exportKey, exportKey}}},
		{{ID: "a", Name: "A", Read: []string{exportKey}}, {ID: "a", Name: "B", Read: []string{exportKey}}},
	} {
		cfg := remoteConfig()
		cfg.Clients = clients
		panel := testMCPPanel(&mcpPartition{remote: cfg},
			flint.MCPResource{Key: exportKey, List: []string{"id"}}, flint.AdminSecurityConfig{})
		assertStartupError(t, panel, "remote MCP")
	}
}

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/models"
)

const (
	testRedirect   = "https://client.example/callback"
	clientSettings = "/admin/settings/mcp-clients"
)

// A separate TLS origin exercises SDK discovery, authorization, one-time code
// exchange with PKCE and online introspection. Tokens are opaque to Flint.
type oauthFixture struct {
	issuer, resource       string
	http                   *http.Client
	mu                     sync.Mutex
	code, challenge, token string
	codeScope, tokenScope  string
	issued                 int64
	checks                 int
}

func newOAuthFixture(t *testing.T, resource string) *oauthFixture {
	t.Helper()
	o := &oauthFixture{resource: resource}
	server := httptest.NewUnstartedServer(o)
	o.issuer = "https://" + server.Listener.Addr().String()
	server.StartTLS()
	t.Cleanup(server.Close)
	o.http = server.Client()
	o.http.Timeout = 5 * time.Second
	o.http.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return o
}

func oauthResponse(w http.ResponseWriter, fields map[string]any) {
	if err := json.NewEncoder(w).Encode(fields); err != nil {
		panic(err)
	}
}

func (o *oauthFixture) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	o.mu.Lock()
	defer o.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch r.Method + " " + r.URL.Path {
	case "GET /.well-known/oauth-authorization-server":
		oauthResponse(w, map[string]any{
			"issuer": o.issuer, "authorization_endpoint": o.issuer + "/authorize", "token_endpoint": o.issuer + "/token",
			"response_types_supported": []string{"code"}, "code_challenge_methods_supported": []string{"S256"},
			"token_endpoint_auth_methods_supported":          []string{"client_secret_post"},
			"authorization_response_iss_parameter_supported": true, "scopes_supported": []string{"flint.read", "flint.propose"},
		})
	case "GET /authorize":
		o.authorize(w, r)
	case "POST /token":
		o.exchange(w, r)
	case "POST /introspect":
		o.introspect(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (o *oauthFixture) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	scope := q.Get("scope")
	// The SDK may emit the union of scopes in either order during step-up.
	if scope == "flint.propose flint.read" {
		scope = "flint.read flint.propose"
	}
	if q.Get("response_type") != "code" || q.Get("client_id") != "inventory" || q.Get("redirect_uri") != testRedirect ||
		q.Get("resource") != o.resource || q.Get("state") == "" ||
		scope != "flint.read" && scope != "flint.read flint.propose" ||
		q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	o.code, o.challenge, o.codeScope = rand.Text(), q.Get("code_challenge"), scope
	args := url.Values{"state": {q.Get("state")}, "code": {o.code}, "iss": {o.issuer}}
	http.Redirect(w, r, testRedirect+"?"+args.Encode(), http.StatusFound)
}

func (o *oauthFixture) exchange(w http.ResponseWriter, r *http.Request) {
	sum := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
	if o.code == "" || r.PostFormValue("code") != o.code || r.PostFormValue("grant_type") != "authorization_code" ||
		r.PostFormValue("client_id") != "inventory" || r.PostFormValue("resource") != o.resource ||
		r.PostFormValue("redirect_uri") != testRedirect || o.challenge != base64.RawURLEncoding.EncodeToString(sum[:]) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	o.code, o.challenge = "", ""
	o.token, o.issued, o.tokenScope = rand.Text(), time.Now().Unix(), o.codeScope
	oauthResponse(w, map[string]any{"access_token": o.token, "expires_in": 300, "token_type": "Bearer", "scope": o.tokenScope})
}

func (o *oauthFixture) introspect(w http.ResponseWriter, r *http.Request) {
	id, secret, ok := r.BasicAuth()
	if !ok || id != "starter" || secret != "fixture" || r.PostFormValue("token_type_hint") != "access_token" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	o.checks++
	oauthResponse(w, map[string]any{
		"active": o.token != "" && r.PostFormValue("token") == o.token, "token_type": "Bearer",
		"sub": "staff-subject", "iss": o.issuer, "aud": []string{o.resource},
		"scope": o.tokenScope, "iat": o.issued, "exp": o.issued + 300, "client_id": "inventory",
	})
}

func (o *oauthFixture) fetch(ctx context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, args.URL, nil)
	if err != nil {
		return nil, err
	}
	res, err := o.http.Do(req) // #nosec G704 -- isolated SDK fixture.
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	location, err := res.Location()
	if err != nil || res.StatusCode != http.StatusFound || !strings.HasPrefix(location.String(), testRedirect+"?") {
		return nil, errors.New("issuer rejected Authorization Code request")
	}
	v := location.Query()
	return &auth.AuthorizationResult{Code: v.Get("code"), State: v.Get("state"), Iss: v.Get("iss")}, nil
}

func (o *oauthFixture) connect(t *testing.T, proposals bool) *mcp.ClientSession {
	t.Helper()
	cfg := &auth.AuthorizationCodeHandlerConfig{
		PreregisteredClient: &oauthex.ClientCredentials{ClientID: "inventory", Issuer: o.issuer},
		Client:              o.http, RedirectURL: testRedirect, AuthorizationCodeFetcher: o.fetch,
	}
	if proposals {
		cfg.ScopeFilter = func(scopes []string) []string { return append(scopes, "flint.propose") }
	}
	h, err := auth.NewAuthorizationCodeHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	transport := &mcp.StreamableClientTransport{Endpoint: o.resource, HTTPClient: o.http, OAuthHandler: h, MaxRetries: -1}
	client := mcp.NewClient(&mcp.Implementation{Name: "inventory", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), transport, &mcp.ClientSessionOptions{ProtocolVersion: "2026-07-28"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func remoteStarter(t *testing.T, local, localProposals, remoteProposals bool) (managedTestBrowser, *oauthFixture) {
	t.Helper()
	dir := t.TempDir()
	var app *laravel.App
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { app.ServeHTTP(w, r) }))
	t.Cleanup(server.Close)
	origin := "https://" + server.Listener.Addr().String()
	o := newOAuthFixture(t, origin+"/mcp")
	values := remoteEnv(o.resource, o.issuer)
	maps.Copy(values, map[string]string{
		"APP_BASE_PATH": dir, "APP_URL": origin, "APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
		"DATABASE_URL": "sqlite:" + filepath.Join(dir, "remote.sqlite"), "BCRYPT_ROUNDS": "4",
		"FLINT_TABLE_PREFIX": "remote_", "FLINT_STARTER_VIDEO": "false", "FLINT_MCP": strconv.FormatBool(local),
		"FLINT_MCP_PROPOSALS": strconv.FormatBool(localProposals), "FLINT_MCP_REMOTE_PROPOSALS": strconv.FormatBool(remoteProposals),
		"FLINT_DEMO_MESSAGES": "false", "FLINT_DEMO_PRODUCT_UPLOADS": "false", "FLINT_BACKGROUND_OPERATIONS": "false",
	})
	env := config.NewEnv(values)
	extras, err := optionalMCP(env, o.http.Transport)
	if err != nil {
		t.Fatal(err)
	}
	options, panel := bootstrap.BuildWithExtras(env, bootstrap.DemoVideo{}, extras)
	setup := laraveltest.New(t, options)
	setup.Command("migrate --force").AssertSuccessful()
	setup.Command("flint:admin:create owner@example.test", laraveltest.Answer("Administrator password", browserPassword),
		laraveltest.Answer("Repeat the administrator password", browserPassword)).AssertSuccessful()
	app, err = laravel.New(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	ctx := app.Context(t.Context())
	startManagedPanelRuntime(ctx, t, panel)
	seller := models.DemoSeller{Name: "Remote seller"}
	if err := model.Create(ctx, &seller); err != nil {
		t.Fatal(err)
	}
	product := models.DemoProduct{ID: 17, SellerID: seller.ID, Name: "Sample", Price: 129900, Revision: 1}
	if remoteProposals {
		product.Price = 149900
	}
	if err := model.Create(ctx, &product); err != nil {
		t.Fatal(err)
	}
	server.StartTLS()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := server.Client()
	client.Jar, client.Timeout = jar, 5*time.Second
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	browser := managedTestBrowser{client, origin}
	login := url.Values{
		"email": {"owner@example.test"}, "password": {browserPassword}, "_token": {browser.csrf(ctx, t, "/admin/login")},
	}
	browser.request(ctx, t, http.MethodPost, "/admin/login", strings.NewReader(login.Encode()),
		"application/x-www-form-urlencoded", "", http.StatusSeeOther)
	return browser, o
}

func mcpSettingsPage(t *testing.T, b managedTestBrowser, settings string, screen any) {
	t.Helper()
	page := b.request(t.Context(), t, http.MethodGet, settings, nil, "", "", http.StatusOK)
	_, script, found := strings.Cut(string(page), `<script data-page="app" type="application/json">`)
	payload, _, closed := strings.Cut(script, "</script>")
	if !found || !closed || json.Unmarshal([]byte(payload), screen) != nil {
		t.Fatal("missing MCP settings page data")
	}
}

func grantInventory(t *testing.T, b managedTestBrowser, settings, password string, proposals bool) string {
	t.Helper()
	ctx := t.Context()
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
	mcpSettingsPage(t, b, settings, &screen)
	if len(screen.Props.Clients.Options) != 1 {
		t.Fatal("expected one remote client")
	}
	option := screen.Props.Clients.Options[0]
	if option.ID != "inventory" || option.Revision == "" {
		t.Fatal("missing inventory revision")
	}
	input := map[string]any{
		"clientId": "inventory", "revision": option.Revision, "resources": []string{"demo-products"}, "current": password, "code": "",
	}
	if proposals {
		input["resources"] = []string{"demo-products", "demo-sellers"}
		input["proposeCreate"], input["proposeUpdate"] = []string{"demo-products"}, []string{"demo-products"}
	}
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	data := b.request(ctx, t, http.MethodPost, settings, bytes.NewReader(body), "application/json",
		b.csrf(ctx, t, settings), http.StatusOK)
	var result struct {
		Grant struct {
			RevokeURL string `json:"revokeUrl"`
		} `json:"grant"`
	}
	if err := json.Unmarshal(data, &result); err != nil || result.Grant.RevokeURL == "" {
		t.Fatal("missing revocation URL")
	}
	return result.Grant.RevokeURL
}

func checkInventory(t *testing.T, session *mcp.ClientSession) {
	t.Helper()
	ctx := t.Context()
	tools, err := session.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 3 {
		t.Fatalf("expected three read tools: %v", err)
	}
	catalog := callMCP(ctx, t, session, "flint_catalog", nil)
	if !bytes.Contains(catalog, []byte("demo-products")) || bytes.Contains(catalog, []byte("demo-orders")) ||
		bytes.Contains(catalog, []byte("demo-sellers")) || bytes.Contains(catalog, []byte("propose")) {
		t.Fatal("ungranted catalog")
	}
	for _, resource := range []string{"demo-orders", "demo-sellers"} {
		result, err := session.CallTool(ctx, &mcp.CallToolParams{
			Name: "flint_list_records", Arguments: map[string]string{"resource": resource},
		})
		if err != nil || !result.IsError {
			t.Fatalf("%s should be denied, got %v", resource, err)
		}
	}
	rows := mcpItems(ctx, t, session, map[string]string{"resource": "demo-products"})
	if len(rows) != 1 || len(rows[0]) != 3 || rows[0]["id"] != "17" || rows[0]["price"] != "129900" {
		t.Fatal("unexpected products")
	}
	detail := callMCP(ctx, t, session, "flint_read_record", map[string]string{"resource": "demo-products", "id": "17"})
	var product map[string]string
	if err := json.Unmarshal(detail, &product); err != nil || !maps.Equal(product, rows[0]) {
		t.Fatal("unexpected product detail")
	}
}

const callRequest = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{
		"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28",
		"io.modelcontextprotocol/clientInfo":{"name":"inventory","version":"1"},"io.modelcontextprotocol/clientCapabilities":{}},`

const readProductRequest = callRequest + `
		"name":"flint_read_record","arguments":{"resource":"demo-products","id":"17"}}}`

// Reuse the very same token without letting the client's OAuth flow reacquire one.
func (o *oauthFixture) readWithCurrentToken(t *testing.T, body string, want int) {
	t.Helper()
	o.callWithCurrentToken(t, "flint_read_record", body, want)
}

func (o *oauthFixture) callWithCurrentToken(t *testing.T, tool, body string, want int) {
	t.Helper()
	o.mu.Lock()
	token, checks := o.token, o.checks
	o.mu.Unlock()
	r, err := http.NewRequestWithContext(t.Context(), http.MethodPost, o.resource, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.Header.Set("Mcp-Protocol-Version", "2026-07-28")
	r.Header.Set("Mcp-Method", "tools/call")
	r.Header.Set("Mcp-Name", tool)
	response, err := o.http.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	data, err := io.ReadAll(response.Body)
	if err != nil || bytes.Contains(data, []byte("129900")) != (want == http.StatusOK) {
		t.Fatalf("unexpected visibility for status %d", response.StatusCode)
	}
	if tool == "flint_propose_update" {
		challenge := response.Header.Get("WWW-Authenticate")
		if len(data) != 0 || !strings.Contains(challenge, `error="insufficient_scope"`) ||
			!strings.Contains(challenge, `scope="flint.read flint.propose"`) {
			t.Fatal("missing OAuth proposal scope challenge")
		}
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if response.StatusCode != want || token == "" || o.checks <= checks {
		t.Fatalf("expected %d after fresh introspection, got %d", want, response.StatusCode)
	}
}

func TestStarterRemoteMCP(t *testing.T) {
	for _, mode := range []string{"remote", "both"} {
		t.Run(mode, func(t *testing.T) {
			b, o := remoteStarter(t, mode == "both", true, false)
			revoke := grantInventory(t, b, clientSettings, browserPassword, false)
			// OAuth iat has second precision. A same-second token must not authorize a new grant.
			issued := time.Now().Unix()
			waitManagedMedia(t, "clock did not advance", func() bool { return time.Now().Unix() > issued })
			checkInventory(t, o.connect(t, false))
			// Whitespace keeps every request valid JSON. Only its size varies.
			const limit = 64 << 10
			full := readProductRequest + strings.Repeat(" ", limit-len(readProductRequest))
			o.readWithCurrentToken(t, full, http.StatusOK)
			o.readWithCurrentToken(t, full+" ", http.StatusRequestEntityTooLarge)
			o.readWithCurrentToken(t, full+strings.Repeat(" ", 3*limit), http.StatusRequestEntityTooLarge)
			b.request(t.Context(), t, http.MethodPost, revoke, strings.NewReader("{}"), "application/json",
				b.csrf(t.Context(), t, clientSettings), http.StatusOK)
			o.readWithCurrentToken(t, readProductRequest, http.StatusForbidden)
			if grantInventory(t, b, clientSettings, browserPassword, false) == revoke {
				t.Fatal("reissued grant reused its ID")
			}
			o.readWithCurrentToken(t, readProductRequest, http.StatusForbidden)
			issued = time.Now().Unix()
			waitManagedMedia(t, "clock did not advance", func() bool { return time.Now().Unix() > issued })
			checkInventory(t, o.connect(t, false))
		})
	}
}

func TestStarterRemoteMCPProposals(t *testing.T) {
	for _, tc := range []struct {
		name                                 string
		local, localProposals, explicitScope bool
	}{
		{"http-only", false, false, true},
		{"step-up-with-read-only-stdio", true, false, false},
		{"both", true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, o := remoteStarter(t, tc.local, tc.localProposals, true)
			if tc.local {
				checkLocalProjection(t, b, tc.localProposals)
			}
			grantInventory(t, b, clientSettings, browserPassword, true)
			issued := time.Now().Unix()
			waitManagedMedia(t, "clock did not advance", func() bool { return time.Now().Unix() > issued })
			c := proposalClient{o.connect(t, tc.explicitScope), "/admin"}
			if !tc.explicitScope {
				assertReadTools(t, c.ClientSession)
				// A read-only attempt must not consume the request ID used for the authorized retry.
				o.callWithCurrentToken(t, "flint_propose_update", callRequest+`
					"name":"flint_propose_update","arguments":{"resource":"demo-products","id":"17",
					"values":{"price":"129901"},"requestId":"inventory-price-17-001"}}}`, http.StatusForbidden)
			}
			checkRemoteProducts(t, b, o, c)
		})
	}
}

func checkLocalProjection(t *testing.T, b managedTestBrowser, proposals bool) {
	t.Helper()
	// Check only the form. The panel navigation can include sellers independently.
	var fields struct {
		Props struct {
			Keys struct {
				Resources json.RawMessage `json:"resources"`
			} `json:"mcpKeys"`
		} `json:"props"`
	}
	mcpSettingsPage(t, b, keySettings, &fields)
	for _, name := range []string{"demo-products", "demo-orders"} {
		if !bytes.Contains(fields.Props.Keys.Resources, []byte(name)) {
			t.Fatalf("missing personal key option %s", name)
		}
	}
	for _, name := range []string{"demo-sellers", "proposeCreate", "proposeUpdate"} {
		if bytes.Contains(fields.Props.Keys.Resources, []byte(name)) != proposals {
			t.Fatalf("incorrect local availability for %s", name)
		}
	}
}

func assertReadTools(t *testing.T, session *mcp.ClientSession) {
	t.Helper()
	tools, err := session.ListTools(t.Context(), nil)
	if err != nil || len(tools.Tools) != 3 {
		t.Fatalf("expected only three read tools: %v", err)
	}
	catalog := callMCP(t.Context(), t, session, "flint_catalog", nil)
	if bytes.Contains(catalog, []byte("propose")) {
		t.Fatal("read-only token disclosed proposal fields")
	}
}

func checkRemoteProducts(t *testing.T, b managedTestBrowser, o *oauthFixture, c proposalClient) {
	t.Helper()
	ctx := t.Context()
	update := c.submit(t, "inventory-price-17-001", "17", map[string]string{"price": "129900"})
	o.mu.Lock()
	issued, scope := o.issued, o.tokenScope
	o.mu.Unlock()
	if scope != "flint.read flint.propose" || !update.ExpiresAt.Equal(time.Unix(issued+300, 0)) {
		t.Fatal("expected both scopes and a proposal bounded by the original token")
	}
	tools, err := c.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 6 {
		t.Fatalf("expected all six tools after authorization: %v", err)
	}
	sellers := mcpItems(ctx, t, c.ClientSession, map[string]string{"resource": "demo-sellers"})
	if len(sellers) != 1 || sellers[0]["name"] != "Remote seller" {
		t.Fatal("missing seller projection")
	}
	values := map[string]string{"name": "Настольная лампа", "price": "249000", "seller": sellers[0]["id"]}
	create := c.submit(t, "inventory-lamp-001", "", values)
	if update.Changes[0].Before != "149900" || c.product(t, "Sample")["price"] != "149900" || c.product(t, values["name"]) != nil {
		t.Fatal("remote proposal changed the catalogue before review")
	}
	// Another connection with a fresh token recovers the result after a lost response.
	c.ClientSession = o.connect(t, true)
	retry := c.submit(t, "inventory-lamp-001", "", values)
	if retry.ID != create.ID || !retry.ExpiresAt.Equal(create.ExpiresAt) {
		t.Fatal("repeat request replaced or extended the pending proposal")
	}
	c.checkDenied(t, update, "17")
	for _, p := range []proposed{update, create} {
		if p.ReviewURL != b.origin+p.ReviewPath {
			t.Fatal("incorrect absolute review URL")
		}
		applyFromPanel(t, b, p)
		c.checkStatus(t, p, "applied")
	}
	if c.product(t, "Sample")["price"] != "129900" || c.product(t, values["name"])["price"] != "249000" {
		t.Fatal("expected both approved products")
	}
}

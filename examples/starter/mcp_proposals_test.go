package main

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/ext"
	flintmcp "github.com/assurrussa/flint/mcp"
)

type proposalClient struct {
	*mcp.ClientSession
	base string
}

func connectProposals(
	ctx context.Context, t *testing.T, browser managedTestBrowser, binary, dir, base, password string, env []string,
) proposalClient {
	t.Helper()
	path := base + "/settings/mcp-keys"
	body := `{"name":"Catalogue review","resources":["demo-products","demo-sellers"],` +
		`"proposeCreate":["demo-products"],"proposeUpdate":["demo-products"],"current":"` + password + `"}`
	withoutSeller := strings.Replace(body, `,"demo-sellers"`, "", 1)
	browser.request(ctx, t, http.MethodPost, path, strings.NewReader(withoutSeller),
		"application/json", browser.csrf(ctx, t, path), http.StatusUnprocessableEntity)
	data := browser.request(ctx, t, http.MethodPost, path, strings.NewReader(body),
		"application/json", browser.csrf(ctx, t, path), http.StatusOK)
	var issued struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(data, &issued); err != nil || issued.Token == "" {
		t.Fatal("proposal key not issued")
	}
	session := proposalSession(ctx, t, binary, dir, env, issued.Token)
	tools, err := session.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 6 {
		t.Fatalf("unexpected MCP proposal tools: %v", err)
	}
	catalog := callMCP(ctx, t, session, "flint_catalog", nil)
	for _, field := range []string{"proposeCreate", "proposeUpdate", "demo-sellers"} {
		if !bytes.Contains(catalog, []byte(field)) {
			t.Fatalf("missing %q in MCP catalog", field)
		}
	}
	return proposalClient{session, base}
}

func proposalSession(ctx context.Context, t *testing.T, binary, dir string, env []string, token string) *mcp.ClientSession {
	t.Helper()
	cmd := exec.CommandContext(ctx, binary, mcpCommand) // #nosec G204 G702 -- local starter test build.
	cmd.Dir, cmd.Env = dir, slices.Concat(env, []string{"FLINT_MCP_TOKEN=" + token})
	client := mcp.NewClient(&mcp.Implementation{Name: "proposal-test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("opening proposal session: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

type proposed struct {
	ID         string    `json:"proposalId"`
	ReviewPath string    `json:"reviewPath"`
	ReviewURL  string    `json:"reviewUrl"`
	ExpiresAt  time.Time `json:"expiresAt"`
	Status     string    `json:"status"`
	Operation  string    `json:"operation"`
	Changes    []struct {
		Field  string `json:"field"`
		Before any    `json:"before"`
		After  any    `json:"after"`
	} `json:"changes"`
}

func (c proposalClient) submit(t *testing.T, requestID, id string, values map[string]string) proposed {
	t.Helper()
	op := "create"
	input := map[string]any{"requestId": requestID, "resource": "demo-products", "values": values}
	if id != "" {
		input["id"], op = id, "update"
	}
	data := callMCP(t.Context(), t, c.ClientSession, "flint_propose_"+op, input)
	var p proposed
	if err := json.Unmarshal(data, &p); err != nil || p.Status != "pending" || p.Operation != op || p.ID == "" ||
		p.ReviewPath != c.base+"/mcp/proposals/"+p.ID || len(p.Changes) != len(values) {
		t.Fatalf("bad %s proposal: %v", op, err)
	}
	for _, change := range p.Changes {
		if change.After != values[change.Field] || id == "" && change.Before != nil {
			t.Fatalf("unexpected %s proposal change for %s", op, change.Field)
		}
	}
	c.checkStatus(t, p, "pending")
	return p
}

func (c proposalClient) checkStatus(t *testing.T, p proposed, want string) {
	t.Helper()
	data := callMCP(t.Context(), t, c.ClientSession, "flint_proposal_status", map[string]string{"proposalId": p.ID})
	var status map[string]string
	if err := json.Unmarshal(data, &status); err != nil || len(status) != 2 ||
		status["status"] != want || status["proposalId"] != p.ID {
		t.Fatalf("expected only proposal ID and %s status: %v", want, err)
	}
}

func (c proposalClient) submitProducts(t *testing.T) (create, update proposed) {
	t.Helper()
	sellers := mcpItems(t.Context(), t, c.ClientSession, map[string]string{"resource": "demo-sellers"})
	if len(sellers) != 1 || len(sellers[0]) != 2 || sellers[0]["name"] != "Northwind Works" {
		t.Fatal("expected the read-only seller list")
	}
	values := map[string]string{"name": "Studio lamp", "price": "48900", "seller": sellers[0]["id"]}
	create = c.submit(t, "studio-lamp-001", "", values)
	if retry := c.submit(t, "studio-lamp-001", "", values); retry.ID != create.ID {
		t.Fatal("repeated create returned a second proposal")
	}
	item := c.product(t, "Desk Mat")
	update = c.submit(t, "desk-mat-001", item["id"], map[string]string{"price": "129900"})
	if update.Changes[0].Before != "150000" || c.product(t, "Desk Mat")["price"] != "150000" || c.product(t, "Studio lamp") != nil {
		t.Fatal("a proposal changed the catalogue before review")
	}
	return create, update
}

func (c proposalClient) product(t *testing.T, name string) map[string]string {
	t.Helper()
	var match map[string]string
	for _, row := range mcpItems(t.Context(), t, c.ClientSession, map[string]string{"resource": "demo-products"}) {
		if row["name"] == name {
			if match != nil {
				t.Fatal("duplicate product after retry")
			}
			match = row
		}
	}
	return match
}

// A personal key issued with only the original read selections must stay
// read-only even when both the host and this member now permit proposals.
func checkReadOnlyKey(t *testing.T, browser managedTestBrowser, binary, dir string, env []string) {
	t.Helper()
	ctx := t.Context()
	body := `{"name":"Read only","resources":["demo-orders","demo-products"],"current":"` + browserPassword + `"}`
	data := browser.request(ctx, t, http.MethodPost, keySettings, strings.NewReader(body),
		"application/json", browser.csrf(ctx, t, keySettings), http.StatusOK)
	var issued struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(data, &issued); err != nil || issued.Token == "" {
		t.Fatal("read key not issued")
	}
	session := proposalSession(ctx, t, binary, dir, env, issued.Token)
	checkMCPDemo(ctx, t, session)
}

func (c proposalClient) checkDenied(t *testing.T, p proposed, id string) {
	t.Helper()
	update := func(key, field string) map[string]any {
		return map[string]any{
			"resource": key, "id": id, "requestId": "private-request",
			"values": map[string]string{field: "private-value"},
		}
	}
	for _, tc := range []struct {
		tool string
		args map[string]any
		code string
	}{
		{"flint_propose_update", update("demo-orders", "total"), "not_found"},
		{"flint_propose_update", update("demo-products", "sku"), "invalid_request"},
		{"flint_propose_update", update("demo-products", "price"), "invalid_request"},
		{"flint_apply_proposal", map[string]any{"proposalId": p.ID}, "invalid_request"},
		{"flint_reject_proposal", map[string]any{"proposalId": p.ID}, "invalid_request"},
		{"flint_propose_create", map[string]any{
			"resource": "demo-products", "requestId": "missing-seller",
			"values": map[string]string{"name": "Missing seller", "price": "129900", "seller": "999999"},
		}, "not_found"},
	} {
		reply, err := c.CallTool(t.Context(), &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
		if err != nil || !reply.IsError || reply.StructuredContent != nil || len(reply.Content) != 1 {
			t.Fatalf("unexpected proposal error envelope for %s: %v", tc.tool, err)
		}
		if text, ok := reply.Content[0].(*mcp.TextContent); !ok || text.Text != tc.code {
			t.Fatalf("expected only %q for %s", tc.code, tc.tool)
		}
	}
	c.checkStatus(t, p, "pending")
}

func TestStarterMCPProposals(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	binary := mcpTestBinary(t, dir)
	browser, env, _ := mcpBrowser(t, dir, true)
	checkReadOnlyKey(t, browser, binary, dir, env)
	c := connectProposals(t.Context(), t, browser, binary, dir, "/admin", browserPassword, env)
	create, update := c.submitProducts(t)
	c.checkDenied(t, update, c.product(t, "Desk Mat")["id"])
	for _, p := range []proposed{create, update} {
		applyFromPanel(t.Context(), t, browser, p)
		c.checkStatus(t, p, "applied")
	}
	if c.product(t, "Studio lamp")["price"] != "48900" || c.product(t, "Desk Mat")["price"] != "129900" {
		t.Fatal("confirmed changes are not visible in the open MCP session")
	}
}

func applyFromPanel(ctx context.Context, t *testing.T, browser managedTestBrowser, p proposed) {
	t.Helper()
	csrf := browser.csrf(ctx, t, p.ReviewPath)
	data := browser.request(ctx, t, http.MethodGet, p.ReviewPath, nil, "", csrf, http.StatusOK)
	var card struct {
		Proof    string `json:"proof"`
		ApplyURL string `json:"applyUrl"`
	}
	if err := json.Unmarshal(data, &card); err != nil || card.Proof == "" || card.ApplyURL != p.ReviewPath+"/apply" {
		t.Fatalf("expected a private review document: %v", err)
	}
	body, err := json.Marshal(map[string]string{"proof": card.Proof})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		browser.request(ctx, t, http.MethodPost, card.ApplyURL, bytes.NewReader(body), "application/json", csrf, http.StatusOK)
	}
}

// TestSeedMCPBrowserProposals uses the real owner session and grant on the
// disposable browser database. The separate TLS test covers OAuth and the SDK.
func TestSeedMCPBrowserProposals(t *testing.T) {
	t.Parallel()
	dir := os.Getenv("FLINT_TEST_MCP_FIXTURE")
	if dir == "" {
		t.Skip("only used by the disposable browser harness")
	}
	if !filepath.IsAbs(dir) || !strings.HasPrefix(filepath.Base(dir), "flint-browser.") {
		t.Fatal("MCP fixture requires a disposable browser directory")
	}
	var app *laravel.App
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { app.ServeHTTP(w, r) }))
	t.Cleanup(server.Close)
	origin := "http://" + server.Listener.Addr().String()
	values := map[string]string{
		"APP_BASE_PATH": dir, "APP_ENV": "testing", "APP_URL": origin, "APP_KEY": os.Getenv("APP_KEY"),
		"DATABASE_URL": "sqlite:" + filepath.Join(dir, "starter.sqlite"), "FLINT_BASE_PATH": "/panel",
		"FLINT_MCP": "true", "FLINT_MCP_PROPOSALS": "true", "FLINT_DEMO_AUDIT": "true", "FLINT_STARTER_VIDEO": "false",
		"FLINT_DEMO_MESSAGES": "false", "FLINT_BACKGROUND_OPERATIONS": "false",
	}
	commands := os.Getenv("FLINT_MCP_COMMANDS") == "true"
	if commands {
		maps.Copy(values, map[string]string{
			"FLINT_MCP_COMMANDS": "true", "FLINT_DEMO_POSTS": "true", "FLINT_BACKGROUND_OPERATIONS": "auto",
			"QUEUE_CONNECTION": "database", "DB_QUEUE_CONNECTION": "", "FILESYSTEM_DISK": "local",
		})
	}
	remote := os.Getenv("FLINT_MCP_REMOTE_PROPOSALS") == "true"
	if remote {
		maps.Copy(values, remoteEnv(os.Getenv("FLINT_MCP_REMOTE_URL"), os.Getenv("FLINT_MCP_REMOTE_ISSUER")))
		values["FLINT_MCP_REMOTE_ACCOUNTS"] = os.Getenv("FLINT_MCP_REMOTE_ACCOUNTS")
		values["APP_ENV"], values["FLINT_MCP_REMOTE_PROPOSALS"] = "local", "true"
		values["FLINT_MCP"], values["FLINT_MCP_PROPOSALS"] = "false", "false"
	}
	env := config.NewEnv(values)
	extras, err := optionalMCP(env, nil)
	if err != nil {
		t.Fatal(err)
	}
	options, panel := bootstrap.BuildWithExtras(env, bootstrap.DemoVideo{}, extras)
	app, err = laravel.New(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	ctx := app.Context(t.Context())
	startManagedPanelRuntime(ctx, t, panel)
	server.Start()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := server.Client()
	client.Jar, client.Timeout = jar, 5*time.Second
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	browser := managedTestBrowser{client, origin}
	const password = "directory-fixture-password"
	login := url.Values{
		"email": {"directory-owner@example.test"}, "password": {password}, "_token": {browser.csrf(ctx, t, "/panel/login")},
	}
	browser.request(ctx, t, http.MethodPost, "/panel/login", strings.NewReader(login.Encode()),
		"application/x-www-form-urlencoded", "", http.StatusSeeOther)
	if remote {
		grantInventory(t, browser, "/panel/settings/mcp-clients", password, true)
		seedRemoteProposals(ctx, t, panel, values)
		return
	}
	binary := os.Getenv("FLINT_TEST_STARTER_BIN")
	if !filepath.IsAbs(binary) {
		t.Fatal("MCP fixture requires the browser harness starter binary")
	}
	if commands {
		seedMCPCommands(ctx, t, panel, browser, binary, dir, password, mcpEnvironment(values))
		return
	}
	c := connectProposals(ctx, t, browser, binary, dir, "/panel", password, mcpEnvironment(values))
	c.submitProducts(t)
	c.submit(t, "cable-clip-001", c.product(t, "Cable Clip")["id"], map[string]string{"price": "90900"})
	c.submit(t, "signal-lamp-001", c.product(t, "Signal Lamp")["id"], map[string]string{"price": "199900"})
}

func seedRemoteProposals(ctx context.Context, t *testing.T, panel *flint.Panel, values map[string]string) {
	t.Helper()
	issued := time.Now().Unix()
	waitManagedMedia(t, "clock did not advance", func() bool { return time.Now().Unix() > issued })
	now := time.Now()
	identity := flintmcp.Identity{
		Issuer: values["FLINT_MCP_REMOTE_ISSUER"], Subject: "oauth-subject-fixture", ClientID: "inventory",
		Audience: []string{values["FLINT_MCP_REMOTE_URL"]}, Scopes: []string{"flint.read", "flint.propose"},
		IssuedAt: now, ExpiresAt: now.Add(15 * time.Minute),
	}
	open := func() *flintmcp.Reader {
		reader, err := ext.MCP(panel).OpenRemote(ctx, identity)
		if err != nil {
			t.Fatal(err)
		}
		return reader
	}
	lamp := map[string]any{"name": "Studio lamp", "price": "48900", "seller": "1"}
	if _, err := open().ProposeCreate(ctx, "demo-products", lamp, "studio-lamp-001"); err != nil {
		t.Fatal(err)
	}
	item := models.DemoProduct{SellerID: 1, Name: "Revocation sample", Price: 17500, Revision: 1}
	if err := model.Create(ctx, &item); err != nil {
		t.Fatal(err)
	}
	for name, price := range map[string]string{
		"Desk Mat": "129900", "Cable Clip": "90900", "Signal Lamp": "199900", item.Name: "20900",
	} {
		row, err := model.Query[models.DemoProduct]().WhereEq("name", name).First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		id := strconv.FormatInt(row.ID, 10)
		if _, err = open().ProposeUpdate(ctx, "demo-products", id, map[string]any{"price": price}, "price-"+id); err != nil {
			t.Fatal(err)
		}
	}
}

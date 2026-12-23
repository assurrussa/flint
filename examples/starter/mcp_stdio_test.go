package main

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	flintmcp "github.com/assurrussa/flint/mcp"
	"github.com/assurrussa/flint/resource"
)

const keySettings = "/admin/settings/mcp-keys"

var (
	mcpStarterOnce   sync.Once
	mcpStarterBinDir string
	mcpStarterBin    string
	errMCPStarter    error
)

const mcpCommand = "flint:mcp"

func TestStarterMCPStdio(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	binary := mcpTestBinary(t, dir)
	browser, env, setMCPUse := mcpBrowser(t, dir, false)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	browser.request(ctx, t, http.MethodGet, "/admin/demo-products/create", nil, "", "", http.StatusForbidden)
	csrf := browser.csrf(ctx, t, keySettings)
	body := `{"name":"Local reader","resources":["demo-orders","demo-products"],"current":"` + browserPassword + `"}`
	data := browser.request(ctx, t, http.MethodPost, keySettings, strings.NewReader(body), "application/json", csrf, http.StatusOK)
	var issued struct {
		Token string `json:"token"`
		Key   struct {
			RevokeURL string `json:"revokeUrl"`
		} `json:"key"`
	}
	if err := json.Unmarshal(data, &issued); err != nil || issued.Token == "" || issued.Key.RevokeURL == "" {
		t.Fatal("key issuance did not return a one-time token and revocation URL")
	}
	// Use a noisy host logging configuration to catch any contamination
	// of stdout, including the framework's command completion message.
	var diagnostics bytes.Buffer
	cmd := exec.CommandContext(ctx, binary, mcpCommand) // #nosec G204 G702 -- local starter test build.
	cmd.Dir, cmd.Stderr = dir, &diagnostics
	cmd.Env = slices.Concat(env, []string{"LOG_CHANNEL=stdout", "LOG_LEVEL=debug", "FLINT_MCP_TOKEN=" + issued.Token})
	checkMCPStart(ctx, t, binary, dir, env, cmd.Env)
	if runtime.GOOS != "windows" {
		checkMCPInterrupt(ctx, t, binary, dir, mcpCommand, cmd.Env)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "starter-test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("MCP initialization failed: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	checkMCPDemo(ctx, t, session)
	verifyMCPOrderSummary(ctx, t, browser, binary, dir, env)
	setMCPUse(false)
	checkMCPCatalogDenied(ctx, t, session, "forbidden")
	setMCPUse(true)
	checkMCPDemo(ctx, t, session)
	browser.request(ctx, t, http.MethodPost, issued.Key.RevokeURL, strings.NewReader("{}"), "application/json", csrf, http.StatusOK)
	checkMCPCatalogDenied(ctx, t, session, "unauthenticated")
	if err := session.Close(); err != nil || !cmd.ProcessState.Success() {
		t.Fatalf("MCP did not exit cleanly on EOF: %v", err)
	}
	if strings.Contains(diagnostics.String(), issued.Token) || strings.Contains(diagnostics.String(), "Desk Mat") ||
		!strings.Contains(diagnostics.String(), "tool=flint_catalog") {
		t.Fatal("unexpected MCP diagnostics")
	}
}

func checkMCPCatalogDenied(ctx context.Context, t *testing.T, session *mcp.ClientSession, code string) {
	t.Helper()
	reply, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "flint_catalog"})
	if err != nil || !reply.IsError || reply.StructuredContent != nil || len(reply.Content) != 1 {
		t.Fatalf("revocation not enforced on the established connection: %v", err)
	}
	if text, ok := reply.Content[0].(*mcp.TextContent); !ok || text.Text != code {
		t.Fatalf("expected only %q after revocation", code)
	}
}

func checkMCPStart(ctx context.Context, t *testing.T, binary, dir string, env, withToken []string) {
	t.Helper()
	// Laravel exports the application's .env before dispatching the command.
	// A value there must not count as a secret supplied by the MCP launcher.
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("FLINT_MCP_TOKEN=placeholder\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	list := exec.CommandContext(ctx, binary, "list") // #nosec G204 G702 -- local starter test build.
	list.Dir, list.Env = dir, slices.Concat(env, []string{"FLINT_MCP=false"})
	if output, err := list.Output(); err != nil || slices.Contains(strings.Fields(string(output)), mcpCommand) {
		t.Fatalf("disabled MCP command discovery: %v", err)
	}
	for _, tc := range []struct {
		name  string
		env   []string
		input string
	}{
		{"missing key", slices.Concat(env, []string{"FLINT_STARTER_VIDEO=true", "LOG_LEVEL=warn"}), ""},
		{"invalid key", slices.Concat(env, []string{"FLINT_MCP_TOKEN=bad"}), ""},
		{"oversized frame", withToken, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"x":"` +
			strings.Repeat("x", 64<<10) + `"}}` + "\n"},
	} {
		cmd := exec.CommandContext(ctx, binary, mcpCommand) // #nosec G204 G702 -- local starter test build.
		cmd.Dir, cmd.Env, cmd.Stdin = dir, tc.env, strings.NewReader(tc.input)
		var diagnostics bytes.Buffer
		cmd.Stderr = &diagnostics
		if output, err := cmd.Output(); err == nil || len(output) != 0 || ctx.Err() != nil {
			t.Fatalf("%s did not cause a clean refusal: stdout %d bytes, err %v", tc.name, len(output), err)
		}
		if tc.name == "missing key" && !strings.Contains(diagnostics.String(), "FLINT_MCP_TOKEN") {
			t.Fatal("the missing key diagnostic was lost with video enabled")
		}
	}
}

// Keep stdin open while signalling the video-enabled starter. Laravel should
// cancel the long-running command and report its normal interrupt exit code.
func checkMCPInterrupt(ctx context.Context, t *testing.T, binary, dir, command string, env []string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, command) // #nosec G204 G702 -- local starter test build.
	cmd.Dir, cmd.Env = dir, slices.Concat(env, []string{"FLINT_STARTER_VIDEO=true"})
	client := mcp.NewClient(&mcp.Implementation{Name: "interrupt-test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	if err = cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	_ = session.Wait()
	if ctx.Err() != nil || cmd.ProcessState.ExitCode() != 130 {
		t.Fatalf("expected Laravel interrupt exit, got %v (%v)", cmd.ProcessState, ctx.Err())
	}
}

func TestMain(m *testing.M) {
	code := m.Run()
	if mcpStarterBinDir != "" {
		_ = os.RemoveAll(mcpStarterBinDir)
	}
	os.Exit(code)
}

func mcpTestBinary(t *testing.T, _ string) string {
	t.Helper()
	if binary := os.Getenv("FLINT_TEST_STARTER_BIN"); binary != "" {
		path, err := filepath.Abs(binary)
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	mcpStarterOnce.Do(func() {
		dir, err := os.MkdirTemp("", "flint-starter-mcp-bin-*")
		if err != nil {
			errMCPStarter = err
			return
		}
		mcpStarterBinDir = dir
		path := filepath.Join(dir, "flint-starter")
		build := exec.CommandContext(t.Context(), "go", "build", "-o", path, ".") // #nosec G204 -- private test directory.
		if out, err := build.CombinedOutput(); err != nil {
			errMCPStarter = err
			_ = os.RemoveAll(dir)
			mcpStarterBinDir = ""
			t.Logf("build starter output:\n%s", out)
			return
		}
		mcpStarterBin = path
	})
	if errMCPStarter != nil {
		t.Fatalf("build starter: %v", errMCPStarter)
	}
	return mcpStarterBin
}

func mcpBrowser(t *testing.T, dir string, proposals bool) (managedTestBrowser, []string, func(bool)) {
	t.Helper()
	var app *laravel.App
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { app.ServeHTTP(w, r) }))
	t.Cleanup(server.Close)
	origin := "http://" + server.Listener.Addr().String()
	values := map[string]string{
		"APP_BASE_PATH": dir, "APP_URL": origin, "APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
		"DATABASE_URL": "sqlite:" + filepath.Join(dir, "mcp.sqlite"), "BCRYPT_ROUNDS": "4",
		"FLINT_TABLE_PREFIX": "cli_", "FLINT_MCP": "true", "FLINT_STARTER_VIDEO": "false",
		"FLINT_MCP_PROPOSALS": strconv.FormatBool(proposals), "FLINT_DEMO_AUDIT": "true",
		"FLINT_DEMO_MESSAGES": "false", "FLINT_DEMO_PRODUCT_UPLOADS": "false", "FLINT_BACKGROUND_OPERATIONS": "false",
	}
	env := config.NewEnv(values)
	extras, err := optionalMCP(env, nil)
	if err != nil {
		t.Fatal(err)
	}
	options, panel := bootstrap.BuildWithExtras(env, bootstrap.DemoVideo{}, extras)
	setup := laraveltest.New(t, options)
	if !slices.Contains(strings.Fields(setup.Command("list").AssertSuccessful().Stdout), mcpCommand) {
		t.Fatal("missing personal MCP command")
	}
	setup.Command("migrate --force").AssertSuccessful()
	setup.Command("db:seed demo-catalog --force").AssertSuccessful()
	// signInManagedBrowser uses the second address. Only the first account is an owner.
	const owner, reader = "mcp-owner@example.test", "video-owner@example.test"
	for _, email := range []string{owner, reader} {
		setup.Command("flint:admin:create "+email, laraveltest.Answer("Administrator password", browserPassword),
			laraveltest.Answer("Repeat the administrator password", browserPassword)).AssertSuccessful()
	}
	app, err = laravel.New(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	ctx := app.Context(t.Context())
	startManagedPanelRuntime(ctx, t, panel)
	setMCPUse := mcpReaderRole(panelstore.WithPrefix(ctx, values["FLINT_TABLE_PREFIX"]), t, panel, owner, reader, proposals)
	return signInManagedBrowser(t, ctx, server, origin), mcpEnvironment(values), setMCPUse
}

func mcpEnvironment(values map[string]string) []string {
	child := make([]string, 0, len(values))
	for key, value := range values {
		child = append(child, key+"="+value)
	}
	return child
}

func mcpReaderRole(ctx context.Context, t *testing.T, p *flint.Panel, owner, reader string, proposals bool) func(bool) {
	t.Helper()
	principal := func(email string) flint.Principal {
		t.Helper()
		account, err := adminauth.FindEmail(ctx, email)
		if err != nil {
			t.Fatal(err)
		}
		return flint.Principal{Namespace: panel.AdminNamespace, Subject: strconv.FormatInt(account.ID, 10)}
	}
	manager, member := flint.WithPrincipal(ctx, principal(owner)), principal(reader)
	generation := p.Access().Status().Generation
	change := func(input flint.AccessChange) {
		t.Helper()
		input.ExpectedGeneration = generation
		next, err := p.Access().Change(manager, input)
		if err != nil {
			t.Fatalf("%s: %v", input.Operation, err)
		}
		generation = next
	}
	change(flint.AccessChange{Operation: flint.AccessAddMember, Principal: member})
	const role = "mcp-reader"
	setMCPUse := func(enabled bool) {
		t.Helper()
		grants := []string{
			flint.ResourcePermission("demo-orders", resource.List), flint.ResourcePermission("demo-products", resource.List),
			flint.ResourcePermission("demo-sellers", resource.List),
		}
		if enabled {
			grants = append(grants, flintmcp.Use, flintmcp.Summary)
		}
		if proposals {
			grants = append(grants, flintmcp.Propose, flint.ResourcePermission("demo-products", resource.Create),
				flint.ResourcePermission("demo-products", resource.Update))
		}
		change(flint.AccessChange{Operation: flint.AccessPutRole, Role: flint.AccessRole{ID: role, Name: role, Permissions: grants}})
	}
	setMCPUse(true)
	change(flint.AccessChange{Operation: flint.AccessAssignRole, Assignment: flint.AccessAssignment{
		Principal: member, RoleID: role,
	}})
	// Only the first browser visit needs the web snapshot. The CLI must see each later commit immediately.
	waitManagedMedia(t, "reader grants were not published", func() bool { return p.Access().Status().Generation >= generation })
	return setMCPUse
}

func checkMCPDemo(ctx context.Context, t *testing.T, session *mcp.ClientSession) {
	t.Helper()
	tools, err := session.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 3 {
		t.Fatalf("MCP tools/list: %v", err)
	}
	catalog := callMCP(ctx, t, session, "flint_catalog", nil)
	if !bytes.Contains(catalog, []byte("demo-orders")) || !bytes.Contains(catalog, []byte("demo-products")) ||
		bytes.Contains(catalog, []byte("demo-sellers")) {
		t.Fatal("unexpected MCP catalog")
	}
	query := map[string]any{
		"resource": "demo-orders", "filters": map[string]string{"fulfillment": "pickup"},
		"sort": map[string]string{"key": "id", "direction": "descending"},
	}
	orders := mcpItems(ctx, t, session, query)
	if len(orders) != 1 {
		t.Fatalf("got %d pickup orders, want 1", len(orders))
	}
	row := orders[0]
	if len(row) != 3 || row["id"] == "" || row["total"] != "360000" || row["status"] == "" {
		t.Fatal("unexpected order fields")
	}
	lookup := map[string]string{"resource": "demo-orders", "id": row["id"]}
	var order map[string]string
	if err := json.Unmarshal(callMCP(ctx, t, session, "flint_read_record", lookup), &order); err != nil ||
		len(order) != 4 || order["id"] != row["id"] || order["total"] != row["total"] || order["fulfillment"] != "Pickup" {
		t.Fatalf("unexpected order detail: %v", err)
	}
	checkMCPProducts(ctx, t, session)
}

func checkMCPProducts(ctx context.Context, t *testing.T, session *mcp.ClientSession) {
	t.Helper()
	query := map[string]string{"resource": "demo-products"}
	var product map[string]string
	for _, row := range mcpItems(ctx, t, session, query) {
		if len(row) != 3 || row["id"] == "" || row["name"] == "" || row["price"] == "" {
			t.Fatal("unexpected product projection")
		}
		if row["name"] == "Desk Mat" {
			product = row
		}
	}
	if product["price"] != "150000" {
		t.Fatal("missing seeded product or unexpected price")
	}
	query["id"] = product["id"]
	var detail map[string]string
	data := callMCP(ctx, t, session, "flint_read_record", query)
	if err := json.Unmarshal(data, &detail); err != nil || !maps.Equal(detail, product) {
		t.Fatalf("unexpected product detail: %v", err)
	}
}

func mcpItems(ctx context.Context, t *testing.T, session *mcp.ClientSession, query any) []map[string]string {
	t.Helper()
	var page struct {
		Items []map[string]string `json:"items"`
	}
	if err := json.Unmarshal(callMCP(ctx, t, session, "flint_list_records", query), &page); err != nil {
		t.Fatal(err)
	}
	return page.Items
}

func callMCP(ctx context.Context, t *testing.T, session *mcp.ClientSession, name string, args any) []byte {
	t.Helper()
	reply, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil || reply.IsError || len(reply.Content) != 1 {
		t.Fatalf("%s failed: %v", name, err)
	}
	text, ok := reply.Content[0].(*mcp.TextContent)
	structured, err := json.Marshal(reply.StructuredContent)
	if !ok || err != nil || text.Text != string(structured) {
		t.Fatalf("%s returned inconsistent representations", name)
	}
	return structured
}

func verifyMCPOrderSummary(ctx context.Context, t *testing.T, browser managedTestBrowser, binary, dir string, env []string) {
	t.Helper()
	body := `{"name":"Order summary","resources":["demo-orders"],"summary":["demo-orders"],"current":"` + browserPassword + `"}`
	data := browser.request(ctx, t, http.MethodPost, keySettings, strings.NewReader(body),
		"application/json", browser.csrf(ctx, t, keySettings), http.StatusOK)
	var key struct {
		Token string `json:"token"`
	}
	if json.Unmarshal(data, &key) != nil || key.Token == "" {
		t.Fatal("missing summary key")
	}
	session := proposalSession(ctx, t, binary, dir, env, key.Token)
	for status, want := range map[string]string{"draft": "360000", "completed": "0"} {
		args := map[string]any{"resource": "demo-orders", "filters": map[string]string{"fulfillment": "pickup", "status": status}}
		result := callMCP(ctx, t, session, "flint_summary", args)
		var summary flintmcp.SummaryResult
		if json.Unmarshal(result, &summary) != nil || summary.Sums["total"] != want ||
			summary.Count != map[string]int64{"draft": 1, "completed": 0}[status] {
			t.Fatalf("wrong %s summary %s", status, result)
		}
	}
}

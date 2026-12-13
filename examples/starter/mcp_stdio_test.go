package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
)

const keySettings = "/admin/settings/mcp-keys"

const mcpCommand = "flint:mcp"

func TestStarterMCPStdio(t *testing.T) {
	dir := t.TempDir()
	binary := mcpTestBinary(t, dir)
	browser, env := mcpBrowser(t, dir)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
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
		checkMCPInterrupt(ctx, t, binary, dir, cmd.Env)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "starter-test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("MCP initialization failed: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	checkMCPDemo(ctx, t, session)
	browser.request(ctx, t, http.MethodPost, issued.Key.RevokeURL, strings.NewReader("{}"), "application/json", csrf, http.StatusOK)
	reply, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "flint_catalog"})
	if err != nil || !reply.IsError || reply.StructuredContent != nil {
		t.Fatalf("revocation not enforced on the established connection: %v", err)
	}
	if err := session.Close(); err != nil || !cmd.ProcessState.Success() {
		t.Fatalf("MCP did not exit cleanly on EOF: %v", err)
	}
	if strings.Contains(diagnostics.String(), issued.Token) || strings.Contains(diagnostics.String(), "Desk Mat") ||
		!strings.Contains(diagnostics.String(), "tool=flint_catalog") {
		t.Fatal("unexpected MCP diagnostics")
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
	if output, err := list.Output(); err != nil || bytes.Contains(output, []byte(mcpCommand)) {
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
func checkMCPInterrupt(ctx context.Context, t *testing.T, binary, dir string, env []string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, mcpCommand) // #nosec G204 G702 -- local starter test build.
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

func mcpTestBinary(t *testing.T, dir string) string {
	t.Helper()
	if binary := os.Getenv("FLINT_TEST_STARTER_BIN"); binary != "" {
		path, err := filepath.Abs(binary)
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	path := filepath.Join(dir, "flint-starter")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", path, ".") // #nosec G204 -- private test directory.
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build starter: %v\n%s", err, out)
	}
	return path
}

func mcpBrowser(t *testing.T, dir string) (managedTestBrowser, []string) {
	t.Helper()
	var app *laravel.App
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { app.ServeHTTP(w, r) }))
	t.Cleanup(server.Close)
	origin := "http://" + server.Listener.Addr().String()
	values := map[string]string{
		"APP_BASE_PATH": dir, "APP_URL": origin, "APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
		"DATABASE_URL": "sqlite:" + filepath.Join(dir, "mcp.sqlite"), "BCRYPT_ROUNDS": "4",
		"FLINT_TABLE_PREFIX": "cli_", "FLINT_MCP": "true", "FLINT_STARTER_VIDEO": "false",
		"FLINT_DEMO_MESSAGES": "false", "FLINT_DEMO_PRODUCT_UPLOADS": "false", "FLINT_BACKGROUND_OPERATIONS": "false",
	}
	env := config.NewEnv(values)
	options, panel := bootstrap.BuildWithExtras(env, bootstrap.DemoVideo{}, optionalMCP(env))
	setup := laraveltest.New(t, options)
	setup.Command("list").AssertSuccessful().AssertOutputContains(mcpCommand)
	setup.Command("migrate --force").AssertSuccessful()
	setup.Command("db:seed demo-catalog --force").AssertSuccessful()
	setup.Command("flint:admin:create video-owner@example.test", laraveltest.Answer("Administrator password", browserPassword),
		laraveltest.Answer("Repeat the administrator password", browserPassword)).AssertSuccessful()
	var err error
	app, err = laravel.New(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	ctx := app.Context(t.Context())
	startManagedPanelRuntime(ctx, t, panel)
	child := make([]string, 0, len(values))
	for key, value := range values {
		child = append(child, key+"="+value)
	}
	return signInManagedBrowser(t, ctx, server, origin), child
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
	const list = "flint_list_records"
	var orders struct {
		Items []map[string]string `json:"items"`
	}
	if err := json.Unmarshal(callMCP(ctx, t, session, list, query), &orders); err != nil || len(orders.Items) != 1 {
		t.Fatalf("pickup order list: %v", err)
	}
	row := orders.Items[0]
	if len(row) != 3 || row["id"] == "" || row["total"] != "360000" || row["status"] == "" {
		t.Fatal("unexpected order fields")
	}
	lookup := map[string]string{"resource": "demo-orders", "id": row["id"]}
	var order map[string]string
	if err := json.Unmarshal(callMCP(ctx, t, session, "flint_read_record", lookup), &order); err != nil ||
		len(order) != 4 || order["id"] != row["id"] || order["total"] != row["total"] || order["fulfillment"] != "Pickup" {
		t.Fatalf("unexpected order detail: %v", err)
	}
	products := callMCP(ctx, t, session, list, map[string]string{"resource": "demo-products"})
	if !bytes.Contains(products, []byte("Desk Mat")) || bytes.Contains(products, []byte("Northwind Works")) {
		t.Fatal("unexpected product projection")
	}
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

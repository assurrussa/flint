package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/ext"
	flintmcp "github.com/assurrussa/flint/integrations/mcp"
	coremcp "github.com/assurrussa/flint/mcp"
	"github.com/assurrussa/flint/resource"
)

func developerEnvironment(dir, token string) map[string]string {
	digest := sha256.Sum256([]byte(token))
	return map[string]string{
		"APP_BASE_PATH": dir, "APP_URL": "https://panel.example", "APP_ENV": "local", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
		"DATABASE_URL":  "sqlite:" + filepath.Join(dir, "empty.sqlite"),
		"FLINT_MCP_DEV": "true", "FLINT_MCP_DEV_TOKEN_SHA256": hex.EncodeToString(digest[:]),
		"LOG_CHANNEL": "stdout", "LOG_LEVEL": "debug",
	}
}

func TestStarterDeveloperMCP(t *testing.T) {
	t.Parallel()
	binary := mcpTestBinary(t, t.TempDir())
	token := strings.Repeat("a2", 32)
	// Run discovery before the timed sessions. Starting several processes
	// from a newly linked executable can exhaust the interrupt probe's
	// deadline before the MCP handshake even begins.
	t.Run("discovery", func(t *testing.T) {
		checkDeveloperDiscovery(t, binary, token)
	})
	t.Run("refusals", func(t *testing.T) {
		t.Parallel()
		checkDeveloperRefusals(t, binary, token)
	})
	for _, tc := range []struct {
		name, client         string
		independent, catalog bool
	}{
		{"independent", "react", true, true},
		{"host", "vue", false, true},
		{"client only", "vue", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			values := developerEnvironment(dir, token)
			values["FLINT_MCP_DEV_TOKEN"] = token
			values["FLINT_CLIENT"] = tc.client
			values["FLINT_DEMO_CATALOG"] = strconv.FormatBool(tc.catalog)
			values["FLINT_INDEPENDENT_AUTH"] = strconv.FormatBool(tc.independent)
			checkDeveloperSession(t, binary, dir, values, tc.catalog, tc.independent)
		})
	}
}

func checkDeveloperDiscovery(t *testing.T, binary, token string) {
	t.Helper()
	dir := t.TempDir()
	// List without supplying either launcher credential. Match whole names
	// because the personal command is a prefix of the developer command.
	for _, tc := range []struct{ personal, developer, remote bool }{
		{}, {developer: true}, {personal: true}, {remote: true, developer: true}, {true, true, true},
	} {
		env := developerEnvironment(dir, token)
		if tc.remote {
			maps.Copy(env, remoteEnv("https://panel.example/mcp", "https://issuer.example"))
		}
		if !tc.developer {
			delete(env, "FLINT_MCP_DEV")
			env["FLINT_MCP_DEV_TOKEN_SHA256"] = "ignored"
		}
		env["FLINT_MCP"] = strconv.FormatBool(tc.personal)
		cmd := exec.CommandContext(t.Context(), binary, "list") // #nosec G204 G702 -- local starter test build.
		cmd.Dir, cmd.Env = dir, mcpEnvironment(env)
		out, err := cmd.CombinedOutput()
		words := strings.Fields(string(out))
		if err != nil || slices.Contains(words, mcpCommand) != tc.personal ||
			slices.Contains(words, developerMCPCommand) != tc.developer {
			t.Fatalf("unexpected MCP command discovery for %+v: %v\n%s", tc, err, out)
		}
	}
}

func checkDeveloperRefusals(t *testing.T, binary, token string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("FLINT_MCP_DEV_TOKEN="+token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := developerEnvironment(dir, token)
	digest := sha256.Sum256([]byte(strings.Repeat("x", 64)))
	for _, tc := range []struct {
		name, command string
		override      map[string]string
	}{
		{"dotenv only", developerMCPCommand, map[string]string{"FLINT_MCP_DEV_TOKEN": ""}},
		{"personal key variable", developerMCPCommand, map[string]string{"FLINT_MCP_DEV_TOKEN": "", "FLINT_MCP_TOKEN": token}},
		{"incorrect key", developerMCPCommand, map[string]string{"FLINT_MCP_DEV_TOKEN": strings.Repeat("01", 32)}},
		{"wrong type", developerMCPCommand, map[string]string{
			"FLINT_MCP_DEV_TOKEN": strings.Repeat("x", 64), "FLINT_MCP_DEV_TOKEN_SHA256": hex.EncodeToString(digest[:]),
		}},
		{"missing fingerprint", developerMCPCommand, map[string]string{"FLINT_MCP_DEV_TOKEN_SHA256": ""}},
		{"short fingerprint", developerMCPCommand, map[string]string{"FLINT_MCP_DEV_TOKEN_SHA256": "a3"}},
		{"malformed fingerprint", developerMCPCommand, map[string]string{"FLINT_MCP_DEV_TOKEN_SHA256": "no-hex"}},
		{"nonlocal", developerMCPCommand, map[string]string{"APP_ENV": "production"}},
		{"implicit local", developerMCPCommand, map[string]string{"APP_ENV": ""}},
		{"developer key on personal command", mcpCommand, map[string]string{"FLINT_MCP": "true"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values := maps.Clone(env)
			values["FLINT_MCP_DEV_TOKEN"] = token
			for key, value := range tc.override {
				if value == "" {
					delete(values, key)
				} else {
					values[key] = value
				}
			}
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, binary, tc.command) // #nosec G204 G702 -- local starter test build.
			var diagnostics bytes.Buffer
			cmd.Dir, cmd.Env, cmd.Stderr = dir, mcpEnvironment(values), &diagnostics
			out, err := cmd.Output()
			if err == nil || len(out) != 0 || ctx.Err() != nil || strings.Contains(diagnostics.String(), token) ||
				strings.Contains(diagnostics.String(), env["FLINT_MCP_DEV_TOKEN_SHA256"]) {
				t.Fatalf("expected secret-free refusal, got %d stdout bytes and %v", len(out), err)
			}
		})
	}
}

func checkDeveloperSession(t *testing.T, binary, dir string, values map[string]string, catalog, editable bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	var diagnostics bytes.Buffer
	cmd := exec.CommandContext(ctx, binary, developerMCPCommand) // #nosec G204 G702 -- local starter test build.
	cmd.Dir, cmd.Env, cmd.Stderr = dir, mcpEnvironment(values), &diagnostics
	if runtime.GOOS != "windows" && catalog && editable {
		checkMCPInterrupt(ctx, t, binary, dir, developerMCPCommand, cmd.Env)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "developer-test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("developer startup without migrations failed: %v", err)
	}
	defer func() { _ = session.Close() }()
	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, len(tools.Tools))
	for i, tool := range tools.Tools {
		got[i] = tool.Name
	}
	slices.Sort(got)
	want := []string{"flint_dev_client_contract"}
	if catalog {
		want = []string{"flint_dev_catalog", "flint_dev_client_contract", "flint_dev_describe_resource"}
		checkDeveloperProducts(ctx, t, session, editable)
	} else {
		checkDeveloperUnavailable(ctx, t, session, "flint_dev_catalog", nil)
	}
	checkDeveloperUnavailable(ctx, t, session, "flint_list_records", map[string]string{"resource": "demo-products"})
	checkDeveloperUnavailable(ctx, t, session, "flint_dev_describe_resource", map[string]string{"resource": "demo-orders"})
	if !slices.Equal(got, want) {
		t.Fatalf("developer tools %v, want %v", got, want)
	}
	var contract coremcp.DeveloperClientContract
	if err := json.Unmarshal(callMCP(ctx, t, session, "flint_dev_client_contract", nil), &contract); err != nil ||
		string(contract.Client) != values["FLINT_CLIENT"] || contract.Contract == 0 ||
		!slices.Contains(contract.Pages, "Flint/Resources/Form") {
		t.Fatalf("unexpected developer client contract: %v", err)
	}
	if err := session.Close(); err != nil || !cmd.ProcessState.Success() {
		t.Fatalf("developer MCP did not exit cleanly on EOF: %v", err)
	}
	if strings.Contains(diagnostics.String(), values["FLINT_MCP_DEV_TOKEN"]) ||
		strings.Contains(diagnostics.String(), values["FLINT_MCP_DEV_TOKEN_SHA256"]) {
		t.Fatal("developer credentials in diagnostics")
	}
}

func checkDeveloperUnavailable(ctx context.Context, t *testing.T, session *mcp.ClientSession, tool string, args any) {
	t.Helper()
	reply, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil || !reply.IsError || reply.StructuredContent != nil || len(reply.Content) != 1 {
		t.Fatalf("expected a clean denial from %s: %v", tool, err)
	}
	if content, ok := reply.Content[0].(*mcp.TextContent); !ok || content.Text != "not_found" {
		t.Fatalf("unexpected refusal for %s", tool)
	}
}

func checkDeveloperProducts(ctx context.Context, t *testing.T, session *mcp.ClientSession, editable bool) {
	t.Helper()
	var catalog struct {
		Resources []coremcp.DeveloperCatalogEntry `json:"resources"`
	}
	if err := json.Unmarshal(callMCP(ctx, t, session, "flint_dev_catalog", nil), &catalog); err != nil ||
		len(catalog.Resources) != 2 || catalog.Resources[0].Key != "demo-products" || catalog.Resources[1].Key != "demo-sellers" {
		t.Fatalf("unexpected developer catalog: %v", err)
	}
	var product coremcp.DeveloperResource
	data := callMCP(ctx, t, session, "flint_dev_describe_resource", map[string]string{"resource": "demo-products"})
	if err := json.Unmarshal(data, &product); err != nil || product.Key != "demo-products" || product.Versioned != editable {
		t.Fatalf("unexpected developer product description: %v", err)
	}
	if !bytes.Contains(data, []byte("seller.name")) || bytes.Contains(data, []byte("stores.name")) {
		t.Fatal("the developer should see only the allowed product relations")
	}
	if editable {
		checkProductDeveloperLayout(t, product)
	}
	for _, field := range product.Fields {
		if field.Key == "price" && field.Kind == "integer" && field.Currency == "RUB" && field.MinorUnits &&
			field.Update == editable && field.Create == editable {
			return
		}
	}
	t.Fatal("missing declared price field or unexpected edit capabilities")
}

func checkProductDeveloperLayout(t *testing.T, product coremcp.DeveloperResource) {
	t.Helper()
	p := product.Presentation
	if p.View != "drawer" || p.Create != "modal" || p.Edit != "page" || len(p.EditLayout.Tabs) != 2 ||
		p.TitleField != "name" || p.PreviewField != "photo" {
		t.Fatal("unexpected product editor presentation")
	}
	tab := p.EditLayout.Tabs[0]
	if tab.Key != "product" || len(tab.Fields) != 0 || len(tab.Sections) != 3 ||
		!slices.Equal(tab.Sections[0].Fields, []string{"name", "name_en"}) ||
		!slices.Equal(tab.Sections[1].Fields, []string{"price"}) ||
		!slices.Equal(tab.Sections[2].Fields, []string{"photo", "video"}) || !tab.Sections[2].Collapsible {
		t.Fatalf("unexpected name, price or media section in product tab: %+v", tab)
	}
	for _, field := range product.Fields {
		if field.Key == "seller" && field.Relation && field.Target == "demo-sellers" && field.Required {
			return
		}
	}
	t.Fatal("expected seller selector and permitted relation target")
}

func TestDeveloperMCPSellerRevocation(t *testing.T) {
	t.Parallel()
	access := flintmcp.DeveloperAccess{Subject: "product-editor", Resources: []string{"demo-products", "demo-sellers"}}
	revoke := false
	module := flintmcp.Developer().Resources(access.Resources...).
		Authorize(func(context.Context, string) (flintmcp.DeveloperAccess, error) {
			current := access
			if revoke {
				// Revoke only the linked target after the initial check of Describe.
				access.Resources = []string{"demo-products"}
			}
			return current, nil
		}).New()
	env := config.NewEnv(developerEnvironment(t.TempDir(), "fixture"))
	options, panel := bootstrap.BuildWithExtras(env, bootstrap.DemoVideo{}, []flint.Module{module})
	app, err := laravel.New(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	ctx := app.Context(t.Context())
	session, err := ext.MCP(panel).OpenDeveloper(ctx, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	revoke = true
	if d, err := session.Describe(ctx, "demo-products"); !errors.Is(err, resource.ErrNotFound) || d.Key != "" {
		t.Fatalf("released metadata after seller revocation: %v %v", d, err)
	}
	d, err := session.Describe(ctx, "demo-products")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(d)
	if err != nil || bytes.Contains(data, []byte("demo-sellers")) || bytes.Contains(data, []byte("seller.name")) {
		t.Fatalf("restricted seller metadata: %s %v", data, err)
	}
	for _, field := range d.Fields {
		if field.Key == "seller" && field.Relation && field.Target == "" {
			return
		}
	}
	t.Fatal("missing seller selector after revocation")
}

// Add orders only to this host. The executable's normal developer module
// continues to expose just products and sellers.
func TestDeveloperMCPOrderMetadata(t *testing.T) {
	t.Parallel()
	module := flintmcp.Developer().Resources("demo-orders", "demo-products", "demo-sellers").
		Authorize(func(context.Context, string) (flintmcp.DeveloperAccess, error) {
			return flintmcp.DeveloperAccess{Subject: "order-editor", Resources: []string{"demo-orders"}}, nil
		}).New()
	env := config.NewEnv(developerEnvironment(t.TempDir(), "fixture"))
	options, panel := bootstrap.BuildWithExtras(env, bootstrap.DemoVideo{}, []flint.Module{module})
	var queries atomic.Int64
	options.QueryListener = func(context.Context, db.ExecutedQuery) { queries.Add(1) }
	app, err := laravel.New(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	ctx := app.Context(t.Context())
	before := queries.Load()
	session, err := ext.MCP(panel).OpenDeveloper(ctx, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	order, err := session.Describe(ctx, "demo-orders")
	if err != nil {
		t.Fatal(err)
	}
	if queries.Load() != before {
		t.Fatal("reading application metadata queried the database")
	}
	if len(order.Repeaters) != 1 || order.Repeaters[0].Key != "items" {
		t.Fatal("missing order items")
	}
	var search bool
	for _, filter := range order.Filters {
		search = search || filter.Kind == "search"
	}
	if !search {
		t.Fatal("the explicit order search filter is missing")
	}
	items := order.Repeaters[0]
	if items.Min != 1 || items.Max != 100 || !items.Reorderable || len(items.Fields) != 4 {
		t.Fatal("missing order row constraints or fields")
	}
	checkOrderDeclarations(t, order)
}

func checkOrderDeclarations(t *testing.T, order coremcp.DeveloperResource) {
	t.Helper()
	var seller, address, total, product, price, amount bool
	for _, field := range order.Fields {
		switch field.Key {
		case "seller":
			seller = field.Relation && field.Target == ""
		case "address":
			address = field.ConditionalVisibility && field.ConditionalRequired
		case "total":
			total = field.Computed
		}
	}
	for _, field := range order.Repeaters[0].Fields {
		switch field.Key {
		case "product":
			product = field.Relation && field.Target == ""
		case "price":
			price = field.Computed && field.Currency == "RUB"
		case "amount":
			amount = field.Computed
		}
	}
	if !seller || !address || !total || !product || !price || !amount {
		t.Fatal("missing static relationship, conditional or computed field metadata")
	}
	data, err := json.Marshal(order)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"demo-sellers", "demo-products", "seller.name", "pickup", "delivery", "initialValues"} {
		if bytes.Contains(data, []byte(forbidden)) {
			t.Errorf("order metadata includes restricted value %q", forbidden)
		}
	}
}

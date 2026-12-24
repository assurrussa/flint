// The upgrade harness overlays this test onto both archived Starter modules.
// Each build uses that revision's own bootstrap, policies and HTTP test client.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/mcp"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/ext"
	"github.com/assurrussa/flint/resource"
)

const upgradeProduct = "demo-products"

func TestUpgradeMCP(t *testing.T) {
	dir := os.Getenv("APP_BASE_PATH")
	fd, err := strconv.Atoi(os.Getenv("FLINT_UPGRADE_MCP_FD"))
	if err != nil || fd < 3 || !filepath.IsAbs(dir) || !strings.HasPrefix(filepath.Base(dir), "flint-browser.") {
		t.Fatal("MCP checkpoint requires an isolated upgrade harness")
	}
	channel := os.NewFile(uintptr(fd), "upgrade-test-key")
	defer func() { _ = channel.Close() }()
	seed := os.Getenv("FLINT_UPGRADE_MCP_STAGE") == "seed"
	var app *laravel.App
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		app.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	origin := "http://" + server.Listener.Addr().String()
	env := config.ReadEnv(".").With(map[string]string{"APP_URL": origin, "FLINT_CLIENT_DIR": ""})
	modules, err := optionalMCP(env, nil)
	if err != nil || len(modules) == 0 {
		t.Fatal("missing Starter MCP configuration")
	}
	options, panel := bootstrap.BuildWithExtras(env, savedStarterMedia(), modules)
	if seed {
		laraveltest.New(t, options).Command("migrate --force").AssertSuccessful()
	}
	app, err = laravel.New(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	ctx := app.Context(t.Context())
	startManagedPanelRuntime(ctx, t, panel)
	server.Start()

	var token string
	if seed {
		token = issueUpgradeKey(ctx, t, origin)
		if _, err = channel.WriteString(token); err != nil {
			t.Fatal("cannot pass the one-time key to the upgrade harness")
		}
		issued := time.Now().Unix()
		waitManagedMedia(t, "clock did not advance", func() bool { return time.Now().Unix() > issued })
	} else {
		key, readErr := io.ReadAll(io.LimitReader(channel, 128))
		if readErr != nil || len(key) == 0 {
			t.Fatal("missing original key")
		}
		token = string(key)
	}
	local, err := ext.MCP(panel).Open(ctx, token)
	if err != nil {
		t.Fatal("original key no longer works", err)
	}
	// As in the Starter's remote proposal fixture, exercise the panel after
	// provider verification. No network request is made to the issuer.
	now := time.Now()
	remote, err := ext.MCP(panel).OpenRemote(ctx, mcp.Identity{
		Issuer: os.Getenv("FLINT_MCP_REMOTE_ISSUER"), Subject: "upgrade-subject", ClientID: "inventory",
		Audience: []string{os.Getenv("FLINT_MCP_REMOTE_URL")}, Scopes: []string{"flint.read", "flint.propose", "flint.write"},
		IssuedAt: now, ExpiresAt: now.Add(15 * time.Minute),
	})
	if err != nil {
		t.Fatal("original remote grant no longer works", err)
	}
	product := os.Getenv("FLINT_UPGRADE_PRODUCT")
	checkUpgradeAccess(ctx, t, local, product, true)
	checkUpgradeAccess(ctx, t, remote, product, false)
	change := map[string]any{"price": "129900"}
	_, err = remote.ProposeUpdate(ctx, upgradeProduct, product, change, "remote-denied")
	if !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("expected the original remote grant to deny proposals, got %v", err)
	}
	proposal, err := local.ProposeUpdate(ctx, upgradeProduct, product, change, "rc1-price-review")
	if err != nil || proposal.Status != "pending" || proposal.ProposalID == "" {
		t.Fatal("the price proposal must remain pending", err)
	}
	status, err := local.ProposalStatus(ctx, proposal.ProposalID)
	if err != nil || status.Status != "pending" || status.ProposalID != proposal.ProposalID {
		t.Fatal("expected the original pending proposal", err)
	}
	if !seed {
		if _, err = channel.WriteString("verified"); err != nil {
			t.Fatal("cannot confirm the replay")
		}
	}
}

func issueUpgradeKey(ctx context.Context, t *testing.T, origin string) string {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	browser := managedTestBrowser{&http.Client{
		Jar: jar, Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}, origin}
	const password = "directory-fixture-password"
	login := url.Values{
		"email": {"directory-owner@example.test"}, "password": {password}, "_token": {browser.csrf(ctx, t, "/panel/login")},
	}
	browser.request(ctx, t, http.MethodPost, "/panel/login", strings.NewReader(login.Encode()),
		"application/x-www-form-urlencoded", "", http.StatusSeeOther)
	const path = "/panel/settings/mcp-keys"
	body := `{"name":"Legacy inventory","resources":["demo-products"],"proposeUpdate":["demo-products"],"current":"` + password + `"}`
	data := browser.request(ctx, t, http.MethodPost, path, strings.NewReader(body),
		"application/json", browser.csrf(ctx, t, path), http.StatusOK)
	var issued struct {
		Token string `json:"token"`
	}
	if json.Unmarshal(data, &issued) != nil || issued.Token == "" {
		t.Fatal("old Starter did not issue a personal key")
	}
	grantInventory(t, browser, "/panel/settings/mcp-clients", password, false)
	return issued.Token
}

func checkUpgradeAccess(ctx context.Context, t *testing.T, reader *mcp.Reader, product string, propose bool) {
	t.Helper()
	entries, err := reader.Catalog(ctx)
	if err != nil || len(entries) != 1 || entries[0].Key != upgradeProduct || len(entries[0].ProposeCreate) != 0 {
		t.Fatal("unexpected resource or operation in the old grant", err)
	}
	fields := entries[0].ProposeUpdate
	if propose && (len(fields) != 1 || fields[0].Key != "price") || !propose && len(fields) != 0 {
		t.Fatal("old grant changed its proposal fields")
	}
	// RC1 has no command tool. Enabling commands for new grants must not
	// make it available to either of the existing readers.
	if cmd, ok := any(reader).(interface{ CommandTool() bool }); ok && cmd.CommandTool() {
		t.Fatal("old grant acquired direct write access")
	}
	row, err := reader.Read(ctx, upgradeProduct, product)
	if err != nil || len(row) != 3 || row["name"] != "Desk Mat" || row["price"] != "150000" {
		t.Fatal("read grant changed or a pending price proposal was applied", err)
	}
}

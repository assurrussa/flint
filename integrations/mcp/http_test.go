//nolint:testpackage // Exercise HTTP, the SDK and final authorization with an instrumented reader.
package flintmcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/resource"
)

const (
	resourceURL = "https://panel.example.com/api/mcp"
	issuerURL   = "https://auth.example.com"
)

func validIdentity() Identity {
	return Identity{
		Issuer: issuerURL, Subject: "member", ClientID: "inventory",
		Audience: []string{resourceURL}, Scopes: []string{readScope},
		IssuedAt: time.Now().Add(-time.Minute), ExpiresAt: time.Now().Add(time.Hour),
	}
}

func remoteSpec() RemoteSpec {
	return Remote(resourceURL).
		OAuth(issuerURL, func(context.Context, string) (Identity, error) { return validIdentity(), nil }).
		Accounts(func(context.Context, flint.Principal) (string, error) { return "member", nil }).
		Clients(Client("inventory", "Inventory assistant").Read("orders"))
}

func TestRemoteOptions(t *testing.T) {
	base := remoteSpec()
	if base.invalid || base.WithStdio().invalid || base.config.Stdio || !base.WithStdio().config.Stdio {
		t.Fatal("WithStdio did not preserve the original selection")
	}
	for _, bad := range []RemoteSpec{
		Remote(resourceURL), base.Accounts(nil), base.OAuth(issuerURL, base.verify),
		base.Clients(), base.Clients(Client("unknown", "duplicate declaration").Read("products")),
	} {
		if err := (remotePackage{spec: bad}).Register(nil); err == nil {
			t.Fatal("invalid remote registration accepted")
		}
	}
	for _, bad := range []string{
		"http://panel.example.com/mcp", "https://user@panel.example.com/mcp", resourceURL + "?token=",
		resourceURL + "#test", resourceURL + "/../mcp", "https://panel.example.com/{tenant}", "https://panel.example.com",
	} {
		s := base
		s.config.URL = bad
		if err := (remotePackage{spec: s}).Register(nil); err == nil {
			t.Fatalf("invalid resource URL accepted %q", bad)
		}
	}
	keys := []string{"products"}
	client := Client("inventory", "Inventory").Read(keys...)
	proposals := client.ProposeCreate(keys...).ProposeUpdate(keys...)
	local := base.WithStdioReadOnly(keys...)
	keys[0] = "orders"
	if client.client.Read[0] != "products" || !client.Read("orders").invalid {
		t.Fatal("invalid client read selections")
	}
	if proposals.invalid || client.client.ProposeCreate != nil || client.client.ProposeUpdate != nil ||
		proposals.client.ProposeCreate[0] != "products" || proposals.client.ProposeUpdate[0] != "products" {
		t.Fatal("client proposal selections changed after declaration")
	}
	if !client.ProposeCreate().invalid || !client.ProposeUpdate().invalid ||
		!proposals.ProposeCreate("other").invalid || !proposals.ProposeUpdate("other").invalid {
		t.Fatal("empty or duplicate proposal declaration")
	}
	if local.invalid || !local.config.Stdio || local.config.StdioReadOnly[0] != "products" || base.config.Stdio ||
		!base.WithStdioReadOnly().invalid || !local.WithStdio().invalid || !local.WithStdioReadOnly("products").invalid ||
		!base.WithStdio().WithStdioReadOnly("products").invalid {
		t.Fatal("invalid stdio selection")
	}
}

func TestRemoteProposalMetadata(t *testing.T) {
	spec := remoteSpec()
	if len(spec.scopes()) != 1 {
		t.Fatal("remote read-only module advertised additional scopes")
	}
	spec.config.Clients[0].ProposeUpdate = []string{"orders"}
	app := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{remotePackage{spec: spec}}})
	const metadata = "https://panel.example.com/.well-known/oauth-protected-resource/api/mcp"
	app.Get(metadata).AssertStatus(http.StatusOK).
		AssertJSONPath("scopes_supported.0", readScope).AssertJSONPath("scopes_supported.1", proposeScope)
	app.PostJSON(resourceURL, nil).AssertStatus(http.StatusUnauthorized).
		AssertHeader("WWW-Authenticate", `Bearer resource_metadata="`+metadata+`", scope="flint.read"`)
}

func TestRemoteMetadata(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{remotePackage{spec: remoteSpec()}}})
	client.Get("https://panel.example.com"+metadataPrefix+"/api/mcp").AssertStatus(http.StatusOK).
		AssertJSONPath("resource", resourceURL).AssertJSONPath("authorization_servers.0", issuerURL).
		AssertJSONPath("scopes_supported.0", readScope)
	client.Get(resourceURL).AssertStatus(http.StatusMethodNotAllowed)
	client.WithHeader("X-Forwarded-Proto", "https").Get("http://panel.example.com/api/mcp").AssertStatus(http.StatusForbidden)
	client.Get("https://other.example.com/api/mcp").AssertStatus(http.StatusForbidden)
	client.PostJSON("https://panel.example.com:8443/api/mcp", nil).AssertStatus(http.StatusForbidden)
	const metadata = "https://panel.example.com/.well-known/oauth-protected-resource/api/mcp"
	client.PostJSON(resourceURL, nil).AssertStatus(http.StatusUnauthorized).
		AssertHeader("WWW-Authenticate", `Bearer resource_metadata="`+metadata+`", scope="flint.read"`)
}

type remoteProbe struct {
	probe
	subject string
	denial  error
	checks  atomic.Int32
	listed  atomic.Int32
}

func (p *remoteProbe) RemoteGrantID() string { return "grant" }

func (p *remoteProbe) DiscloseProposalTools() { p.listed.Add(1) }

func (p *remoteProbe) ProposalScopeRequired(operation, key string) bool {
	return operation == "status" && (p.create || p.update) && key == "" ||
		key == "products" && (operation == "create" && p.create || operation == "update" && p.update)
}

func (p *remoteProbe) CheckRemote(context.Context) error {
	p.checks.Add(1)
	return p.denial
}

func (p *remoteProbe) Read(ctx context.Context, key, id string) (map[string]any, error) {
	data, err := p.probe.Read(ctx, key, id)
	if err == nil {
		data["subject"] = p.subject
	}
	return data, err
}

func testEndpoint(t *testing.T, p *remoteProbe) *endpoint {
	t.Helper()
	u, err := httpsURL(resourceURL)
	if err != nil {
		t.Fatal(err)
	}
	e := newEndpoint(remoteSpec(), u)
	e.open = func(context.Context, Identity) (remoteReader, error) { return p, nil }
	return e
}

func remoteRequest(t *testing.T, body string) *http.Request {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, resourceURL, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer token")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Mcp-Protocol-Version", protocol)
	req.Header.Set("Mcp-Method", "tools/call")
	req.Header.Set("Mcp-Name", readTool)
	return req
}

func TestRemoteDenials(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*Identity)
		fault  error
		status int
	}{
		{"invalid", nil, errors.Join(ErrInvalidToken, errors.New(privateValue)), 401},
		{"outage", nil, errors.New(privateValue), 503},
		{"issuer", func(id *Identity) { id.Issuer += "/other" }, nil, 401},
		{"audience", func(id *Identity) { id.Audience = []string{issuerURL} }, nil, 401},
		{"subject", func(id *Identity) { id.Subject = "" }, nil, 401},
		{"client", func(id *Identity) { id.ClientID = "other" }, nil, 403},
		{"expired", func(id *Identity) { id.ExpiresAt = time.Now() }, nil, 401},
		{"future", func(id *Identity) { id.IssuedAt = time.Now().Add(time.Minute) }, nil, 401},
		{"scope", func(id *Identity) { id.Scopes = nil }, nil, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := testEndpoint(t, nil)
			e.verify = func(context.Context, string) (Identity, error) {
				id := validIdentity()
				if tc.mutate != nil {
					tc.mutate(&id)
				}
				return id, tc.fault
			}
			e.open = func(context.Context, Identity) (remoteReader, error) {
				t.Fatal("denied user reached panel")
				return nil, access.ErrDenied
			}
			w := httptest.NewRecorder()
			e.ServeHTTP(w, remoteRequest(t, "{}"))
			if w.Code != tc.status || strings.Contains(w.Body.String(), privateValue) {
				t.Fatalf("unexpected denial %d %s", w.Code, w.Body.String())
			}
			challenge := w.Header().Get("WWW-Authenticate")
			if (tc.status == 401 || tc.name == "scope") != strings.Contains(challenge, "resource_metadata=") ||
				(tc.name == "scope") != strings.Contains(challenge, "insufficient_scope") {
				t.Fatalf("wrong OAuth challenge %q", challenge)
			}
		})
	}
}

func TestRemoteHeaderAndProtocol(t *testing.T) {
	p := new(remoteProbe)
	e := testEndpoint(t, p)
	for _, tc := range []struct {
		name   string
		change func(*http.Request)
		status int
	}{
		{"GET", func(r *http.Request) { r.Method = http.MethodGet }, 405},
		{"DELETE", func(r *http.Request) { r.Method = http.MethodDelete }, 405},
		{"cookie", func(r *http.Request) { r.Header.Del("Authorization"); r.Header.Set("Cookie", "admin=token") }, 401},
		{"local", func(r *http.Request) { r.Header.Set("Authorization", "Bearer flint_mcp_example") }, 401},
		{"duplicate bearer", func(r *http.Request) { r.Header.Add("Authorization", "Bearer token2") }, 401},
		{"query", func(r *http.Request) { r.URL.RawQuery = "access_token=token" }, 400},
		{"origin", func(r *http.Request) { r.Header.Set("Origin", "https://other.example.com") }, 403},
		{"empty origin", func(r *http.Request) { r.Header.Set("Origin", "") }, 403},
		{"version", func(r *http.Request) { r.Header.Del("Mcp-Protocol-Version") }, 400},
		{"legacy", func(r *http.Request) { r.Header.Set("Mcp-Protocol-Version", "2025-11-25") }, 400},
		{"method", func(r *http.Request) { r.Header.Set("Mcp-Method", "subscriptions/listen") }, 400},
		{"header mismatch", func(r *http.Request) { r.Header.Set("Mcp-Name", privateValue) }, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := remoteRequest(t, readMessage)
			tc.change(r)
			w := httptest.NewRecorder()
			e.ServeHTTP(w, r)
			if w.Code != tc.status || strings.Contains(w.Body.String(), privateValue) {
				t.Fatalf("wrong response %d %s", w.Code, w.Body.String())
			}
		})
	}
	if p.calls.Load() != 0 {
		t.Fatal("an invalid request reached the reader")
	}
}

const readMessage = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{
	"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28",
	"io.modelcontextprotocol/clientInfo":{"name":"tests","version":"1"},"io.modelcontextprotocol/clientCapabilities":{}},
	"name":"flint_read_record","arguments":{"resource":"orders","id":"17"}}}`

func TestRemoteLastCheck(t *testing.T) {
	for status, err := range map[int]error{
		401: flint.ErrUnauthenticated, 403: resource.ErrForbidden, 503: errors.New(privateValue),
	} {
		p := &remoteProbe{denial: err, subject: privateValue}
		e := testEndpoint(t, p)
		w := httptest.NewRecorder()
		e.ServeHTTP(w, remoteRequest(t, readMessage))
		if w.Code != status || w.Body.Len() != 0 || p.checks.Load() != 1 || p.calls.Load() != 1 {
			t.Fatalf("a stale read must be discarded: calls=%d status=%d body=%s", p.calls.Load(), w.Code, w.Body.String())
		}
		if (status == 401) != (w.Header().Get("WWW-Authenticate") != "") {
			t.Fatalf("unexpected challenge after final check with %d", status)
		}
	}
}

type pendingRead struct {
	remoteProbe
	started chan struct{}
	stopped chan struct{}
}

func (p *pendingRead) Read(ctx context.Context, _, _ string) (map[string]any, error) {
	close(p.started)
	<-ctx.Done()
	close(p.stopped)
	return nil, ctx.Err()
}

func TestRemoteCancellation(t *testing.T) {
	r := &pendingRead{started: make(chan struct{}), stopped: make(chan struct{})}
	e := testEndpoint(t, nil)
	e.open = func(context.Context, Identity) (remoteReader, error) { return r, nil }
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req := remoteRequest(t, readMessage).WithContext(ctx)
	w := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		e.ServeHTTP(w, req)
	}()
	select {
	case <-r.started:
		cancel()
	case <-time.After(2 * time.Second):
		t.Fatal("HTTP read did not start")
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("HTTP request did not stop after disconnect")
	}
	select {
	case <-r.stopped:
	case <-time.After(time.Second):
		t.Fatal("resource read outlived canceled request")
	}
	if w.Body.Len() != 0 {
		t.Fatal("canceled request returned a body")
	}
}

func TestRemoteSlowBody(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	e := testEndpoint(t, new(remoteProbe))
	done := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 250*time.Millisecond)
		defer cancel()
		e.ServeHTTP(w, r.WithContext(ctx))
		close(done)
	}))
	defer server.Close()
	conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if err := conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	req := remoteRequest(t, readMessage)
	if _, err := fmt.Fprint(conn, "POST /api/mcp HTTP/1.1\r\nHost: localhost\r\nContent-Length: 8\r\n"); err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Expect", "100-continue")
	if err := req.Header.Write(conn); err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprint(conn, "\r\n"); err != nil {
		t.Fatal(err)
	}
	// The server is waiting on a body read. Keep the connection open
	// without sending more bytes, so only a network deadline can stop it.
	reply, err := http.ReadResponse(bufio.NewReader(conn), req)
	if err != nil {
		t.Fatal(err)
	}
	_ = reply.Body.Close()
	if reply.StatusCode != http.StatusContinue {
		t.Fatalf("request did not reach the body read: %d", reply.StatusCode)
	}
	select {
	case <-done:
		if len(e.slots) != 0 {
			t.Fatal("slow request did not release its slot")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("request body read outlived the deadline")
	}
}

func TestRemoteNetworkDeadlines(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	e := testEndpoint(t, new(remoteProbe))
	// Network middleware must expose the underlying ResponseWriter.
	req := remoteRequest(t, readMessage)
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), http.LocalAddrContextKey, &net.TCPAddr{})))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("missing network deadline support: %d", w.Code)
	}

	// A subsequent host request on the same connection must still work
	// after the MCP request's read and write deadlines have passed.
	const budget = 200 * time.Millisecond
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Peer", r.RemoteAddr)
		if r.URL.Path == "/healthz" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), budget)
		defer cancel()
		e.ServeHTTP(w, r.WithContext(ctx))
	}))
	defer server.Close()
	get := func(path string, status int) string {
		t.Helper()
		r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := server.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != status {
			t.Fatalf("%s: got %d, want %d", path, res.StatusCode, status)
		}
		return res.Header.Get("Peer")
	}
	first := get("/api/mcp", http.StatusMethodNotAllowed)
	time.Sleep(budget)
	if first == "" || first != get("/healthz", http.StatusNoContent) {
		t.Fatal("MCP deadline affected connection reuse")
	}
}

func TestRemoteLimits(t *testing.T) {
	e := testEndpoint(t, new(remoteProbe))
	w := httptest.NewRecorder()
	e.ServeHTTP(w, remoteRequest(t, strings.Repeat(" ", maxInput+1)))
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("request limit: %d", w.Code)
	}
	out := &replyBuffer{}
	if _, err := out.Write(make([]byte, maxResult+1)); err == nil || !out.overflow || out.body.Len() != 0 {
		t.Fatal("response limit was not applied")
	}
	limit := e.clients["inventory"]
	limit.calls = maxRequests
	w = httptest.NewRecorder()
	e.ServeHTTP(w, remoteRequest(t, readMessage))
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("rate limit: %d", w.Code)
	}
	limit.until = time.Now()
	for range cap(e.slots) {
		e.slots <- struct{}{}
	}
	w = httptest.NewRecorder()
	e.ServeHTTP(w, remoteRequest(t, readMessage))
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("concurrency limit: %d", w.Code)
	}
}

func TestRemoteParallelClients(t *testing.T) {
	e := testEndpoint(t, nil)
	e.verify = func(_ context.Context, token string) (Identity, error) {
		id := validIdentity()
		id.Subject = token
		return id, nil
	}
	e.open = func(_ context.Context, id Identity) (remoteReader, error) {
		return &remoteProbe{subject: id.Subject}, nil
	}
	var wg sync.WaitGroup
	for i := range 10 {
		wg.Go(func() {
			want := fmt.Sprintf("subject%d", i)
			req := remoteRequest(t, readMessage)
			req.Header.Set("Authorization", "Bearer "+want)
			w := httptest.NewRecorder()
			e.ServeHTTP(w, req)
			if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"subject":"`+want+`"`) ||
				!strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
				t.Errorf("wrong response %d %s", w.Code, w.Body.String())
			}
		})
	}
	wg.Wait()
}

func connectRemote(t *testing.T, e *endpoint) *mcp.ClientSession {
	t.Helper()
	if testing.Short() {
		t.Skip("full suite")
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A local reverse proxy preserves the configured public host.
		r.Host = "panel.example.com"
		r.Header.Set("Authorization", "Bearer token")
		e.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	client := mcp.NewClient(&mcp.Implementation{Name: "tests", Version: "1"}, nil)
	tr := &mcp.StreamableClientTransport{Endpoint: server.URL, HTTPClient: server.Client()}
	session, err := client.Connect(t.Context(), tr, &mcp.ClientSessionOptions{ProtocolVersion: protocol})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func TestRemoteSDKDisclosure(t *testing.T) {
	p := &remoteProbe{probe: probe{create: true, update: true}}
	e := testEndpoint(t, p)
	e.verify = allowProposals
	session := connectRemote(t, e)
	if got := invoke(t, session, readTool, `{"resource":"orders","id":"17"}`); got.IsError || p.listed.Load() != 0 {
		t.Fatal("ordinary read disclosed proposal tools", got)
	}
	if _, err := session.ListTools(t.Context(), nil); err != nil || p.listed.Load() != 1 {
		t.Fatal("did not track the advertised tools", err)
	}
}

func TestRemoteSDK(t *testing.T) {
	p := &remoteProbe{probe: probe{create: true, update: true}}
	session := connectRemote(t, testEndpoint(t, p))
	tools, err := session.ListTools(t.Context(), nil)
	if err != nil || len(tools.Tools) != 3 || tools.GetCacheScope() != "private" || tools.GetTTLMs() != 0 {
		t.Fatalf("tools list: %+v %v", tools, err)
	}
	schemas, err := json.Marshal(tools.Tools)
	if err != nil || strings.Contains(string(schemas), "propose") {
		t.Fatal("remote tool schemas must be read-only", err)
	}
	for _, tool := range tools.Tools {
		switch tool.Name {
		case catalogTool, listTool, readTool:
		default:
			t.Fatalf("unexpected HTTP tool %s", tool.Name)
		}
	}
	for _, name := range []string{createTool, updateTool, statusTool} {
		if got := invoke(t, session, name, `{}`); !got.IsError {
			t.Fatalf("HTTP tool %s succeeded", name)
		}
	}
	if got := invoke(t, session, readTool, `{"resource":"orders","id":"17"}`); got.IsError {
		t.Fatalf("read failed %+v", got)
	}
}

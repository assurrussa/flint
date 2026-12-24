//nolint:testpackage // Test the request-scoped HTTP adapter with the real MCP SDK.
package flintmcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/assurrussa/flint/access"
	coremcp "github.com/assurrussa/flint/mcp"
)

const (
	remoteCreateArgs = `{"resource":"products","requestId":"DO-NOT-DISCLOSE","values":{"name":"Mat","active":false}}`
	remoteUpdateArgs = `{"resource":"products","id":"17","requestId":"DO-NOT-DISCLOSE","values":{"price":"9007199254740993"}}`
	remoteStatusArgs = `{"proposalId":"p_one"}`
)

// Advertise both operations from the probe so that the test catches accidental
// disclosure in both the generated schema and the serialized catalog.
func (p *remoteProbe) Catalog(context.Context) ([]coremcp.CatalogEntry, error) {
	p.calls.Add(1)
	return []coremcp.CatalogEntry{{
		Key: "products", Title: "Products",
		ProposeCreate: []coremcp.Field{{Key: "name", Label: "Name", Kind: "text"}},
		ProposeUpdate: []coremcp.Field{{Key: "price", Label: "Price", Kind: "integer"}},
	}}, nil
}

func (p *remoteProbe) ProposeUpdate(
	ctx context.Context, key, id string, values map[string]any, requestID string,
) (coremcp.Proposal, error) {
	out, err := p.probe.ProposeUpdate(ctx, key, id, values, requestID)
	if err == nil {
		out.ReviewURL = "https://panel.example.com" + out.ReviewPath
	}
	return out, err
}

func allowProposals(context.Context, string) (Identity, error) {
	id := validIdentity()
	id.Scopes = append(id.Scopes, proposeScope)
	return id, nil
}

func TestRemoteProposalSDK(t *testing.T) {
	for _, tc := range []struct {
		name           string
		create, update bool
	}{
		{"read", false, false}, {"create", true, false}, {"update", false, true}, {"both", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &remoteProbe{probe: probe{create: tc.create, update: tc.update}}
			e := testEndpoint(t, p)
			e.verify = allowProposals
			session := connectRemote(t, e)
			checkRemoteOperations(t, session, tc.create, tc.update)
			allowed := int32(1) // the catalog
			for _, call := range []struct {
				name, args string
				enabled    bool
			}{
				{createTool, remoteCreateArgs, tc.create},
				{updateTool, remoteUpdateArgs, tc.update},
				{statusTool, remoteStatusArgs, tc.create || tc.update},
				{"flint_apply_proposal", remoteStatusArgs, false},
				{"flint_reject_proposal", remoteStatusArgs, false},
			} {
				got := invoke(t, session, call.name, call.args)
				if !call.enabled {
					assertError(t, got, "invalid_request")
					continue
				}
				allowed++
				data, err := json.Marshal(got.StructuredContent)
				if err != nil || got.IsError || !strings.Contains(string(data), `"proposalId":"p_one"`) {
					t.Fatalf("%s: %s %v", call.name, data, err)
				}
				if call.name == updateTool && !strings.Contains(string(data), `"reviewUrl":"https://panel.example.com/panel/`) {
					t.Fatalf("missing review URL: %s", data)
				}
				if call.name == statusTool && string(data) != `{"proposalId":"p_one","status":"applied"}` {
					t.Fatalf("unexpected status: %s", data)
				}
			}
			if got := p.calls.Load(); got != allowed {
				t.Fatalf("unexpected panel calls: got %d, want %d", got, allowed)
			}
		})
	}
}

func checkRemoteOperations(t *testing.T, session *mcp.ClientSession, create, update bool) {
	t.Helper()
	tools, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	schemas, err := json.Marshal(tools.Tools)
	if err != nil {
		t.Fatal(err)
	}
	for name, visible := range map[string]bool{
		createTool: create, updateTool: update, statusTool: create || update, "reviewUrl": create || update,
	} {
		if strings.Contains(string(schemas), name) != visible {
			t.Fatalf("wrong visibility for %s", name)
		}
	}
	data, err := json.Marshal(invoke(t, session, catalogTool, "{}").StructuredContent)
	if err != nil || !strings.Contains(string(data), `"key":"products"`) {
		t.Fatalf("invalid catalog: %s %v", data, err)
	}
	for name, visible := range map[string]bool{"proposeCreate": create, "proposeUpdate": update} {
		if strings.Contains(string(schemas), name) != visible || strings.Contains(string(data), name) != visible {
			t.Fatalf("wrong catalog visibility for %s: %s", name, data)
		}
	}
}

func proposalRequest(t *testing.T, name, args string) *http.Request {
	t.Helper()
	body := strings.Replace(readMessage, readTool, name, 1)
	body = strings.Replace(body, `{"resource":"orders","id":"17"}`, args, 1)
	r := remoteRequest(t, body)
	r.Header.Set("Mcp-Name", name)
	return r
}

func TestRemoteProposalChallenge(t *testing.T) {
	p := &remoteProbe{probe: probe{update: true}}
	e := testEndpoint(t, p)
	checkRemoteOperations(t, connectRemote(t, e), false, false)
	const challenge = `Bearer resource_metadata="https://panel.example.com/.well-known/oauth-protected-resource/api/mcp", ` +
		`scope="flint.read flint.propose", error="insufficient_scope"`
	for _, tc := range []struct {
		name, args, want string
	}{
		{updateTool, remoteUpdateArgs, challenge},
		{statusTool, remoteStatusArgs, challenge},
		{createTool, remoteCreateArgs, ""},
		{updateTool, strings.Replace(remoteUpdateArgs, "products", "orders", 1), ""},
		{updateTool, strings.Replace(remoteUpdateArgs, `"products"`, `"orders","resource":"products"`, 1), ""},
	} {
		w := httptest.NewRecorder()
		e.ServeHTTP(w, proposalRequest(t, tc.name, tc.args))
		if got := w.Header().Get("WWW-Authenticate"); got != tc.want || strings.Contains(w.Body.String(), privateValue) {
			t.Fatalf("%s: unexpected challenge %s or disclosed request data", tc.name, got)
		}
		if tc.want != "" && (w.Code != http.StatusForbidden || w.Body.Len() != 0) {
			t.Fatalf("expected a bodyless 403, got %d %s", w.Code, w.Body.String())
		}
	}
	if p.calls.Load() != 1 {
		t.Fatal("a proposal reached the panel with a read-only OAuth token")
	}
}

func TestRemoteProposalChallengeRequiresValidArguments(t *testing.T) {
	p := &remoteProbe{probe: probe{create: true, update: true}}
	e := testEndpoint(t, p)
	args := strings.Replace(remoteCreateArgs, privateValue, strings.Repeat("я", 128), 1)
	w := httptest.NewRecorder()
	e.ServeHTTP(w, proposalRequest(t, createTool, args))
	if w.Code != http.StatusForbidden || !strings.Contains(w.Header().Get("WWW-Authenticate"), proposeScope) {
		t.Fatal("a valid create request must be eligible for additional authorization")
	}
	for i, tc := range []struct{ name, args string }{
		{statusTool, `{"proposalId":"p_one","actor":"other"}`},
		{createTool, strings.Replace(remoteCreateArgs, `"values"`, `"id":"1","values"`, 1)},
		{createTool, strings.Replace(remoteCreateArgs, `"Mat"`, "null", 1)},
		{updateTool, `{"resource":"products"}`},
		{updateTool, `{"resource":"products","id":"17","requestId":"retry","values":{}}`},
		{updateTool, strings.Replace(remoteUpdateArgs, `"17"`, `""`, 1)},
		{updateTool, strings.Replace(remoteUpdateArgs, `"9007199254740993"`, "9007199254740993", 1)},
		{updateTool, strings.Replace(remoteUpdateArgs, privateValue, strings.Repeat("я", 129), 1)},
		{updateTool, strings.Replace(remoteUpdateArgs, privateValue, " ", 1)},
		{updateTool, strings.Replace(remoteUpdateArgs, `"resource"`, `"Resource"`, 1)},
	} {
		w := httptest.NewRecorder()
		e.ServeHTTP(w, proposalRequest(t, tc.name, tc.args))
		if w.Code != http.StatusOK || w.Header().Get("WWW-Authenticate") != "" ||
			!strings.Contains(w.Body.String(), "invalid_request") || strings.Contains(w.Body.String(), privateValue) {
			t.Fatalf("%s case %d: malformed arguments must fail without requesting more access", tc.name, i)
		}
	}
	if p.calls.Load() != 0 {
		t.Fatal("invalid request reached the panel")
	}
}

func TestRemoteProposalFinalCheck(t *testing.T) {
	p := &remoteProbe{probe: probe{update: true}, denial: access.ErrDenied}
	e := testEndpoint(t, p)
	e.verify = allowProposals
	w := httptest.NewRecorder()
	e.ServeHTTP(w, proposalRequest(t, updateTool, remoteUpdateArgs))
	if w.Code != http.StatusForbidden || w.Body.Len() != 0 || p.calls.Load() != 1 || p.checks.Load() != 1 ||
		w.Header().Get("WWW-Authenticate") != "" {
		t.Fatalf("stale proposal should be withheld: %d %s", w.Code, w.Body.String())
	}
}

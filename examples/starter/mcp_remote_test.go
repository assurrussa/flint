package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/config"

	"github.com/assurrussa/flint"
	flintmcp "github.com/assurrussa/flint/integrations/mcp"
)

func remoteEnv(resource, issuer string) map[string]string {
	return map[string]string{
		"FLINT_MCP_REMOTE": "true", "FLINT_MCP_REMOTE_URL": resource, "FLINT_MCP_REMOTE_ISSUER": issuer,
		"FLINT_MCP_REMOTE_CLIENT_ID": "inventory", "FLINT_MCP_REMOTE_ACCOUNTS": `{"1":"staff-subject"}`,
		"FLINT_MCP_REMOTE_INTROSPECTION_URL":       issuer + "/introspect",
		"FLINT_MCP_REMOTE_INTROSPECTION_CLIENT_ID": "starter", "FLINT_MCP_REMOTE_INTROSPECTION_CLIENT_SECRET": "fixture",
	}
}

func TestRemoteMCPConfig(t *testing.T) {
	t.Parallel()
	values := remoteEnv("https://panel.example/mcp", "https://issuer.example")
	env := config.NewEnv(values)
	for key := range values {
		if key == "FLINT_MCP_REMOTE" {
			continue
		}
		missing := remoteEnv("https://panel.example/mcp", "https://issuer.example")
		delete(missing, key)
		if _, err := optionalMCP(config.NewEnv(missing), nil); err == nil {
			t.Errorf("missing %s was accepted", key)
		}
	}
	for _, raw := range []string{
		`{}`, `{"0":"test"}`, `{"01":"test"}`, `{"1":"a","2":"a"}`, `{"1":"a","1":"b"}`, `{"1":" "}`,
	} {
		if _, err := optionalMCP(env.With(map[string]string{"FLINT_MCP_REMOTE_ACCOUNTS": raw}), nil); err == nil {
			t.Errorf("accepted invalid or ambiguous account mapping %q", raw)
		}
	}
	for _, endpoint := range []string{"http://example.org", "https://user:pass@example.org", "https://example.org#fragment"} {
		_, err := optionalMCP(env.With(map[string]string{"FLINT_MCP_REMOTE_INTROSPECTION_URL": endpoint}), nil)
		if err == nil || strings.Contains(err.Error(), "pass") {
			t.Fatal("malformed introspection config must fail without echoing credentials")
		}
	}
	for _, disabled := range []bool{false, true} {
		cfg := env.With(map[string]string{
			"FLINT_MCP_REMOTE": "false", "FLINT_MCP": strconv.FormatBool(!disabled), "FLINT_MCP_REMOTE_ACCOUNTS": "invalid",
		})
		if modules, err := optionalMCP(cfg, nil); err != nil || disabled != (len(modules) == 0) {
			t.Errorf("disabled remote config affected local mode: %v", err)
		}
	}
	p, err := remoteProvider(env, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, actor := range []flint.Principal{{Namespace: "laravel", Subject: "1"}, {Namespace: "flint-admin", Subject: "2"}} {
		if _, err := p.resolve(t.Context(), actor); err == nil {
			t.Error("account mapping accepted an unknown identity")
		}
	}
}

func TestRemoteMCPIntrospection(t *testing.T) {
	t.Parallel()
	now := time.Now().Unix()
	doc := `{"active":true,"token_type":"Bearer","iss":"https://auth.example","sub":"person","client_id":"inventory",` +
		`"scope":"flint.read","aud":"https://app.example/mcp","iat":` + strconv.FormatInt(now-1, 10) +
		`,"exp":` + strconv.FormatInt(now+60, 10) + `}`
	got, err := introspectedIdentity([]byte(doc))
	if err != nil || len(got.Audience) != 1 || got.Audience[0] != "https://app.example/mcp" || got.Subject != "person" {
		t.Fatalf("expected a verified subject and single audience, got %v", err)
	}
	for _, invalid := range []string{
		`{"active":false}`, strings.Replace(doc, "Bearer", "refresh_token", 1),
		strings.Replace(doc, `"active":true`, `"active":true,"token_use":"id"`, 1),
		strings.Replace(doc, `"active":true`, `"active":true,"grant_type":"client_credentials"`, 1),
		strings.Replace(doc, `"sub":"person"`, `"sub":"inventory"`, 1),
		strings.Replace(doc, `"active":true`, `"active":true,"nbf":`+strconv.FormatInt(now+60, 10), 1),
		strings.Replace(doc, `"sub":"person"`, `"sub":""`, 1),
		strings.Replace(doc, `"aud":`, `"other":`, 1),
		strings.Replace(doc, `"exp":`, `"other":`, 1),
		strings.Replace(doc, `"iat":`, `"other":`, 1),
		strings.Replace(doc, strconv.FormatInt(now+60, 10), strconv.FormatInt(now-1, 10), 1),
	} {
		if _, err := introspectedIdentity([]byte(invalid)); !errors.Is(err, flintmcp.ErrInvalidToken) {
			t.Errorf("introspection accepted invalid claims or returned wrong error: %v", err)
		}
	}
	if _, err := introspectedIdentity([]byte(strings.Replace(doc, `"active":`, `"active":false,"active":`, 1))); err == nil {
		t.Error("duplicate introspection field was accepted")
	}
}

func TestRemoteMCPIntrospectionUnavailable(t *testing.T) {
	t.Parallel()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/introspect" {
			t.Error("introspection must never follow a redirect")
			return
		}
		switch r.PostFormValue("token") {
		case "redirect":
			http.Redirect(w, r, "/unexpected", http.StatusTemporaryRedirect)
		case "oversize":
			_, _ = io.WriteString(w, `{"active":false}`+strings.Repeat(" ", 64<<10))
		case "invalid":
			_, _ = io.WriteString(w, "internal diagnostics")
		default:
			http.Error(w, "internal diagnostics", http.StatusUnauthorized)
		}
	}))
	t.Cleanup(server.Close)
	env := config.NewEnv(remoteEnv("https://app.example/mcp", server.URL))
	p, err := remoteProvider(env, server.Client().Transport)
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"redirect", "oversize", "invalid", "unavailable"} {
		if _, err := p.verify(t.Context(), token); !errors.Is(err, errIntrospection) {
			t.Error("introspection failure must return a sanitized availability error")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := p.verify(ctx, "test"); !errors.Is(err, errIntrospection) {
		t.Fatal("cancelled verification succeeded")
	}
}

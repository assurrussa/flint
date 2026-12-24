package main

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/config"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	flintmcp "github.com/assurrussa/flint/integrations/mcp"
)

// The host owns this mapping. It is independent of browser sign-in and SSO.
type mcpProvider struct {
	accounts map[string]string
	http     *http.Client
	endpoint string
	id       string
	secret   string
}

func remoteProvider(env *config.Env, transport http.RoundTripper) (*mcpProvider, error) {
	p := &mcpProvider{
		endpoint: env.Require("FLINT_MCP_REMOTE_INTROSPECTION_URL"),
		id:       env.Require("FLINT_MCP_REMOTE_INTROSPECTION_CLIENT_ID"),
		secret:   env.Require("FLINT_MCP_REMOTE_INTROSPECTION_CLIENT_SECRET"),
		http: &http.Client{
			Timeout: 3 * time.Second, Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	raw := env.Require("FLINT_MCP_REMOTE_ACCOUNTS")
	if err := env.Err(); err != nil {
		return nil, err
	}
	if !validIntrospectionURL(p.endpoint) {
		return nil, errors.New("FLINT_MCP_REMOTE_INTROSPECTION_URL requires a trusted HTTPS endpoint")
	}
	if strings.TrimSpace(p.id) == "" || strings.TrimSpace(p.secret) == "" {
		return nil, errors.New("MCP introspection requires both client ID and secret")
	}
	if !p.loadAccounts(raw) {
		return nil, errors.New("FLINT_MCP_REMOTE_ACCOUNTS must map positive account IDs to distinct OAuth subjects")
	}
	return p, nil
}

func validIntrospectionURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.Contains(raw, "#") {
		return false
	}
	if u.Port() == "" {
		return !strings.HasSuffix(u.Host, ":")
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	return err == nil && port != 0
}

func (p *mcpProvider) loadAccounts(raw string) bool {
	// JSON v2 rejects duplicate keys, including differently escaped spellings.
	if json.Unmarshal([]byte(raw), &p.accounts) != nil || len(p.accounts) == 0 {
		return false
	}
	used := make(map[string]bool, len(p.accounts))
	for id, sub := range p.accounts {
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil || n < 1 || strconv.FormatInt(n, 10) != id || used[sub] {
			return false
		}
		if sub == "" || strings.TrimSpace(sub) != sub || strings.ContainsAny(sub, "\x00\r\n") || utf8.RuneCountInString(sub) > 4096 {
			return false
		}
		used[sub] = true
	}
	return true
}

func (p *mcpProvider) resolve(_ context.Context, actor flint.Principal) (string, error) {
	sub := p.accounts[actor.Subject]
	if actor.Namespace != "flint-admin" || sub == "" {
		return "", access.ErrDenied
	}
	return sub, nil
}

var errIntrospection = errors.New("MCP introspection service unavailable")

// Use an endpoint authorized to report only user access tokens for this API.
// Never cache replies, forward credentials to a redirect or return provider errors.
func (p *mcpProvider) verify(ctx context.Context, token string) (flintmcp.Identity, error) {
	var empty flintmcp.Identity
	form := url.Values{"token": {token}, "token_type_hint": {"access_token"}}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return empty, errIntrospection
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Accept", "application/json")
	r.SetBasicAuth(url.QueryEscape(p.id), url.QueryEscape(p.secret))
	resp, err := p.http.Do(r) // #nosec G704 -- fixed HTTPS endpoint from trusted host config, redirects disabled.
	if err != nil {
		return empty, errIntrospection
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return empty, errIntrospection
	}
	const limit = 64 << 10
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(data) > limit {
		return empty, errIntrospection
	}
	return introspectedIdentity(data)
}

func introspectedIdentity(data []byte) (flintmcp.Identity, error) {
	var claims struct {
		Active    bool           `json:"active"`
		Type      string         `json:"token_type"` //nolint:tagliatelle // OAuth wire field.
		Use       string         `json:"token_use"`  //nolint:tagliatelle // Authorization server extension.
		Grant     string         `json:"grant_type"` //nolint:tagliatelle // Authorization server extension.
		Issuer    string         `json:"iss"`
		Subject   string         `json:"sub"`
		ClientID  string         `json:"client_id"` //nolint:tagliatelle // OAuth wire field.
		Audience  jsontext.Value `json:"aud"`
		Scope     string         `json:"scope"`
		Issued    int64          `json:"iat"`
		Expires   int64          `json:"exp"`
		NotBefore int64          `json:"nbf"`
	}
	if json.Unmarshal(data, &claims) != nil {
		return flintmcp.Identity{}, errIntrospection
	}
	now := time.Now().Unix()
	if !claims.Active || !strings.EqualFold(claims.Type, "Bearer") || claims.Grant == "client_credentials" ||
		claims.Use != "" && claims.Use != "access" && claims.Use != "access_token" || claims.Subject == claims.ClientID ||
		claims.Issuer == "" || claims.Subject == "" || claims.ClientID == "" || claims.Issued <= 0 ||
		claims.Issued > now || claims.NotBefore > now || claims.Expires <= now {
		return flintmcp.Identity{}, flintmcp.ErrInvalidToken
	}
	var audience []string
	if claims.Audience.Kind() == '"' {
		var resource string
		if json.Unmarshal(claims.Audience, &resource) != nil || resource == "" {
			return flintmcp.Identity{}, flintmcp.ErrInvalidToken
		}
		audience = []string{resource}
	} else if json.Unmarshal(claims.Audience, &audience) != nil || len(audience) == 0 {
		return flintmcp.Identity{}, flintmcp.ErrInvalidToken
	}
	return flintmcp.Identity{
		Issuer: claims.Issuer, Subject: claims.Subject, ClientID: claims.ClientID,
		Audience: audience, Scopes: strings.Split(claims.Scope, " "),
		IssuedAt: time.Unix(claims.Issued, 0), ExpiresAt: time.Unix(claims.Expires, 0),
	}, nil
}

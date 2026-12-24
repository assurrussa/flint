// Package oidc connects independent Flint accounts to an OpenID Connect
// authorization-code provider. It retains no access, refresh or ID tokens.
// A login ends at the ID token expiry or after five minutes, whichever is first.
package oidc

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	core "github.com/coreos/go-oidc/v3/oidc"
	"go.laravel.com/db"
	"golang.org/x/oauth2"

	"github.com/assurrussa/flint/adminauth"
)

// Config identifies a confidential client. MFAAMR is an exact value the
// issuer documents as proof of MFA. Leave it empty to make no MFA assertion.
type Config struct {
	Issuer, ClientID, ClientSecret string
	MFAAMR, FactorSettingsURL      string
	// CheckSession optionally checks a live host policy on HTTP and realtime
	// requests. Return adminauth.ErrSSOUnavailable for a temporary outage.
	CheckSession func(context.Context, adminauth.SSOProof) error
}

// Provider is bound to one registered callback.
type Provider struct {
	config           Config
	mu               sync.Mutex
	callback, cookie string
	requireMFA       bool
	client           *client
}

type client struct {
	*oauth2.Config
	verifier *core.IDTokenVerifier
}

var _ adminauth.SSOWithCallback = (*Provider)(nil)

var errDenied = errors.New("oidc: sign-in denied")

const lifetime = 5 * time.Minute

func New(config Config) *Provider { return &Provider{config: config} }

func (p *Provider) Validate(origin string, requireMFA bool) error {
	return p.ValidateCallback(origin, adminauth.SSOCallback, requireMFA)
}

func httpsURL(value string) bool {
	u, err := url.Parse(value)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil &&
		u.Fragment == "" && u.RawQuery == "" && !u.ForceQuery
}

func (p *Provider) ValidateCallback(origin, callbackPath string, requireMFA bool) error {
	cfg := p.config
	if !httpsURL(cfg.Issuer) || cfg.ClientID == "" || cfg.ClientSecret == "" {
		return errors.New("oidc: supply an exact HTTPS issuer, client ID and secret")
	}
	u, err := url.Parse(origin)
	if err != nil || !httpsURL(origin) || (u.Path != "" && u.Path != "/") || !strings.HasPrefix(callbackPath, "/") ||
		path.Clean(callbackPath) != callbackPath || strings.ContainsAny(callbackPath, "?#%\\") {
		return errors.New("oidc: invalid application origin or callback")
	}
	if requireMFA && strings.TrimSpace(cfg.MFAAMR) == "" {
		return errors.New("oidc: required MFA needs a trusted MFAAMR value")
	}
	callback := strings.TrimSuffix(origin, "/") + callbackPath
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.callback != "" {
		if p.callback != callback || p.requireMFA != requireMFA {
			return errors.New("oidc: use a separate adapter for each callback")
		}
		return nil
	}
	tag := sha256.Sum256([]byte(callback + "\x00" + cfg.Issuer + "\x00" + cfg.ClientID))
	p.cookie = "__Host-flint-oidc-" + hex.EncodeToString(tag[:12])
	p.callback, p.requireMFA = callback, requireMFA
	return nil
}

func (p *Provider) FactorSettingsURL() string       { return p.config.FactorSettingsURL }
func (*Provider) Migrations() []db.Migration        { return nil }
func (p *Provider) Ready(ctx context.Context) error { _, err := p.runtime(ctx); return err }

func oidcContext(ctx context.Context) context.Context {
	return core.ClientContext(ctx, &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}})
}

func (p *Provider) runtime(ctx context.Context) (*client, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.client != nil {
		return p.client, nil
	}
	if p.callback == "" {
		return nil, adminauth.ErrSSOUnavailable
	}
	cfg := p.config
	ctx = oidcContext(ctx)
	issuer, err := core.NewProvider(ctx, cfg.Issuer)
	if err != nil {
		return nil, adminauth.ErrSSOUnavailable
	}
	endpoints := issuer.Endpoint()
	var discovery struct {
		Keys string `json:"jwks_uri"` //nolint:tagliatelle // OpenID Provider Metadata uses jwks_uri.
	}
	if issuer.Claims(&discovery) != nil || !httpsURL(endpoints.AuthURL) ||
		!httpsURL(endpoints.TokenURL) || !httpsURL(discovery.Keys) {
		return nil, errors.New("oidc: HTTPS authorization, token and key endpoints required")
	}
	p.client = &client{Config: &oauth2.Config{
		ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret, Endpoint: endpoints,
		RedirectURL: p.callback, Scopes: []string{core.ScopeOpenID},
	}, verifier: issuer.VerifierContext(ctx, &core.Config{ClientID: cfg.ClientID})}
	return p.client, nil
}

func (p *Provider) Prepare(w http.ResponseWriter, r *http.Request) string {
	// Preparing a login page must not depend on the issuer's availability.
	name := p.cookie + "-csrf"
	if existing := readCookie(r, name); existing != "" {
		return existing
	}
	token := rand.Text()
	setCookie(w, name, token)
	return token
}

func (p *Provider) Begin(w http.ResponseWriter, r *http.Request, fresh bool) {
	csrf := readCookie(r, p.cookie+"-csrf")
	if csrf == "" || subtle.ConstantTimeCompare([]byte(csrf), []byte(r.PostForm.Get("csrf"))) != 1 {
		http.Error(w, "Invalid sign-in form", http.StatusForbidden)
		return
	}
	c, err := p.runtime(r.Context())
	if err != nil {
		http.Error(w, "Sign-in unavailable", http.StatusServiceUnavailable)
		return
	}
	attempt := loginAttempt{
		State: rand.Text(), Verifier: oauth2.GenerateVerifier(), Nonce: rand.Text(), Target: r.PostForm.Get("return"),
	}
	if err := writePrivate(w, r, p.cookie+"-"+attempt.State, attempt); err != nil {
		http.Error(w, "Sign-in unavailable", http.StatusServiceUnavailable)
		return
	}
	options := []oauth2.AuthCodeOption{core.Nonce(attempt.Nonce), oauth2.S256ChallengeOption(attempt.Verifier)}
	if fresh {
		options = append(options, oauth2.SetAuthURLParam("prompt", "login"))
	}
	http.Redirect(w, r, c.AuthCodeURL(attempt.State, options...), http.StatusSeeOther)
}

func (p *Provider) Callback(w http.ResponseWriter, r *http.Request) (adminauth.SSOProof, error) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	proof, err := p.callbackProof(w, r)
	if err != nil {
		status := http.StatusForbidden
		if errors.Is(err, adminauth.ErrSSOUnavailable) {
			status = http.StatusServiceUnavailable
		}
		w.WriteHeader(status)
		return adminauth.SSOProof{}, err
	}
	// Only a successful Flint admission may deliver the new session cookie.
	// Discard removes this header on link callbacks or a denied admission.
	proof.Transient = w.Header()
	return proof, nil
}

func (p *Provider) callbackProof(w http.ResponseWriter, r *http.Request) (adminauth.SSOProof, error) {
	q := r.URL.Query()
	state := q.Get("state")
	if len(q["state"]) != 1 || len(state) != len(rand.Text()) || len(q["code"]) != 1 || q.Get("code") == "" || q.Has("error") ||
		q.Has("iss") && (len(q["iss"]) != 1 || q.Get("iss") != p.config.Issuer) {
		return adminauth.SSOProof{}, errDenied
	}
	name := p.cookie + "-" + state
	var attempt loginAttempt
	if err := readPrivate(r, name, &attempt); err != nil || attempt.State != state {
		return adminauth.SSOProof{}, errDenied
	}
	setCookie(w, name, "")
	c, err := p.runtime(r.Context())
	if err != nil {
		return adminauth.SSOProof{}, err
	}
	ctx := oidcContext(r.Context())
	token, err := c.Exchange(ctx, q.Get("code"), oauth2.VerifierOption(attempt.Verifier))
	if err != nil {
		var rejected *oauth2.RetrieveError
		if errors.As(err, &rejected) && rejected.Response != nil && rejected.Response.StatusCode < 500 {
			return adminauth.SSOProof{}, errDenied
		}
		return adminauth.SSOProof{}, adminauth.ErrSSOUnavailable
	}
	raw, _ := token.Extra("id_token").(string)
	id, err := c.verifier.Verify(ctx, raw)
	if err != nil || id.Issuer != p.config.Issuer || id.Subject == "" || id.Nonce != attempt.Nonce {
		return adminauth.SSOProof{}, errDenied
	}
	var claims struct {
		AMR             []string `json:"amr"`
		AuthorizedParty string   `json:"azp"`
	}
	if id.Claims(&claims) != nil || (len(id.Audience) > 1 || claims.AuthorizedParty != "") &&
		claims.AuthorizedParty != p.config.ClientID {
		return adminauth.SSOProof{}, errDenied
	}
	mfa := p.config.MFAAMR != "" && slices.Contains(claims.AMR, p.config.MFAAMR)
	if p.requireMFA && !mfa {
		return adminauth.SSOProof{}, adminauth.ErrSSOMFA
	}
	deadline := time.Now().Add(lifetime)
	if id.Expiry.Before(deadline) {
		deadline = id.Expiry
	}
	proof := adminauth.SSOProof{
		Issuer: id.Issuer, Subject: id.Subject, Login: rand.Text(), MFA: mfa, Deadline: deadline, Binding: p.cookie,
	}
	if err := writePrivate(w, r, p.cookie, proof); err != nil {
		return adminauth.SSOProof{}, adminauth.ErrSSOUnavailable
	}
	proof.ReturnPath = attempt.Target
	return proof, nil
}

func (p *Provider) Verify(r *http.Request) (adminauth.SSOProof, error) {
	var proof adminauth.SSOProof
	if err := readPrivate(r, p.cookie, &proof); err != nil {
		return adminauth.SSOProof{}, errDenied
	}
	return proof, p.Check(r.Context(), proof)
}

func (p *Provider) Check(ctx context.Context, proof adminauth.SSOProof) error {
	if proof.Issuer != p.config.Issuer || proof.Subject == "" || proof.Binding != p.cookie || proof.Login == "" ||
		!time.Now().Before(proof.Deadline) || p.requireMFA && !proof.MFA {
		return errDenied
	}
	if p.config.CheckSession != nil {
		return p.config.CheckSession(ctx, proof)
	}
	return nil
}

func (p *Provider) Discard(_ context.Context, proof adminauth.SSOProof) error {
	headers, ok := proof.Transient.(http.Header)
	if !ok {
		return errDenied
	}
	current := headers.Values("Set-Cookie")
	headers.Del("Set-Cookie")
	for _, v := range current {
		if !strings.HasPrefix(v, p.cookie+"=") {
			headers.Add("Set-Cookie", v)
		}
	}
	return nil
}

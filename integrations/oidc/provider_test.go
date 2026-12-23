package oidc_test

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/integrations/oidc"
)

const origin = "https://staff.example.test"

func TestProviderConfiguration(t *testing.T) {
	cfg := oidc.Config{Issuer: "https://login.example.test/organization", ClientID: "staff", ClientSecret: rand.Text()}
	for _, bad := range []string{"", "http://localhost", "https://user@localhost", "https://example.com?client=x"} {
		c := cfg
		c.Issuer = bad
		if oidc.New(c).Validate(origin, false) == nil {
			t.Errorf("accepted issuer %q", bad)
		}
	}
	p := oidc.New(cfg)
	if p.Validate(origin, true) == nil || p.ValidateCallback(origin, "/auth/../callback", false) == nil {
		t.Fatal("missing MFA policy or invalid callback was accepted")
	}
	if err := p.Validate(origin, false); err != nil {
		t.Fatal(err)
	}
	if err := p.Validate(origin, false); err != nil {
		t.Fatal(err)
	}
	if p.ValidateCallback(origin, "/other", false) == nil || len(p.Migrations()) != 0 || p.FactorSettingsURL() != "" {
		t.Fatal("provider reused across callbacks or implicitly installed an external dependency")
	}
	if _, err := p.Verify(httptest.NewRequestWithContext(t.Context(), http.MethodGet, origin, nil)); err == nil {
		t.Fatal("empty session")
	}
	if err := p.Check(t.Context(), adminauth.SSOProof{}); err == nil {
		t.Fatal("empty identity")
	}
}

func TestAuthorizationCodeFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	issuer := newIssuer(t)
	app := laraveltest.New(t, laravel.Options{}, laraveltest.Env(map[string]string{"APP_KEY": crypt.GenerateKey(crypt.AES256CBC)}))
	var access error
	p := oidc.New(oidc.Config{
		Issuer: issuer.URL, ClientID: "staff", ClientSecret: rand.Text(), MFAAMR: "mfa",
		CheckSession: func(context.Context, adminauth.SSOProof) error { return access },
	})
	if err := p.Validate(origin, true); err != nil {
		t.Fatal(err)
	}
	if err := p.Ready(app.Context()); err != nil {
		t.Fatal(err)
	}
	issue := func(t *testing.T, code string) (adminauth.SSOProof, *httptest.ResponseRecorder, error) {
		t.Helper()
		start := begin(t, app.Context(), p)
		issuer.nonce.Store(start.URL.Query().Get("nonce"))
		q := url.Values{"state": {start.URL.Query().Get("state")}, "code": {code}, "iss": {issuer.URL}}
		if code == "mixup" {
			q.Set("iss", "https://another.example.test")
		}
		if code == "duplicate" {
			q.Add("code", "again")
		}
		r := httptest.NewRequestWithContext(app.Context(), http.MethodGet, origin+adminauth.SSOCallback+"?"+q.Encode(), nil)
		for _, c := range start.Cookies() {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		proof, err := p.Callback(w, r)
		return proof, w, err
	}
	for _, code := range []string{
		"bad_authorization", "wrong_nonce", "wrong_audience", "expired", "wrong_party", "wrong_subject",
		"wrong_issuer", "mixup", "duplicate", "no_mfa", "offline",
	} {
		t.Run(code, func(t *testing.T) {
			proof, w, err := issue(t, code)
			if err == nil || proof.Login != "" {
				t.Fatal("invalid callback accepted")
			}
			want := http.StatusForbidden
			if code == "offline" {
				want = http.StatusServiceUnavailable
			}
			if w.Code != want || (code == "no_mfa") != errors.Is(err, adminauth.ErrSSOMFA) {
				t.Fatalf("status=%d err=%v", w.Code, err)
			}
		})
	}
	proof, w, err := issue(t, "valid")
	if err != nil || proof.Subject != "caseSensitive" || proof.Issuer != issuer.URL ||
		!proof.MFA || proof.ReturnPath != "/?login=id" {
		t.Fatalf("missing identity or attempt: %v", err)
	}
	checkSession(t, app.Context(), p, proof, w, &access)
}

func checkSession(
	t *testing.T, ctx context.Context, p *oidc.Provider, proof adminauth.SSOProof, w *httptest.ResponseRecorder, access *error,
) {
	t.Helper()
	r := httptest.NewRequestWithContext(ctx, http.MethodGet, origin, nil)
	for _, c := range w.Result().Cookies() {
		if c.MaxAge > 0 {
			if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" ||
				strings.Contains(c.Value, proof.Subject) || c.MaxAge > 300 {
				t.Fatal("session cookie not private")
			}
			r.AddCookie(c)
		}
	}
	current, err := p.Verify(r)
	if err != nil || current.Login != proof.Login || current.ReturnPath != "" || current.Transient != nil {
		t.Fatalf("session: %v", err)
	}
	*access = adminauth.ErrSSOUnavailable
	if _, err := p.Verify(r); !errors.Is(err, adminauth.ErrSSOUnavailable) {
		t.Fatal("host revocation ignored")
	}
	*access = nil
	current.Deadline = time.Now().Add(-time.Minute)
	if p.Check(ctx, current) == nil {
		t.Fatal("expired proof")
	}
	if err := p.Discard(ctx, proof); err != nil {
		t.Fatal(err)
	}
	for _, v := range w.Header().Values("Set-Cookie") {
		if !strings.Contains(v, "Max-Age=0") {
			t.Fatal("discarded link kept a session")
		}
	}
}

func begin(t *testing.T, ctx context.Context, p *oidc.Provider) *http.Request {
	t.Helper()
	r := httptest.NewRequestWithContext(ctx, http.MethodPost, origin, nil)
	w := httptest.NewRecorder()
	csrf := p.Prepare(w, r)
	for _, c := range w.Result().Cookies() {
		r.AddCookie(c)
	}
	if p.Prepare(httptest.NewRecorder(), r) != csrf {
		t.Fatal("preparing another tab discarded the CSRF cookie")
	}
	w = httptest.NewRecorder()
	p.Begin(w, r, false)
	if w.Code != http.StatusForbidden {
		t.Fatal("missing provider CSRF accepted")
	}
	r.PostForm = url.Values{"csrf": {csrf}, "return": {"/?login=id"}}
	w = httptest.NewRecorder()
	p.Begin(w, r, true)
	q, err := url.Parse(w.Header().Get("Location"))
	if err != nil || q.Query().Get("prompt") != "login" || q.Query().Get("code_challenge_method") != "S256" ||
		q.Query().Get("nonce") == "" {
		t.Fatal("missing authorization parameters")
	}
	// A real issuer associates the original nonce with the one-time code.
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, q.String(), nil)
	for _, c := range w.Result().Cookies() {
		req.AddCookie(c)
	}
	return req
}

type issuer struct {
	URL   string
	key   *rsa.PrivateKey
	nonce atomic.Value
}

func newIssuer(t *testing.T) *issuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	i := &issuer{key: key}
	server := httptest.NewUnstartedServer(i)
	i.URL = "https://" + server.Listener.Addr().String()
	server.StartTLS()
	// This package runs synchronously. Trust only the in-process certificate for this test.
	previous := http.DefaultTransport
	http.DefaultTransport = server.Client().Transport
	t.Cleanup(func() { server.Close(); http.DefaultTransport = previous })
	return i
}

func (i *issuer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var body any
	switch r.URL.Path {
	case "/.well-known/openid-configuration":
		body = map[string]string{
			"issuer": i.URL, "jwks_uri": i.URL + "/keys", "authorization_endpoint": i.URL + "/authorize",
			"token_endpoint": i.URL + "/token",
		}
	case "/keys":
		body = map[string]any{"keys": []any{map[string]string{
			"kty": "RSA", "use": "sig", "alg": "RS256",
			"n": base64.RawURLEncoding.EncodeToString(i.key.N.Bytes()), "e": "AQAB",
		}}}
	case "/token":
		code := r.FormValue("code")
		if code == "bad_authorization" || r.FormValue("code_verifier") == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if code == "offline" {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		body = map[string]string{"access_token": "unused", "token_type": "Bearer", "id_token": i.token(code)}
	default:
		http.NotFound(w, r)
		return
	}
	if err := json.NewEncoder(w).Encode(body); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (i *issuer) token(code string) string {
	claims := map[string]any{
		"iss": i.URL, "aud": "staff", "sub": "caseSensitive", "amr": []string{"pwd", "mfa"},
		"exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Unix(), "nonce": i.nonce.Load(),
	}
	switch code {
	case "wrong_nonce":
		claims["nonce"] = "unexpected"
	case "wrong_audience":
		claims["aud"] = "another"
	case "expired":
		claims["exp"] = time.Now().Add(-time.Minute).Unix()
	case "wrong_party":
		claims["azp"] = "another"
	case "wrong_subject":
		claims["sub"] = ""
	case "wrong_issuer":
		claims["iss"] = i.URL + "/other"
	case "no_mfa":
		claims["amr"] = []string{"pwd"}
	}
	body, err := json.Marshal(claims)
	if err != nil {
		panic(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	raw := encode([]byte(`{"alg":"RS256"}`)) + "." + encode(body)
	hash := sha256.Sum256([]byte(raw))
	sig, err := rsa.SignPKCS1v15(rand.Reader, i.key, crypto.SHA256, hash[:])
	if err != nil {
		panic(err)
	}
	return raw + "." + encode(sig)
}

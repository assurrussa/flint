package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

const (
	issuerClient  = "flint-browser"
	issuerProject = "3d9399a4-21df-42d1-8ce2-a48f77f10c37"
	issuerSubject = "catalog-editor"
)

// One outstanding authorization code and one rotating token family at a time.
// The issuer never receives the panel session, and has no management routes.
type browserIssuer struct {
	mu                              sync.Mutex
	root, callback, secret, dir     string
	code, nonce, challenge, refresh string
	standard                        bool
	key                             *rsa.PrivateKey
	start, firstLogin               time.Time
	exchanges, refreshes            int
	disconnect                      func()
	failNextInstall                 func() error
}

func newBrowserIssuer(t *testing.T, callback, dir string) *browserIssuer {
	t.Helper()
	roots := x509.NewCertPool()
	issuer := startBrowserIssuer(t, callback, dir, roots, false)
	x509.SetFallbackRoots(roots)
	return issuer
}

func startBrowserIssuer(t *testing.T, callback, dir string, roots *x509.CertPool, standard bool) *browserIssuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	issuer := &browserIssuer{standard: standard, callback: callback, secret: rand.Text(), key: key, dir: dir}
	server := httptest.NewUnstartedServer(issuer)
	issuer.root = "https://" + server.Listener.Addr().String()
	server.StartTLS()
	t.Cleanup(server.Close)
	// The dedicated test process uses only this loopback issuer certificate.
	// No changes to machine trust, TLS verification, or the Flint adapter.
	roots.AddCert(server.Certificate())
	return issuer
}

func (i *browserIssuer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if i.standard && (r.URL.Path == "/.well-known/openid-configuration" || r.URL.Path == "/token") {
		if _, err := os.Stat(filepath.Join(i.dir, "work-offline")); err == nil {
			http.Error(w, "private issuer detail", http.StatusServiceUnavailable)
			return
		}
	}
	switch r.URL.Path {
	case "/.well-known/openid-configuration":
		issuerJSON(w, map[string]any{
			"issuer": i.root, "jwks_uri": i.root + "/keys", "authorization_endpoint": i.root + "/authorize",
			"token_endpoint": i.root + "/token", "revocation_endpoint": i.root + "/revoke",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	case "/keys":
		issuerJSON(w, map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "use": "sig", "alg": "RS256", "kid": "fixture",
			"n": base64.RawURLEncoding.EncodeToString(i.key.N.Bytes()), "e": "AQAB",
		}}})
	case "/authorize":
		i.authorize(w, r)
	case "/token":
		i.exchange(w, r)
	case "/revoke":
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, r)
	}
}

func issuerJSON(w http.ResponseWriter, value any) {
	if err := json.NewEncoder(w).Encode(value); err != nil {
		http.Error(w, "could not encode issuer response", http.StatusInternalServerError)
	}
}

func (i *browserIssuer) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("client_id") != issuerClient || q.Get("redirect_uri") != i.callback || q.Get("response_type") != "code" ||
		q.Get("nonce") == "" || q.Get("state") == "" || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	i.code, i.nonce, i.challenge = rand.Text(), q.Get("nonce"), q.Get("code_challenge")
	params := url.Values{"code": {i.code}, "state": {q.Get("state")}}
	http.Redirect(w, r, i.callback+"?"+params.Encode(), http.StatusSeeOther)
}

func (i *browserIssuer) exchange(w http.ResponseWriter, r *http.Request) {
	client, secret, ok := r.BasicAuth()
	if !ok || client != issuerClient || secret != i.secret || r.Method != http.MethodPost || r.ParseForm() != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		hash := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
		if i.code == "" || r.PostForm.Get("code") != i.code || r.PostForm.Get("redirect_uri") != i.callback ||
			base64.RawURLEncoding.EncodeToString(hash[:]) != i.challenge {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		i.exchanges++
		i.start, i.code = time.Now().UTC().Truncate(time.Second), ""
		if i.exchanges == 1 {
			i.firstLogin = i.start
		}
	case "refresh_token":
		i.refreshes++
		if i.refresh == "" || r.PostForm.Get("refresh_token") != i.refresh || i.refreshes == 1 && !i.waitForSecondTab(r) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if i.refreshes == 2 && i.disconnect != nil {
			i.disconnect()
		}
		if i.refreshes == 3 && i.failNextInstall() != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
	default:
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	proof, err := i.sign()
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	i.refresh = rand.Text()
	issuerJSON(w, map[string]any{
		"token_type": "Bearer", "access_token": rand.Text(), "id_token": proof, "refresh_token": i.refresh, "expires_in": 60,
	})
}

// Leave refresh in flight until the other tab encounters the SDK's pending
// check. Signals contain no browser state, keys or token material.
func (i *browserIssuer) waitForSecondTab(r *http.Request) bool {
	if err := os.WriteFile(filepath.Join(i.dir, "refresh-started"), nil, 0o600); err != nil {
		return false
	}
	tick := time.NewTicker(15 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return false
		case <-tick.C:
			if _, err := os.Stat(filepath.Join(i.dir, "refresh-release")); err == nil {
				return true
			}
		}
	}
}

func (i *browserIssuer) sign() (string, error) {
	issued := time.Now().UTC().Truncate(time.Second)
	expiry := issued.Add(time.Minute)
	if i.exchanges == 2 && i.refreshes == 1 || i.exchanges == 3 && i.refreshes == 2 {
		// Require immediate renewal, with an older iat so a refresh within
		// the same second still proves that the issuer advanced the token.
		expiry = issued.Add(20 * time.Second)
		issued = issued.Add(-20 * time.Second)
	}
	claims := map[string]any{
		"iss": i.root, "sub": issuerSubject, "aud": issuerClient, "token_use": "id", "project_id": issuerProject,
		"nonce": i.nonce, "sid": "73362896-500d-4ccb-b50b-389aba03b9f9", "auth_time": i.start.Unix(),
		"iat": issued.Unix(), "exp": expiry.Unix(), "session_expires_at": i.start.Add(time.Hour),
	}
	if i.standard {
		delete(claims, "project_id")
		delete(claims, "token_use")
		delete(claims, "session_expires_at")
		claims["amr"] = []string{"pwd", "mfa"}
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	encode := base64.RawURLEncoding.EncodeToString
	message := encode([]byte(`{"alg":"RS256","kid":"fixture","typ":"JWT"}`)) + "." + encode(payload)
	digest := sha256.Sum256([]byte(message))
	signature, err := rsa.SignPKCS1v15(rand.Reader, i.key, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return message + "." + encode(signature), nil
}

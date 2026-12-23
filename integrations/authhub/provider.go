// Package authhub connects an independent Flint panel to an AuthHub OIDC issuer.
package authhub

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	browser "github.com/assurrussa/gossoclient"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/adminauth"
)

// Config pins the authority, OIDC client and durable encryption key.
type Config struct {
	Issuer, ClientID, ClientSecret, ProjectID, StorageKey string
	ReverseProxy                                          bool
}

// Provider owns the SDK client and borrows the host's writer pool.
type Provider struct {
	config       Config
	mu           sync.Mutex
	origin       string
	requireMFA   bool
	client       *browser.Client
	callbackPath string
}

var _ adminauth.SSOWithCallback = (*Provider)(nil)

func New(config Config) *Provider { return &Provider{config: config} }

func (p *Provider) Validate(origin string, requireMFA bool) error {
	return p.ValidateCallback(origin, adminauth.SSOCallback, requireMFA)
}

func (p *Provider) ValidateCallback(origin, callbackPath string, requireMFA bool) error {
	u, err := url.ParseRequestURI(callbackPath)
	if err != nil || u.IsAbs() || u.Host != "" || u.RawQuery != "" || u.ForceQuery ||
		!strings.HasPrefix(callbackPath, "/") || strings.HasPrefix(callbackPath, "//") ||
		u.EscapedPath() != u.Path || path.Clean(u.Path) != u.Path {
		return errors.New("flint AuthHub: invalid callback path")
	}
	issuer, err := originURL(p.config.Issuer)
	if err != nil {
		return errors.New("flint AuthHub: invalid issuer origin")
	}
	app, err := originURL(origin)
	if err != nil || strings.EqualFold(app.Hostname(), issuer.Hostname()) {
		return errors.New("flint AuthHub: APP_URL must be a distinct HTTPS origin")
	}
	key, err := base64.StdEncoding.Strict().DecodeString(p.config.StorageKey)
	if err != nil || len(key) != 32 || p.config.ClientID == "" || p.config.ClientSecret == "" {
		return errors.New("flint AuthHub: configure client ID, secret and a base64 32-byte storage key")
	}
	origin = strings.TrimRight(origin, "/")
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.origin != "" && (p.origin != origin || p.requireMFA != requireMFA || p.callbackPath != callbackPath) {
		return errors.New("flint AuthHub: a provider is bound to one panel")
	}
	p.origin, p.requireMFA, p.callbackPath = origin, requireMFA, callbackPath
	return nil
}

func originURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || (u.Path != "" && u.Path != "/") ||
		u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" {
		return nil, errors.New("invalid HTTPS origin")
	}
	return u, nil
}

func (p *Provider) FactorSettingsURL() string {
	return strings.TrimRight(p.config.Issuer, "/") + "/sso/mfa"
}

func (p *Provider) Migrations() []db.Migration {
	return []db.Migration{{Name: "2026_12_04_010009_flint_authhub_store", Run: func(ctx context.Context) error {
		writer := db.From(ctx).Writer()
		var ddl string
		switch writer.Dialect() {
		case db.Postgres:
			ddl = browser.Schema()
		case db.SQLite:
			ddl = browser.SQLiteSchema()
		case db.MySQL:
			ddl = browser.MySQLSchema()
		default:
			return errors.New("flint AuthHub: requires PostgreSQL, SQLite or MySQL")
		}
		for statement := range strings.SplitSeq(ddl, ";") {
			if strings.TrimSpace(statement) == "" {
				continue
			}
			if _, err := writer.Exec(ctx, statement); err != nil {
				return errors.New("flint AuthHub: cannot migrate OIDC store")
			}
		}
		return nil
	}}}
}

func (p *Provider) Ready(ctx context.Context) error { _, err := p.runtime(ctx); return err }

func (p *Provider) runtime(ctx context.Context) (*browser.Client, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.client != nil {
		return p.client, nil
	}
	if p.origin == "" {
		return nil, adminauth.ErrSSOUnavailable
	}
	writer := db.From(ctx).Writer()
	pool := writer.Pool()
	if pool == nil || pool.Stats().MaxOpenConnections == 1 {
		return nil, errors.New("flint AuthHub: at least two database connections are required")
	}
	var store browser.Store
	var err error
	switch writer.Dialect() {
	case db.Postgres:
		store, err = browser.NewPostgresStore(ctx, pool)
	case db.SQLite:
		store, err = browser.NewSQLiteStore(ctx, pool)
	case db.MySQL:
		store, err = browser.NewMySQLStore(ctx, pool)
	default:
		return nil, adminauth.ErrSSOUnavailable
	}
	if err != nil {
		return nil, adminauth.ErrSSOUnavailable
	}
	key, _ := base64.StdEncoding.Strict().DecodeString(p.config.StorageKey)
	options := []browser.Option{
		browser.WithIssuer(strings.TrimRight(p.config.Issuer, "/")), browser.WithOrigin(p.origin),
		browser.WithClientID(p.config.ClientID), browser.WithClientSecret(p.config.ClientSecret),
		browser.WithStorageKey(key), browser.WithStore(store), browser.WithCookieName("__Host-flint-sso"),
		browser.WithCallback(p.origin + p.callbackPath),
	}
	if p.config.ProjectID == "" {
		options = append(options, browser.WithAuthHubClientBoundProject())
	} else {
		options = append(options, browser.WithProjectID(p.config.ProjectID))
	}
	if p.config.ReverseProxy {
		options = append(options, browser.WithHTTPSReverseProxy())
	}
	if p.requireMFA {
		options = append(options, browser.WithRequiredAMR("mfa"))
	}
	p.client, err = browser.NewWithOptions(ctx, options...)
	if err != nil {
		return nil, adminauth.ErrSSOUnavailable
	}
	return p.client, nil
}

func (p *Provider) Prepare(w http.ResponseWriter, r *http.Request) string {
	c, err := p.runtime(r.Context())
	if err != nil {
		http.Error(w, "AuthHub unavailable", http.StatusServiceUnavailable)
		return ""
	}
	if r.Context().Err() != nil {
		return ""
	}
	var csrf string
	ctx, cancel := verificationContext(r.Context())
	defer cancel()
	c.Handler(func(_ http.ResponseWriter, _ *http.Request, v browser.View) { csrf = v.CSRF }).
		ServeHTTP(w, withPath(r.WithContext(ctx), "/"))
	return csrf
}

func (p *Provider) Begin(w http.ResponseWriter, r *http.Request, fresh bool) {
	c, err := p.runtime(r.Context())
	if err != nil {
		http.Error(w, "AuthHub unavailable", http.StatusServiceUnavailable)
		return
	}
	r = withPath(r, "/login")
	if fresh {
		c.BeginReauthentication(w, r)
	} else {
		c.Begin(w, r)
	}
}

func withPath(r *http.Request, path string) *http.Request {
	r = r.Clone(r.Context())
	r.URL.Path, r.URL.RawPath = path, ""
	return r
}

func (p *Provider) Callback(w http.ResponseWriter, r *http.Request) (adminauth.SSOProof, error) {
	c, err := p.runtime(r.Context())
	if err != nil {
		http.Error(w, "AuthHub unavailable", http.StatusServiceUnavailable)
		return adminauth.SSOProof{}, err
	}
	outcome, err := c.CallbackResult(w, r)
	if err != nil {
		return adminauth.SSOProof{}, mapError(err)
	}
	proof := toFlint(outcome.Proof())
	proof.ReturnPath, proof.Transient = outcome.ReturnPath(), outcome
	return proof, nil
}

func (p *Provider) Verify(r *http.Request) (adminauth.SSOProof, error) {
	if r.Context().Err() != nil {
		return adminauth.SSOProof{}, adminauth.ErrSSOUnavailable
	}
	c, err := p.runtime(r.Context())
	if err != nil {
		return adminauth.SSOProof{}, err
	}
	ctx, cancel := verificationContext(r.Context())
	defer cancel()
	proof, err := c.Verify(r.WithContext(ctx))
	if r.Context().Err() != nil {
		return adminauth.SSOProof{}, adminauth.ErrSSOUnavailable
	}
	return toFlint(proof), mapError(err)
}

// Verify and the SDK's sign-in form preparation can both claim a rotating
// refresh token. Allow that one exchange to finish if a tab disappears.
// Keep the SDK's 12s bound and any earlier host deadline. The caller still
// uses the original request for admission, session writes and dispatch.
func verificationContext(parent context.Context) (context.Context, context.CancelFunc) {
	deadline := time.Now().Add(12 * time.Second)
	if d, ok := parent.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	return context.WithDeadline(context.WithoutCancel(parent), deadline)
}

// Check validates the exact previously verified proof without refreshing it.
func (p *Provider) Check(ctx context.Context, proof adminauth.SSOProof) error {
	c, err := p.runtime(ctx)
	if err != nil {
		return err
	}
	var binding browser.Binding
	if json.Unmarshal([]byte(proof.Binding), &binding) != nil {
		return browser.ErrDenied
	}
	deadline, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	checked, err := c.Check(deadline, binding)
	if err != nil {
		return mapError(err)
	}
	f := toFlint(checked)
	if f.Issuer != proof.Issuer || f.Subject != proof.Subject || f.Login != proof.Login {
		return browser.ErrDenied
	}
	return nil
}

func (p *Provider) Discard(ctx context.Context, proof adminauth.SSOProof) error {
	c, err := p.runtime(ctx)
	if err != nil {
		return err
	}
	outcome, ok := proof.Transient.(browser.CallbackOutcome)
	if !ok {
		return errors.New("flint AuthHub: discard requires a callback result")
	}
	return mapError(c.DiscardCallback(ctx, outcome))
}

func toFlint(value browser.Proof) adminauth.SSOProof {
	id, binding := value.Identity(), value.Binding()
	key := sha256.Sum256([]byte(binding.Reference + ":" + strconv.FormatInt(binding.LoginGeneration, 10)))
	mfa := false
	for _, v := range id.AMR {
		mfa = mfa || v == "mfa"
	}
	encoded, err := json.Marshal(binding)
	if err != nil {
		return adminauth.SSOProof{}
	}
	return adminauth.SSOProof{
		Issuer: id.Issuer, Subject: id.Subject, Login: hex.EncodeToString(key[:]),
		MFA: mfa, Binding: string(encoded), Deadline: value.Deadline(),
	}
}

func mapError(err error) error {
	switch {
	case errors.Is(err, browser.ErrRequiredAMR):
		return adminauth.ErrSSOMFA
	case errors.Is(err, browser.ErrUnavailable):
		return adminauth.ErrSSOUnavailable
	default:
		return err
	}
}

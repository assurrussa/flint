package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sync"
	"testing"

	"app/models"
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/auth/social"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/authmail"
	flintreact "github.com/assurrussa/flint-assets/react"
	flintvue "github.com/assurrussa/flint-assets/vue"
	"github.com/assurrussa/flint/sociallogin"
)

const socialLogin = "/staff/social/github"

func TestSiteSocialPolicy(t *testing.T) {
	provider := sociallogin.Provider{Driver: social.GitHub, Label: "GitHub"}
	app := laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Middleware: func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[models.User]{}) },
		Routes:     laravel.Routes{Web: func(r *routing.Router, _ *config.Config) { signIn(r, "/admin", siteSocial(r, "/admin", provider)) }},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "SESSION_DRIVER": "memory"}))
	seedSite(t, app.Context(), provider)
	for _, id := range []string{"", "unknown", "employee", "reader", "blocked"} {
		fake := app.FakeSocial(social.GitHub, &social.Profile{ID: id, EmailVerified: true, Email: "owner@example.test"})
		fake.Get(socialLogin).AssertRedirect("https://social.fake/github/authorize")
		response := fake.Get(socialLogin + "/callback")
		if id == "employee" || id == "reader" {
			response.AssertRedirect("/admin")
		} else {
			response.AssertForbidden()
		}
		fake.Get(socialLogin + "/callback").AssertForbidden()
	}
}

func seedSite(t *testing.T, ctx context.Context, provider sociallogin.Provider) {
	t.Helper()
	for _, q := range []string{
		"CREATE TABLE users (id INTEGER PRIMARY KEY,name text,email text,password text,remember_token text,email_verified_at datetime,created_at datetime DEFAULT CURRENT_TIMESTAMP,updated_at datetime DEFAULT CURRENT_TIMESTAMP,is_staff boolean,can_manage_access boolean DEFAULT false,can_publish boolean DEFAULT false)",
		"INSERT INTO users(id,name,email,password,email_verified_at,is_staff) VALUES (1,'Staff','owner@example.test','unused',CURRENT_TIMESTAMP,true),(2,'Reader','reader@example.test','unused',CURRENT_TIMESTAMP,false)",
		"CREATE TABLE social_accounts (id INTEGER PRIMARY KEY, user_id integer, source text,subject text,require_mfa boolean, UNIQUE(source,subject))",
	} {
		if _, err := db.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	_, source := provider.Settings(ctx, "")
	for subject, id := range map[string]int{"employee": 1, "reader": 2, "blocked": 1} {
		if err := db.Table("social_accounts").Insert(ctx, db.Values{"source": source, "subject": subject, "user_id": id, "require_mfa": subject == "blocked"}); err != nil {
			t.Fatal(err)
		}
	}
}

type testMailbox string

func (testMailbox) Validate() error { return nil }
func (m testMailbox) Send(_ context.Context, d authmail.Delivery) error {
	if d.Event == "verify_email_code" || d.Event == "factor_code" {
		return os.WriteFile(string(m), []byte(regexp.MustCompile("[0-9]{6}").FindString(d.Text)), 0o600)
	}
	return nil
}

// This issuer uses one-use codes and verifies the actual Laravel PKCE exchange.
func localIssuer(t *testing.T, callback string) *httptest.Server {
	t.Helper()
	var codes, tokens sync.Map
	router := http.NewServeMux()
	router.HandleFunc("/authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("redirect_uri") != callback || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Get("state") == "" || q.Get("client_id") != "fixture" {
			w.WriteHeader(400)
			return
		}
		if q.Get("subject") == "" {
			q.Set("subject", "employee")
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<a href=\"?" + html.EscapeString(q.Encode()) + "\">Approve</a>"))
			return
		}
		code := rand.Text()
		codes.Store(code, q)
		values := url.Values{"state": {q.Get("state")}, "code": {code}}
		if q.Get("subject") == "cancel" {
			values.Del("code")
			values.Set("error", "access_denied")
		}
		http.Redirect(w, r, callback+"?"+values.Encode(), 303)
	})
	router.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		saved, ok := codes.LoadAndDelete(r.FormValue("code"))
		sum := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		if !ok || r.FormValue("redirect_uri") != callback || saved.(url.Values).Get("code_challenge") != base64.RawURLEncoding.EncodeToString(sum[:]) {
			w.WriteHeader(400)
			return
		}
		sub := saved.(url.Values).Get("subject")
		token := "private-access-" + rand.Text()
		tokens.Store("Bearer "+token, sub)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"access_token": token, "token_type": "Bearer"})
	})
	router.HandleFunc("/profile", func(w http.ResponseWriter, r *http.Request) {
		sub, ok := tokens.LoadAndDelete(r.Header.Get("Authorization"))
		if !ok {
			w.WriteHeader(401)
			return
		}
		if sub == "broken" {
			sub = ""
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"sub": sub, "email": "owner@example.test", "email_verified": true, "private_field": "raw-profile-sentinel"})
	})
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	return server
}

func TestSiteSocialBrowser(t *testing.T) {
	if os.Getenv("FLINT_SOCIAL_TEST") == "" {
		t.Skip("run make test-first-login")
	}
	for _, mode := range []string{"site", "independent"} {
		for _, client := range []string{"react", "vue"} {
			for _, base := range []string{"/admin", "/office"} {
				t.Run(mode+"/"+client+base, func(t *testing.T) { checkSocialBrowser(t, mode, client, base) })
			}
		}
	}
}

func checkSocialBrowser(t *testing.T, mode, client, base string) {
	dir := t.TempDir()
	server := httptest.NewUnstartedServer(nil)
	t.Cleanup(func() { _ = server.Listener.Close() })
	origin := "https://" + server.Listener.Addr().String()
	start := base + "/auth/social/company"
	if mode == "site" {
		start = "/staff/social/company"
	}
	issuer := localIssuer(t, origin+start+"/callback")
	provider := sociallogin.Provider{Driver: "company", Label: "Company", Source: issuer.URL, Client: config.OAuthClient{ClientID: "fixture", ClientSecret: "fixture-secret"}}
	options := laravel.Options{
		Env:             config.NewEnv(map[string]string{"APP_URL": origin, "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "APP_ENV": "testing", "BCRYPT_ROUNDS": "4", "SESSION_DRIVER": "memory", "DATABASE_URL": "sqlite:" + filepath.Join(dir, "site.sqlite")}),
		Drivers:         []db.Driver{sqlite.Driver},
		SocialProviders: map[social.Provider]social.OAuth2{"company": {AuthorizeURL: issuer.URL + "/authorize", TokenURL: issuer.URL + "/token", User: social.UserInfo(issuer.URL + "/profile")}},
	}
	assets := flintreact.FS()
	if flint.Client(client) == flint.Vue {
		assets = flintvue.FS()
	}
	cfg := flint.Config{Client: flint.Client(client), ClientFS: assets, BasePath: base}
	mailbox := testMailbox(filepath.Join(dir, "code"))
	modules := []flint.Module{flint.Dashboard()}
	if mode == "site" {
		cfg.Authorize = authorizeStaff
		cfg.LoginURL = "/staff/sign-in"
		options.Middleware = func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[models.User]{}) }
		options.Routes.Web = func(r *routing.Router, _ *config.Config) { signIn(r, base, siteSocial(r, base, provider)) }
	} else {
		security := adminauth.SecurityConfig{EmailVerification: adminauth.EmailVerificationNew, Mail: mailbox}
		if base == "/office" {
			security.MFA, security.EmailFactor = adminauth.MFARequired, true
		}
		modules = append(modules, adminauth.Module(adminauth.Config{
			SocialProviders: []adminauth.SocialProvider{provider},
			Security:        security,
		}))
	}
	panel := flint.New(cfg, modules...)
	options.Packages = []laravel.Package{panel}
	setup := laraveltest.New(t, options)
	if mode == "site" {
		seedSite(t, setup.Context(), provider)
	} else {
		setup.Command("migrate --force").AssertSuccessful()
		setup.Command("flint:admin:create owner@example.test", laraveltest.Answer("Administrator password", "local-test-password"), laraveltest.Answer("Repeat the administrator password", "local-test-password")).AssertSuccessful()
	}
	app, err := laravel.New(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	ctx, cancel := context.WithCancel(app.Context(t.Context()))
	defer cancel()
	if mode != "site" {
		if err := panel.Auth().ReadySSO(ctx); err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() { defer close(done); _ = panel.Auth().RunMail(ctx) }()
		defer func() { cancel(); <-done }()
	}
	server.Config.Handler = app
	server.StartTLS()
	t.Cleanup(server.Close)
	cmd := exec.CommandContext(ctx, "node", os.Getenv("FLINT_SOCIAL_TEST"), origin, base, start, mode, string(mailbox))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}

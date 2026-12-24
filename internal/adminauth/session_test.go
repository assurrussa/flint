package adminauth_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/cookie"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/session"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint/internal/adminauth"
)

const (
	sessionTestPath = "/admin/session"
	csrfHeader      = "X-CSRF-TOKEN"
)

type sessionStatus struct {
	CSRF    string `json:"csrf"`
	User    string `json:"user"`
	Flash   string `json:"flash"`
	Binding string `json:"binding"`
}

func TestDuplicateSessionCookiesAreRejectedBeforeSessionSetup(t *testing.T) {
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, sessionTestPath, nil)
	request.Header.Add("Cookie", adminauth.SessionCookie+"=first")
	request.Header.Add("Cookie", adminauth.SessionCookie+"=second")
	r := web.NewRequest(request)

	// This request has no application or database context. The cookie check
	// must complete before the session middleware needs either dependency.
	response := adminauth.Sessions(r, func(*web.Request) *web.Response {
		t.Fatal("a request with duplicate cookies reached the handler")
		return nil
	})
	if response.Status != 419 || r.HasSession() {
		t.Fatalf("want HTTP 419 without a session, got status %d, session %t", response.Status, r.HasSession())
	}
}

func TestSessionCookieNamespaceCSRFAndExpiry(t *testing.T) {
	client := sessionClient(t, nil)
	guest := client.Get(sessionTestPath).AssertOK()
	c := guest.Cookie(adminauth.SessionCookie)
	if c == nil || c.Domain != "" || c.Path != "/admin" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected Flint cookie attributes: %+v", c)
	}
	token := guest.JSON[sessionStatus]().CSRF
	client.WithHeader("Sec-Fetch-Site", "same-origin").PostJSON(sessionTestPath, nil).AssertStatus(419)
	client.WithHeader("X-XSRF-TOKEN", token).PostJSON(sessionTestPath, nil).AssertStatus(419)
	client.Post(sessionTestPath+"?_token="+url.QueryEscape(token), url.Values{}).AssertStatus(419)
	signedIn := client.Post(sessionTestPath, url.Values{"_token": {token}}).AssertOK().AssertJSONPath("user", "42")
	encryptedID := cookieValue(t, signedIn)
	client.Get(sessionTestPath).AssertOK().AssertJSONPath("flash", "signed in").AssertCookieMissing(adminauth.SessionCookie)
	client.Get(sessionTestPath).AssertOK().AssertJSONPath("flash", "").AssertJSONPath("user", "42")

	encrypter, err := crypt.From(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	hostCookie := cookie.Encrypt(encrypter, "host_session", signedIn.Request.Session().ID())
	wrongNamespace := client.WithCookie(adminauth.SessionCookie, hostCookie).Get(sessionTestPath)
	wrongNamespace.AssertOK().AssertJSONPath("user", "").AssertCookiePresent(adminauth.SessionCookie)
	expired := client.Travel(2*time.Hour+time.Minute).WithCookie(adminauth.SessionCookie, encryptedID).Get(sessionTestPath)
	expired.AssertOK().AssertJSONPath("user", "").AssertCookiePresent(adminauth.SessionCookie)
	if expired.Request.Session().ID() == signedIn.Request.Session().ID() {
		t.Fatal("expired browser cookie was reused as the new anonymous session ID")
	}
}

func TestPrecognitionKeepsIndependentSessionReadOnly(t *testing.T) {
	client := sessionClient(t, nil).FreezeSecond()
	guest := client.Get(sessionTestPath).AssertOK().JSON[sessionStatus]()
	login := client.WithHeader(csrfHeader, guest.CSRF).PostJSON(sessionTestPath, nil).AssertOK()
	signedIn := login.JSON[sessionStatus]()
	id := login.Request.Session().ID()
	_, deadline, err := adminauth.ReadRealtimeSession(client.Context(), id)
	if err != nil {
		t.Fatal(err)
	}

	const path = sessionTestPath + "/validate"
	client.Travel(90 * time.Minute)
	live := client.WithPrecognition().WithHeader("Sec-Fetch-Site", "same-origin").
		WithHeader(adminauth.SessionBindingHeader, signedIn.Binding)
	body := map[string]string{"name": "Draft"}
	live.WithHeader(csrfHeader, "stale").PostJSON(path, body).AssertStatus(419).
		AssertHeader(adminauth.CSRFRecoveryHeader, "same-session").AssertHeader(adminauth.CSRFTokenHeader, signedIn.CSRF)
	live = live.WithHeader(csrfHeader, signedIn.CSRF)
	live.PostJSON(path, map[string]string{"name": ""}).AssertStatus(http.StatusUnprocessableEntity).
		AssertCookieMissing(adminauth.SessionCookie)
	live.PostJSON(path, body).AssertSuccessfulPrecognition().AssertCookieMissing(adminauth.SessionCookie).
		AssertHeader("Cache-Control", "private, no-store")
	_, after, err := adminauth.ReadRealtimeSession(client.Context(), id)
	if err != nil || !after.Equal(deadline) {
		t.Fatalf("idle deadline after validation = %v, want %v, err = %v", after, deadline, err)
	}
	client.Get(sessionTestPath).AssertOK().AssertJSONPath("user", "42").AssertJSONPath("flash", "signed in")

	// A normal submission on the same route still persists session changes.
	client.WithHeader(csrfHeader, signedIn.CSRF).WithHeader("Precognition", "false").PostJSON(path, body).AssertOK()
	client.Get(sessionTestPath).AssertOK().AssertJSONPath("flash", "saved")
}

func TestOverlappingSessionWriteDoesNotResurrectLogout(t *testing.T) {
	loaded := make(chan struct{})
	finish := make(chan struct{})
	client := sessionClient(t, func(r *web.Request) *web.Response {
		close(loaded)
		<-finish
		r.Session().Put("delayed", true)
		return sessionStatusResponse(r)
	})
	guest := client.Get(sessionTestPath).AssertOK().JSON[sessionStatus]()
	signedIn := client.WithHeader(csrfHeader, guest.CSRF).PostJSON(sessionTestPath, nil).AssertOK()
	encryptedID := cookieValue(t, signedIn)
	token := signedIn.JSON[sessionStatus]().CSRF

	pending := make(chan *webtest.Response, 1)
	go func() {
		pending <- client.WithCookie(adminauth.SessionCookie, encryptedID).Get(sessionTestPath + "/pending")
	}()
	select {
	case <-loaded:
	case <-time.After(5 * time.Second):
		close(finish)
		t.Fatal("pending request did not reach the handler")
	}
	logout := client.WithHeader(csrfHeader, token).PostJSON(sessionTestPath+"/logout", nil)
	close(finish)
	logout.AssertOK().AssertJSONPath("user", "").AssertCookiePresent(adminauth.SessionCookie)
	select {
	case response := <-pending:
		response.AssertOK().AssertJSONPath("user", "42").AssertCookieMissing(adminauth.SessionCookie)
	case <-time.After(5 * time.Second):
		t.Fatal("pending request did not finish after logout")
	}
	replayed := client.WithCookie(adminauth.SessionCookie, encryptedID).Get(sessionTestPath).AssertOK().AssertJSONPath("user", "")
	if replayed.Request.Session().Has("delayed") {
		t.Fatal("the delayed request restored the revoked session")
	}
}

func TestForegroundSessionSavePreservesConcurrentSSORenewal(t *testing.T) {
	loaded := make(chan struct{})
	finish := make(chan struct{})
	client := sessionClient(t, func(r *web.Request) *web.Response {
		close(loaded)
		<-finish
		r.Session().Put("foreground-note", "saved")
		return sessionStatusResponse(r)
	}).FreezeSecond()
	guest := client.Get(sessionTestPath).AssertOK().JSON[sessionStatus]()
	signedIn := client.WithHeader(csrfHeader, guest.CSRF).PostJSON(sessionTestPath, nil).AssertOK()
	encryptedID, id := cookieValue(t, signedIn), signedIn.Request.Session().ID()
	renewBinding := func(value string) error {
		_, err := adminauth.RefreshRealtimeBinding(
			client.Context(), id, adminauth.SSOSessionKey, func(*session.Session) (string, error) { return value, nil },
		)
		return err
	}
	if err := renewBinding("previous"); err != nil {
		t.Fatal(err)
	}
	client.Travel(90 * time.Minute)

	pending := make(chan *webtest.Response, 1)
	go func() {
		pending <- client.WithHeader("Sec-Fetch-Mode", "navigate").
			WithCookie(adminauth.SessionCookie, encryptedID).Get(sessionTestPath + "/pending")
	}()
	select {
	case <-loaded:
	case <-time.After(5 * time.Second):
		close(finish)
		t.Fatal("pending request did not reach the handler")
	}
	err := renewBinding("renewed")
	close(finish)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case response := <-pending:
		response.AssertOK().AssertCookieMissing(adminauth.SessionCookie)
	case <-time.After(5 * time.Second):
		t.Fatal("pending response did not finish")
	}

	saved, deadline, err := adminauth.ReadRealtimeSession(client.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	binding, _ := saved.Value[string](adminauth.SSOSessionKey)
	note, _ := saved.Value[string]("foreground-note")
	if binding != "renewed" || note != "saved" || !deadline.Equal(client.Now().Add(2*time.Hour)) {
		t.Fatalf("binding=%q note=%q deadline=%s, now=%s", binding, note, deadline, client.Now())
	}
}

func sessionClient(t *testing.T, pending web.Handler) *laraveltest.Client {
	t.Helper()
	if testing.Short() {
		t.Skip("full suite")
	}

	app := laraveltest.New(t, laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "APP_URL": "https://example.com", "SESSION_DOMAIN": ".example.com",
			"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "sessions.sqlite"),
		}),
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: adminauth.Migrations(),
		Routes: laravel.Routes{Bare: func(route *routing.Router, _ *config.Config) {
			route.Get("/background", sessionStatusResponse).Middleware(web.MiddlewareFunc(adminauth.BackgroundSessions))
			group := route.Prefix(sessionTestPath).
				Middleware(web.MiddlewareFunc(adminauth.Sessions), web.MiddlewareFunc(adminauth.CSRF))
			group.Get("/", sessionStatusResponse)
			group.Post("/", func(r *web.Request) *web.Response {
				r.Session().Regenerate()
				r.Session().Put(session.UserIDKey, "42")
				r.Session().Flash("message", "signed in")
				return sessionStatusResponse(r)
			})
			group.Post("/logout", func(r *web.Request) *web.Response {
				r.Session().Invalidate()
				return sessionStatusResponse(r)
			})
			group.Post("/validate", func(r *web.Request) *web.Response {
				var input struct {
					Name string `json:"name"`
				}
				if err := r.ValidateInto(&input, rule.Field(&input.Name, rule.Required)); err != nil {
					return web.Fail(err)
				}
				r.Session().Flash("message", "saved")
				return sessionStatusResponse(r)
			}).Precognitive()
			if pending != nil {
				group.Get("/pending", pending)
			}
		}},
	})
	app.Command("migrate --force").AssertSuccessful()
	return app
}

func sessionStatusResponse(r *web.Request) *web.Response {
	user, _ := r.Session().Value[string](session.UserIDKey)
	flash, _ := r.Session().Value[string]("message")
	return web.JSON(sessionStatus{
		CSRF: r.Session().Token(), User: user, Flash: flash, Binding: adminauth.DocumentSessionBinding(r),
	})
}

func cookieValue(t *testing.T, res *webtest.Response) string {
	t.Helper()

	response := &http.Response{Header: res.Header}
	for _, c := range response.Cookies() {
		if c.Name == adminauth.SessionCookie {
			return cookie.Unescape(c.Value)
		}
	}
	t.Fatal("response lacks the encrypted Flint cookie")
	return ""
}

func TestBackgroundReadsAndLegacyDeadline(t *testing.T) {
	client := sessionClient(t, nil).FreezeSecond()
	login := func() *webtest.Response {
		page := client.Get(sessionTestPath).AssertOK()
		return client.Post(sessionTestPath, url.Values{"_token": {page.JSON[sessionStatus]().CSRF}}).AssertOK()
	}
	first := login()
	cookie := cookieValue(t, first)
	client.Travel(100 * time.Minute)
	client.WithCookie(adminauth.SessionCookie, cookie).Get("/background").AssertOK().AssertJSONPath("user", "42")
	client.Travel(20 * time.Minute)
	client.WithCookie(adminauth.SessionCookie, cookie).Get(sessionTestPath).AssertOK().AssertJSONPath("user", "")

	current := login()
	legacyCookie := cookieValue(t, current)
	id := current.Request.Session().ID()
	ctx := client.Context()
	rows := db.Table("flint_admin_sessions")
	old := db.Values{"expires_at": nil, "idle_expires_at": nil, "last_activity": client.Now().Add(-100 * time.Minute)}
	if _, err := rows.WhereEq("id", id).Update(ctx, old); err != nil {
		t.Fatal(err)
	}
	migrations := adminauth.Migrations()
	for _, m := range migrations {
		if strings.HasSuffix(m.Name, "_flint_admin_session_deadlines") {
			for range 2 {
				if err := m.Run(ctx); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	client.Travel(19 * time.Minute)
	client.WithCookie(adminauth.SessionCookie, legacyCookie).Get(sessionTestPath).AssertOK().AssertJSONPath("user", "42")
	client.Travel(time.Minute)
	client.WithCookie(adminauth.SessionCookie, legacyCookie).Get(sessionTestPath).AssertOK().AssertJSONPath("user", "")
}

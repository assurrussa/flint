package adminauth

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json/jsontext"
	"errors"
	"maps"
	"mime"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/cookie"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lottery"
	"go.laravel.com/session"
	"go.laravel.com/str"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
)

// SessionVersionKey binds an independent session to its account security version.
const SessionVersionKey = "flint.admin.secver"

// SessionCookie identifies the isolated Flint session cookie.
const SessionCookie = "flint_admin_session"

const sessionLifetime = 2 * time.Hour

// CSRFMismatchHeader marks a request rejected before reaching the action.
const CSRFMismatchHeader = "X-Flint-CSRF-Mismatch"

type sessionCookieContextKey struct{}

// WithSessionCookie selects the validated cookie name for this application.
func WithSessionCookie(ctx context.Context, name string) context.Context {
	if name == "" || name == SessionCookie {
		return ctx
	}
	return context.WithValue(ctx, sessionCookieContextKey{}, name)
}

// Sessions loads the Flint session from its own cookie and primary database.
func Sessions(r *web.Request, next web.Next) *web.Response {
	return serveSession(r, next, true)
}

// BackgroundSessions loads and persists the session without extending inactivity.
func BackgroundSessions(r *web.Request, next web.Next) *web.Response {
	return serveSession(r, next, false)
}

func sessionCookieName(r *web.Request) string {
	name, _ := r.Context().Value(sessionCookieContextKey{}).(string)
	if name == "" {
		return SessionCookie
	}
	return name
}

func serveSession(r *web.Request, next web.Next, interactive bool) *web.Response {
	name := sessionCookieName(r)
	cookieCount := len(r.CookiesNamed(name))
	recovering := cookieCount > 1
	if recovering && !isLoginPage(r) {
		return web.Text("Ambiguous Flint session cookie.").WithStatus(419).
			WithHeader("Cache-Control", "private, no-store")
	}

	encrypter, err := crypt.From(r)
	if err != nil {
		return web.Fail(err)
	}
	source := sessionCookieSource(r, name, cookieCount)
	var current *session.Session
	var loaded loadedSession
	if recovering {
		// Neither incoming cookie identifies a session we can load or revoke.
		r.SetCookies(slices.DeleteFunc(slices.Clone(r.Cookies()), func(c *http.Cookie) bool {
			return c.Name == name
		}))
		current = session.New("", nil)
	} else {
		current, loaded, err = loadSession(r, encrypter, source)
		if err != nil {
			return web.Fail(err)
		}
	}
	r.SetSession(current)
	// Laravel marks opted-in routes before session middleware. Keep the
	// authenticated session and CSRF recovery available throughout validation.
	live := r.IsPrecognitive()
	if !live && lottery.Odds(1, 50).Draw(r) {
		if err := collectSessions(r); err != nil {
			r.Report(err)
		}
		if err := pruneExpiredProofs(r); err != nil {
			r.Report(err)
		}
	}

	request := bindCSRFRecovery(panelweb.WithServerSession(r), encrypter, loaded.id)
	request = request.WithContext(context.WithValue(request.Context(), loadedSessionKey{}, &loaded))
	response := next(request)
	response.Header.Set("Cache-Control", "private, no-store")
	if live || response.Header.Get(CSRFRecoveryHeader) != "" {
		return response
	}
	if loaded.id == "" && response.Status >= http.StatusBadRequest && len(current.Destroyed()) == 0 {
		return response
	}

	current.AgeFlash()
	touch := interactive && response.Status < http.StatusBadRequest &&
		(ForegroundNavigation(r) || (r.Method != http.MethodGet && r.Method != http.MethodHead))
	if err := saveSession(r, encrypter, current, loaded, touch); err != nil {
		return sessionSaveFailure(err)
	}
	if current.ID() != loaded.id || source != name && loaded.id != "" && response.Status < http.StatusBadRequest {
		// Issue a cookie for a new session ID or an adopted local session.
		// Bypass Laravel's host Domain defaults.
		fresh := sessionCookie(r, encrypter, name, current.ID()) //nolint:gosec // sessionCookie enforces Secure on HTTPS.
		if until := rememberedUntil(current); !until.IsZero() {
			fresh.Expires = until.UTC()
			fresh.MaxAge = max(1, int((until.Sub(date.Now(r))+time.Second-1)/time.Second))
		}
		if recovering {
			expireConflictingSessionCookies(r, response, name, fresh.Secure)
		}
		response.Header.Add("Set-Cookie", fresh.String())
	}
	return response
}

func sessionSaveFailure(err error) *web.Response {
	if errors.Is(err, ErrInvalid) {
		return web.Abort(http.StatusForbidden).WithHeader("Cache-Control", "private, no-store")
	}
	if errors.Is(err, ErrExpired) {
		return web.Text("Session expired. Sign in again.").WithStatus(419).WithHeader("Cache-Control", "private, no-store")
	}
	return web.Fail(err)
}

func sessionCookieSource(r *web.Request, name string, count int) string {
	// Adopt a legacy session only on a safe request without a scoped cookie.
	if name != SessionCookie && count == 0 && (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
		len(r.CookiesNamed(SessionCookie)) == 1 {
		return SessionCookie
	}
	return name
}

func isLoginPage(r *web.Request) bool {
	return (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
		r.URL.EscapedPath() == panelweb.URL(panelweb.BasePath(r.Context()), panelweb.AdminLoginPath)
}

func expireConflictingSessionCookies(r *web.Request, response *web.Response, name string, secure bool) {
	// Cookie headers omit Path and Domain. Expire the scopes that could have
	// reached the login page. The fresh cookie replaces the host-only cookie under the panel base.
	base := panelweb.BasePath(r.Context())
	paths := []string{"/", base, panelweb.URL(base, panelweb.AdminLoginPath)}
	if base != "/" {
		paths = append(paths, base+"/")
	}
	domains := []string{""}
	configured := strings.ToLower(strings.TrimPrefix(config.From(r).Session.Domain, "."))
	if configured != "" {
		domains = append(domains, configured)
	}
	host := r.Host
	if hostname, _, err := net.SplitHostPort(host); err == nil {
		host = hostname
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if len(host) <= 253 && net.ParseIP(strings.Trim(host, "[]")) == nil {
		for strings.Contains(host, ".") {
			if host != configured {
				domains = append(domains, host)
			}
			_, host, _ = strings.Cut(host, ".")
		}
	}
	for _, domain := range domains {
		for _, path := range paths {
			if domain == "" && path == base {
				continue
			}
			expired := http.Cookie{ //nolint:gosec // Use the same Secure policy as the fresh session cookie.
				Name: name, Path: path, Domain: domain, MaxAge: -1, Expires: time.Unix(1, 0),
				Secure: secure, HttpOnly: true, SameSite: http.SameSiteLaxMode,
			}
			if expired.Valid() == nil {
				response.Header.Add("Set-Cookie", expired.String())
			}
		}
	}
}

type loadedSessionKey struct{}

type loadedSession struct {
	social         *socialExchange
	id, ciphertext string
	encoded        []byte
}

func loadSession(r *web.Request, encrypter *crypt.Encrypter, name string) (*session.Session, loadedSession, error) {
	sent := r.CookieValue(name)
	if sent == "" || len(sent) > 1024 {
		return session.New("", nil), loadedSession{}, nil
	}
	id, ok := cookie.Decrypt(encrypter, name, sent)
	if !ok || !session.ValidID(id) {
		return session.New("", nil), loadedSession{}, nil
	}
	row, err := sessionByID(r, id, false)
	if db.IsNotFound(err) {
		return session.New("", nil), loadedSession{}, nil
	}
	if err != nil {
		return nil, loadedSession{}, err
	}
	decoded, err := encrypter.DecryptString(row.Payload)
	if err == nil {
		current := session.New(id, []byte(decoded))
		return current, loadedSession{id: id, ciphertext: row.Payload, encoded: current.Encode()}, nil
	}
	// A payload written with a removed key no longer authenticates the browser.
	return session.New("", nil), loadedSession{}, nil
}

func saveSession(r *web.Request, encrypter *crypt.Encrypter, current *session.Session, loaded loadedSession, touch bool) error {
	now := date.Now(r)
	id := current.ID()
	if id == loaded.id {
		return saveExistingSession(r, encrypter, current, loaded, now, touch)
	}
	data := sessionPayload(encrypter, current)
	data["id"], data["last_activity"] = id, now
	data["ip_address"], data["user_agent"] = r.IP(), str.Take(r.UserAgent(), 500)
	newSessionDeadlines(current, now, data)
	return db.Transaction(r, func(tx context.Context) error {
		if err := loaded.deleteForRotation(tx); err != nil {
			return err
		}
		return sessionRows(tx).Insert(tx, data)
	})
}

func (loaded loadedSession) deleteForRotation(tx context.Context) error {
	if loaded.id == "" {
		return nil
	}
	q := activeSessionRows(tx).WhereEq("id", loaded.id)
	mismatch := ErrExpired
	if loaded.social != nil {
		q = matchingSessionPayload(tx, q, loaded.ciphertext)
		mismatch = ErrInvalid
	}
	n, err := q.Delete(tx)
	if err != nil {
		return err
	}
	if n != 1 {
		return mismatch
	}
	if loaded.social != nil {
		return loaded.social.lockProvider(tx)
	}
	return nil
}

func sessionPayload(encrypter *crypt.Encrypter, current *session.Session) db.Values {
	userID, _ := current.Value[string](session.UserIDKey)
	data := db.Values{"payload": encrypter.EncryptString(string(current.Encode())), "user_id": nil}
	if userID != "" {
		data["user_id"] = userID
	}
	return data
}

func saveExistingSession(
	r *web.Request, encrypter *crypt.Encrypter, current *session.Session, loaded loadedSession, now time.Time, touch bool,
) error {
	activity := db.Values{}
	if touch {
		activity["last_activity"] = now
		activity["ip_address"], activity["user_agent"] = r.IP(), str.Take(r.UserAgent(), 500)
		// The column supplies the CASE result type when its value is NULL.
		activity[idleColumn] = db.Raw(
			"CASE WHEN idle_expires_at IS NULL THEN idle_expires_at ELSE ? END",
			now.Add(sessionLifetime).UnixMilli(),
		)
	}
	query := activeSessionRows(r).WhereEq("id", loaded.id)
	if equalSessionPayload(current.Encode(), loaded.encoded) {
		if !touch {
			return nil
		}
		_, err := query.Update(r, activity)
		return err
	}

	update := sessionPayload(encrypter, current)
	maps.Copy(update, activity)
	n, err := matchingSessionPayload(r, query, loaded.ciphertext).Update(r, update)
	if err != nil || n != 0 || !touch {
		return err
	}
	return saveAfterSessionConflict(r, encrypter, current, loaded, activity)
}

func saveAfterSessionConflict(
	ctx context.Context, encrypter *crypt.Encrypter, current *session.Session, loaded loadedSession, activity db.Values,
) error {
	return db.Transaction(ctx, func(tx context.Context) error {
		row, err := sessionByID(tx, loaded.id, true)
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		decoded, err := encrypter.DecryptString(row.Payload)
		if err != nil {
			return err
		}
		latest := session.New(row.ID, []byte(decoded))
		base := session.New(row.ID, loaded.encoded)
		renewedBinding := latest.Get(SSOSessionKey)
		base.Forget(SSOSessionKey)
		latest.Forget(SSOSessionKey)
		// If another writer only renewed the provider binding, keep that
		// binding alongside this request's own state changes. Otherwise keep
		// the authoritative payload and apply only foreground activity.
		if equalSessionPayload(base.Encode(), latest.Encode()) {
			if renewedBinding != nil {
				current.Put(SSOSessionKey, renewedBinding)
			} else {
				current.Forget(SSOSessionKey)
			}
			maps.Copy(activity, sessionPayload(encrypter, current))
		}
		_, err = activeSessionRows(tx).WhereEq("id", row.ID).Update(tx, activity)
		return err
	})
}

func equalSessionPayload(left, right []byte) bool {
	if bytes.Equal(left, right) {
		return true
	}
	// Laravel's JSON encoder does not promise stable object member order.
	a, b := jsontext.Value(bytes.Clone(left)), jsontext.Value(bytes.Clone(right))
	order := jsontext.ReorderRawObjects(true)
	return a.Format(order) == nil && b.Format(order) == nil && bytes.Equal(a, b)
}

func sessionCookie(r *web.Request, encrypter *crypt.Encrypter, name, id string) *http.Cookie {
	return &http.Cookie{ //nolint:gosec // G124: Secure is enforced for HTTPS while supporting local HTTP.
		Name:     name,
		Value:    cookie.Escape(cookie.Encrypt(encrypter, name, id)),
		Path:     panelweb.BasePath(r.Context()),
		HttpOnly: true,
		Secure:   r.IsSecure() || strings.HasPrefix(config.From(r).App.URL, "https://"),
		SameSite: http.SameSiteLaxMode,
	}
}

// CSRF checks unsafe requests against the current Flint session token.
func CSRF(r *web.Request, next web.Next) *web.Response {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return next(r)
	}
	recovery := csrfRecovery(r)
	if recovery == csrfSessionChanged || recovery == csrfUnavailable {
		return web.Text("CSRF recovery unavailable.").WithStatus(419).WithHeader(CSRFRecoveryHeader, recovery)
	}

	sent := r.Header.Get("X-CSRF-TOKEN")
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if sent == "" && (mediaType == "application/x-www-form-urlencoded" || mediaType == "multipart/form-data") {
		var form struct {
			Token string `json:"_token"` //nolint:tagliatelle // Laravel forms submit the CSRF token as _token.
		}
		if err := r.BindInto(&form); err != nil {
			return web.Fail(err)
		}
		sent = form.Token
	}
	if sent == "" || subtle.ConstantTimeCompare([]byte(sent), []byte(r.Session().Token())) != 1 {
		response := web.Text("CSRF token mismatch.").WithStatus(419).WithHeader(CSRFMismatchHeader, "1")
		if recovery == csrfSameSession {
			response.WithHeader(CSRFRecoveryHeader, recovery).WithHeader(CSRFTokenHeader, r.Session().Token())
		}
		if recovery == csrfWithoutFetchSite {
			response.WithHeader(CSRFRecoveryHeader, csrfUnavailable)
		}
		return response
	}
	return next(r)
}

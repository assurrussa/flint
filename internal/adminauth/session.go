package adminauth

import (
	"crypto/subtle"
	"mime"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/cookie"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/lottery"
	"go.laravel.com/session"
	"go.laravel.com/str"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
)

// SessionCookie identifies the isolated Flint session cookie.
const SessionCookie = "flint_admin_session"

const sessionLifetime = 2 * time.Hour

// Sessions loads the Flint session from its own cookie and primary database.
func Sessions(r *web.Request, next web.Next) *web.Response {
	encrypter, err := crypt.From(r)
	if err != nil {
		return web.Fail(err)
	}
	store := session.NewDatabaseStore(db.Writer(r), panelstore.Table(r, panelstore.AdminSessions), sessionLifetime)
	current, loadedID, err := loadSession(r, store, encrypter)
	if err != nil {
		return web.Fail(err)
	}
	r.SetSession(current)
	if lottery.Odds(1, 50).Draw(r) {
		if err := store.CollectGarbage(r); err != nil {
			r.Report(err)
		}
	}

	response := next(panelweb.WithServerSession(r))
	response.Header.Set("Cache-Control", "private, no-store")
	if loadedID == "" && response.Status >= http.StatusBadRequest && len(current.Destroyed()) == 0 {
		return response
	}

	current.AgeFlash()
	if err := saveSession(r, store, encrypter, current, loadedID); err != nil {
		return web.Fail(err)
	}
	if current.ID() != loadedID {
		// Only issue a cookie for a new session ID so a delayed response cannot
		// overwrite a rotated ID. Bypass Laravel's host Domain defaults.
		response.Header.Add("Set-Cookie", sessionCookie(r, encrypter, current.ID()).String())
	}
	return response
}

func loadSession(r *web.Request, store session.Store, encrypter *crypt.Encrypter) (*session.Session, string, error) {
	sent := r.CookieValue(SessionCookie)
	if sent == "" || len(sent) > 1024 {
		return session.New("", nil), "", nil
	}
	id, ok := cookie.Decrypt(encrypter, SessionCookie, sent)
	if !ok || !session.ValidID(id) {
		return session.New("", nil), "", nil
	}
	payload, err := store.Read(r, id)
	if err != nil {
		return nil, "", err
	}
	if payload == nil {
		return session.New("", nil), "", nil
	}
	decoded, err := encrypter.DecryptString(string(payload))
	if err == nil {
		return session.New(id, []byte(decoded)), id, nil
	}
	// A payload written with a removed key no longer authenticates the browser.
	return session.New("", nil), "", nil
}

func saveSession(
	r *web.Request, store session.Store, encrypter *crypt.Encrypter, current *session.Session, loadedID string,
) error {
	for _, id := range current.Destroyed() {
		if err := store.Destroy(r, id); err != nil {
			return err
		}
	}
	id := current.ID()
	userID, _ := current.Value[string](session.UserIDKey)
	payload := encrypter.EncryptString(string(current.Encode()))
	return store.Write(r, id, []byte(payload), session.Write{
		Existing: id == loadedID, IP: r.IP(), UserAgent: str.Take(r.UserAgent(), 500), UserID: userID,
	})
}

func sessionCookie(r *web.Request, encrypter *crypt.Encrypter, id string) *http.Cookie {
	return &http.Cookie{ //nolint:gosec // G124: Secure is enforced for HTTPS while supporting local HTTP.
		Name:     SessionCookie,
		Value:    cookie.Escape(cookie.Encrypt(encrypter, SessionCookie, id)),
		Path:     panelweb.PanelPath,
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
		return web.Text("CSRF token mismatch.").WithStatus(419)
	}
	return next(r)
}

package adminauth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"

	"go.laravel.com/crypt"
	"go.laravel.com/session"
	"go.laravel.com/view"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	// SessionBindingHeader carries the original page's opaque Flint session binding.
	SessionBindingHeader = "X-Flint-Session-Binding"
	// CSRFRecoveryHeader tells the client whether it may refresh a rejected form.
	CSRFRecoveryHeader = "X-Flint-CSRF-Recovery"
	// CSRFTokenHeader supplies the current token for a verified same-session retry.
	CSRFTokenHeader = "X-Flint-CSRF-Token" // #nosec G101 -- This constant identifies the HTTP header.

	csrfSameSession      = "same-session"
	csrfSessionChanged   = "session-changed"
	csrfUnavailable      = "unavailable"
	csrfWithoutFetchSite = "no-fetch-site"
)

type loadedSessionIDKey struct{}

func bindCSRFRecovery(r *web.Request, encrypter *crypt.Encrypter, loadedID string) *web.Request {
	r = r.WithContext(context.WithValue(r.Context(), loadedSessionIDKey{}, loadedID))
	r = view.Share(r, "flintHistoryFormResponse", r.Method != http.MethodGet && r.Method != http.MethodHead)
	return view.Share(r, "flintSessionBinding", func() string {
		return csrfSessionBinding(r, encrypter)
	})
}

// DocumentSessionBinding captures the native form binding before a guest
// document detaches its session from the Inertia serializer.
func DocumentSessionBinding(r *web.Request) string {
	if _, ok := r.Context().Value(loadedSessionIDKey{}).(string); !ok || !r.HasSession() {
		return ""
	}
	encrypter, err := crypt.From(r)
	if err != nil {
		return ""
	}
	return csrfSessionBinding(r, encrypter)
}

func csrfSessionBinding(r *web.Request, encrypter *crypt.Encrypter) string {
	current := r.Session()
	user, _ := current.Value[string](session.UserIDKey)
	authority := panelstore.Table(r, panelstore.AdminSessions) + "\x00" + sessionCookieName(r) + "\x00" + user
	return digestWithKey(encrypter.Keys()[0], "csrf-session-binding", authority, current.ID())
}

// csrfRecovery classifies opt-in requests before token validation, so an
// enhanced retry cannot run under a different session even with its token.
func csrfRecovery(r *web.Request) string {
	header := r.Header.Values(SessionBindingHeader)
	if len(header) == 0 {
		return ""
	}
	site := r.Header.Get("Sec-Fetch-Site")
	if len(header) != 1 || len(header[0]) != sha256.Size*2 || (site != "" && site != "same-origin") {
		return csrfUnavailable
	}
	if _, err := hex.DecodeString(header[0]); err != nil {
		return csrfUnavailable
	}
	loadedID, _ := r.Context().Value(loadedSessionIDKey{}).(string)
	if loadedID == "" || loadedID != r.Session().ID() {
		return csrfSessionChanged
	}
	encrypter, err := crypt.From(r)
	if err != nil {
		return csrfUnavailable
	}
	if subtle.ConstantTimeCompare([]byte(header[0]), []byte(csrfSessionBinding(r, encrypter))) != 1 {
		return csrfSessionChanged
	}
	if site == "" {
		// Proxies and older browsers can omit Fetch Metadata. The normal
		// token still authenticates the request, but cannot be refreshed here.
		return csrfWithoutFetchSite
	}
	return csrfSameSession
}

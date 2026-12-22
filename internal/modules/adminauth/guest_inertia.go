package adminauth

import (
	"encoding/json"
	"html/template"
	"net/http"
	"net/url"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/locale"
	"github.com/assurrussa/flint/internal/panelweb"
)

const (
	GuestPage       = "Flint/Guest"
	attemptQuery    = "attempt"
	guestLogin      = "login"
	guestSetup      = "setup"
	guestInvitation = "invitation"
	guestSecurity   = "security"
)

type guestDocument struct {
	Screen    string            `json:"screen"`
	Language  string            `json:"language"`
	Mode      string            `json:"mode"`
	Brand     string            `json:"brand"`
	Logo      string            `json:"logo,omitempty"`
	LogoLight string            `json:"logoLight,omitempty"`
	LogoDark  string            `json:"logoDark,omitempty"`
	Labels    map[string]string `json:"labels"`
	View      guestScreenView   `json:"view"`
}

// These Inertia pages start at a document boundary so one-time material is
// never in serialized page props, an X-Inertia response or Inertia history.
func guestAuthPage(
	r *web.Request, screen string, data map[string]any, title string, status int, privateReferrer bool,
) *web.Response {
	request := r.Clone(r.Context())
	request.Header.Del("X-Inertia")
	appearance, _ := r.Context().Value(authAppearanceKey{}).(authAppearance)
	canonicalURL := guestHistoryURL(r.URL, data, screen == guestLogin, appearance.Locales)
	request.RequestURI = canonicalURL
	guest := r.WithHTTP(request)
	language := GuestLanguage(r)
	doc := guestDocument{
		Screen: screen, Language: language, Mode: appearance.Mode, Brand: appearance.Name,
		Logo: appearance.LogoURL, LogoLight: appearance.LogoLightURL, LogoDark: appearance.LogoDarkURL,
		Labels: make(map[string]string),
	}
	for _, key := range []string{
		"Interface", "Language", "Scan this QR code with your authenticator app.",
		"QR code for your authenticator app", "Enter this setup key in your authenticator and choose a time-based code.",
		"Store these codes privately. Each works once.",
	} {
		doc.Labels[key] = Text(language, key)
	}
	var notice string
	binding := adminauth.DocumentSessionBinding(guest)
	var csrf string
	if guest.HasSession() {
		session := guest.Session()
		csrf = session.Token()
		if guest.Method == http.MethodGet && session.Exists(GuestAuthNoticeKey) {
			notice = GuestAuthNotice
		}
		// Do not share validation/flash state or establish new admin history keys.
		guest.SetSession(nil)
		defer guest.SetSession(session)
	}
	doc.View = makeGuestScreen(
		screen, title, notice, panelweb.BasePath(r.Context()),
		language, appearance.Mode, appearance.Locales, data,
	)
	encoded, err := json.Marshal(doc)
	if err != nil {
		return web.Fail(err)
	}
	referrer := "strict-origin"
	if privateReferrer {
		referrer = "no-referrer"
	}
	middleware := inertia.Middleware{RootView: "flint::app"}
	return middleware.Handle(guest, func(r *web.Request) *web.Response {
		inertia.WithoutSSR(r)
		inertia.ViewData(r, "locale", language)
		inertia.ViewData(r, "palette", appearance.Palette)
		inertia.ViewData(r, "mode", appearance.Mode)
		inertia.ViewData(r, "brandName", Text(language, title)+" · "+appearance.Name)
		inertia.ViewData(r, "documentURL", canonicalURL)
		inertia.ViewData(r, "documentCSRF", csrf)
		inertia.ViewData(r, "documentBinding", binding)
		inertia.ViewData(r, "documentStyle", appearance.Style)
		inertia.ViewData(r, "documentReferrer", referrer)
		inertia.ViewData(r, "documentData", template.JS(encoded)) // #nosec G203 -- JSON escapes script terminators.
		return web.Handler(func(*web.Request) *web.Response {
			return inertia.Render(GuestPage).WithStatus(status)
		}).Respond(r)
	})
}

// Inertia writes its page URL to browser history on initialization. Keep the
// public presentation and reset mode, never OAuth codes, fragments or proofs.
func guestHistoryURL(target *url.URL, data map[string]any, loginPage bool, locales locale.Options) string {
	query, safe := target.Query(), url.Values{}
	if language, ok := matchGuestLocale(query.Get("lang"), locales); ok {
		safe.Set("lang", language)
	}
	if theme := query.Get("theme"); validGuestMode(theme) {
		safe.Set("theme", theme)
	}
	for _, key := range []string{"manual", "fresh"} {
		if query.Get(key) == "1" {
			safe.Set(key, "1")
		}
	}
	// Preserve only session-validated navigation identifiers. The initial
	// login page can carry its bound attempt into a later GET, including after
	// invalid credentials in a native POST response.
	for _, entry := range []struct{ query, view string }{
		{attemptQuery, attemptQuery},
		{attemptQuery, ssoAttemptField},
		{"linkIntent", "SSOLinkIntent"},
		{providerQuery, ssoProviderField},
	} {
		allowNewAttempt := loginPage && entry.view == attemptQuery
		if value, ok := data[entry.view].(string); ok && value != "" && (allowNewAttempt || value == query.Get(entry.query)) {
			safe.Set(entry.query, value)
		}
	}
	path := target.EscapedPath()
	if len(safe) != 0 {
		return path + "?" + safe.Encode()
	}
	return path
}

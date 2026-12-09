package flint

import (
	"html/template"
	"net/url"

	"go.laravel.com/inertia"
	"go.laravel.com/view"
	"go.laravel.com/web"
)

const guestPage = "Flint/Guest"

// The guest response lives at a document boundary. Native forms keep their
// ordinary HTTP statuses, CSRF handlers and redirects. The sensitive form
// fragment belongs to root view data, never to Inertia page props or history.
func guestAuthPage(
	r *web.Request, name string, data map[string]any, title string, status int, privateReferrer bool,
) *web.Response {
	request := r.Clone(r.Context())
	request.Header.Del("X-Inertia")
	// Only explicitly permitted view and navigation options can enter the page URL.
	canonicalURL := guestHistoryURL(r.URL, data, name == "flint::login")
	request.RequestURI = canonicalURL
	guest := r.WithHTTP(request)

	fragment, err := view.Render(guest, name, data)
	if err != nil {
		return web.Fail(err)
	}
	head, err := view.Render(guest, "flint::auth-layout", data)
	if err != nil {
		return web.Fail(err)
	}
	// Render forms and session binding before detaching the session for the
	// synchronous Inertia adapter. The guest envelope must not consume or
	// serialize admin page flash/errors. Outer security middleware still
	// receives and persists the original session.
	var csrf string
	if guest.HasSession() {
		session := guest.Session()
		csrf = session.Token()
		guest.SetSession(nil)
		defer guest.SetSession(session)
	}
	referrer := "strict-origin"
	if privateReferrer {
		referrer = "no-referrer"
	}
	// The guest envelope contains no sensitive state. Do not create new
	// Inertia history keys after native logout has erased the staff keys.
	middleware := inertia.Middleware{RootView: "flint::app"}
	return middleware.Handle(guest, func(r *web.Request) *web.Response {
		inertia.WithoutSSR(r)
		inertia.ViewData(r, "guest", true)
		inertia.ViewData(r, "guestURL", canonicalURL)
		inertia.ViewData(r, "guestContent", template.HTML(fragment)) // #nosec G203 -- Rendered by Laravel's auto-escaping view engine.
		inertia.ViewData(r, "guestHead", template.HTML(head))        // #nosec G203 -- Rendered by Laravel's auto-escaping view engine.
		inertia.ViewData(r, "guestCSRF", csrf)
		inertia.ViewData(r, "guestTitle", authText(guestLanguage(r), title))
		inertia.ViewData(r, "guestReferrer", referrer)
		return web.Handler(func(*web.Request) *web.Response {
			return inertia.Render(guestPage).WithStatus(status)
		}).Respond(r)
	})
}

// Inertia writes its page URL to browser history on initialization. Keep the
// public presentation and reset mode, never OAuth codes, fragments or proofs.
func guestHistoryURL(target *url.URL, data map[string]any, loginPage bool) string {
	query, safe := target.Query(), url.Values{}
	if language := query.Get("lang"); language == "en" || language == "ru" {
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
	const attemptQuery = "attempt"
	for _, entry := range []struct{ query, view string }{
		{attemptQuery, attemptQuery}, {attemptQuery, "SSOAttempt"}, {"linkIntent", "SSOLinkIntent"},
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

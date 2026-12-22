package adminauth

import (
	"context"
	"html/template"
	"net/http"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/view"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/appearance"
	"github.com/assurrussa/flint/internal/locale"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
)

const (
	authLanguageCookie = "flint_guest_language"
	ThemeModeLight     = "light"
	ThemeModeDark      = "dark"
	authThemeCookie    = "flint_guest_theme"
)

type authAppearanceKey struct{}

type authAppearance struct {
	appearance.PublicBrand
	FaviconURL            string
	Locale, Mode, Palette string
	Style                 template.CSS
}

// Guest preferences are plain, allowlisted presentation values shared by the
// host and independent login. The host's EncryptCookies middleware removes
// unencrypted values from Laravel's session-facing cookie list.
func guestPreference(r *web.Request, name string) string {
	cookie, err := r.Request.Cookie(name)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// GuestLanguage resolves a public language without loading a protected profile.
func GuestLanguage(r *web.Request) string {
	if language := locale.Base(r.URL.Query().Get("lang")); language == "ru" || language == "en" {
		return language
	}
	if language := locale.Base(guestPreference(r, authLanguageCookie)); language == "ru" || language == "en" {
		return language
	}
	first, _, _ := strings.Cut(strings.ToLower(r.Header.Get("Accept-Language")), ",")
	primary, _, _ := strings.Cut(first, "-")
	primary, _, _ = strings.Cut(primary, ";")
	if strings.TrimSpace(primary) == "ru" {
		return "ru"
	}
	return "en"
}

func validGuestMode(value string) bool {
	return value == "system" || value == ThemeModeLight || value == ThemeModeDark
}

func guestMode(r *web.Request) string {
	if mode := r.URL.Query().Get("theme"); validGuestMode(mode) {
		return mode
	}
	if mode := guestPreference(r, authThemeCookie); validGuestMode(mode) {
		return mode
	}
	return "system"
}

func guestPresentation(r *web.Request, projectAppearance bool) *web.Request {
	theme := appearance.DefaultProject()
	brand := appearance.PublicBrand{Name: "Flint"}
	if projectAppearance {
		if saved, err := (appearance.ProjectStore{}).Read(r.Context()); err == nil {
			theme = saved
		}
		if saved, err := appearance.ReadBrand(r.Context()); err == nil {
			brand = saved
		}
	}
	language, mode := GuestLanguage(r), guestMode(r)
	value := authAppearance{
		PublicBrand: brand, FaviconURL: "/favicon.ico", Locale: language, Mode: mode,
		Palette: theme.Palette, Style: appearance.AuthStyle(theme),
	}
	ctx := adminauth.WithMailPresentation(r.Context(), language, brand.Name)
	r = r.WithContext(context.WithValue(ctx, authAppearanceKey{}, value))
	r = view.Share(r, "flintAppearance", value)
	return view.Share(r, "flintTranslate", func(text string) string { return Text(language, text) })
}

func rememberGuestPreferences(r *web.Request, response *web.Response) *web.Response {
	query := r.URL.Query()
	for _, preference := range []struct{ cookie, value string }{
		{authLanguageCookie, query.Get("lang")}, {authThemeCookie, query.Get("theme")},
	} {
		valid := validGuestMode(preference.value)
		if preference.cookie == authLanguageCookie {
			valid = preference.value == "ru" || preference.value == "en"
		}
		if valid {
			cookie := (&http.Cookie{ //nolint:gosec // HTTPS uses Secure; local HTTP development uses the same guest preferences.
				Name: preference.cookie, Value: preference.value, Path: "/", MaxAge: 365 * 24 * 60 * 60,
				HttpOnly: true, SameSite: http.SameSiteLaxMode,
				Secure: r.IsSecure() || strings.HasPrefix(config.From(r).App.URL, "https://"),
			}).String()
			response.Header.Add("Set-Cookie", cookie)
		}
	}
	return response
}

func (h *Handler) PresentAdminAuth(r *web.Request, next web.Next) *web.Response {
	if r.Method == http.MethodPost && r.URL.Path == panelweb.URL(panelweb.BasePath(r.Context()), "/settings/brand") {
		limitBrandUploads(r)
	}
	// These entry points only support document visits. Force the boundary
	// before issuing a guest cookie or preparing SSO state. The callback and
	// authenticated account settings are not guest form links.
	if r.Method == http.MethodGet && r.Header.Get("X-Inertia") != "" && h.isGuestForm(r) {
		return inertia.Location(r.URL.RequestURI()).WithHeader("Vary", "X-Inertia")
	}
	if r.URL.Path != h.config.LoginURL && !strings.HasPrefix(r.URL.Path, panelweb.URL(panelweb.BasePath(r.Context()), "/auth/")) &&
		!h.invitationAuthPage(r.URL.Path) {
		return next(r)
	}
	return rememberGuestPreferences(r, next(guestPresentation(r, h.hasAppearance)))
}

func (h *Handler) isGuestForm(r *web.Request) bool {
	switch r.URL.Path {
	case h.config.LoginURL, h.url(adminSetupPath), h.authPath("factor"), h.authPath("forgot"),
		h.authPath("recover"), h.authPath("reset"), h.authPath("sso"):
		return true
	default:
		return h.invitation != nil && r.Route().Name == "flint.admin.invitation"
	}
}

func (h *Handler) invitationAuthPage(path string) bool {
	if h.invitation == nil {
		return false
	}
	switch path {
	case h.url(panelweb.InvitationSettings), h.url(adminInvitationRecovery), h.url(adminInvitationResend):
		return true
	default:
		return false
	}
}

// GuestAuthView renders a host-owned form with Flint's public brand and guest
// preferences. The host uses the same prefix as its project appearance module.
func GuestAuthView(r *web.Request, tablePrefix, name string, data any) *web.Response {
	if tablePrefix == "" {
		tablePrefix = panelstore.DefaultPrefix
	}
	r = r.WithContext(panelstore.WithPrefix(r.Context(), tablePrefix))
	presented := guestPresentation(r, true)
	return rememberGuestPreferences(r, web.Handler(func(*web.Request) *web.Response {
		return web.View(name, data).WithHeader("Cache-Control", "private, no-store")
	}).Respond(presented))
}

func limitBrandUploads(r *web.Request) {
	limits := r.Limits()
	if maximum := int64(2*appearance.BrandUploadLimit + 65536); limits.Uploads < 0 || limits.Uploads > maximum {
		limits.Uploads = maximum
	}
	if limits.Files < 0 || limits.Files > 2 {
		limits.Files = 2
	}
	r.SetLimits(limits)
}

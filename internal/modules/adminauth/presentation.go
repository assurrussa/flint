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
	Locales               locale.Options
}

func resolvedGuestLocales(opts locale.Options) []locale.Spec {
	if len(opts.Supported) > 0 {
		return opts.Supported
	}
	return locale.DefaultSupported()
}

func defaultGuestLocale(opts locale.Options) string {
	if opts.Default != "" {
		return opts.Default
	}
	supported := resolvedGuestLocales(opts)
	for _, spec := range supported {
		if strings.EqualFold(spec.Code, "en") {
			return spec.Code
		}
	}
	return supported[0].Code
}

func matchGuestLocale(raw string, opts locale.Options) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}
	supported := resolvedGuestLocales(opts)
	for _, spec := range supported {
		if strings.EqualFold(spec.Code, trimmed) {
			return spec.Code, true
		}
	}
	base := locale.Base(trimmed)
	for _, spec := range supported {
		if strings.EqualFold(spec.Code, base) {
			return spec.Code, true
		}
	}
	return "", false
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
	appearance, _ := r.Context().Value(authAppearanceKey{}).(authAppearance)
	return guestLanguageFor(r, appearance.Locales)
}

func guestLanguageFor(r *web.Request, opts locale.Options) string {
	if language, ok := matchGuestLocale(r.URL.Query().Get("lang"), opts); ok {
		return language
	}
	if language, ok := matchGuestLocale(guestPreference(r, authLanguageCookie), opts); ok {
		return language
	}
	first, _, _ := strings.Cut(r.Header.Get("Accept-Language"), ",")
	tag, _, _ := strings.Cut(first, ";")
	if language, ok := matchGuestLocale(tag, opts); ok {
		return language
	}
	return defaultGuestLocale(opts)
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

func guestPresentation(r *web.Request, projectAppearance bool, locales locale.Options) *web.Request {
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
	language, mode := guestLanguageFor(r, locales), guestMode(r)
	value := authAppearance{
		PublicBrand: brand, FaviconURL: "/favicon.ico", Locale: language, Mode: mode,
		Palette: theme.Palette, Style: appearance.AuthStyle(theme), Locales: locales,
	}
	ctx := adminauth.WithMailPresentation(r.Context(), language, brand.Name)
	r = r.WithContext(context.WithValue(ctx, authAppearanceKey{}, value))
	r = view.Share(r, "flintAppearance", value)
	return view.Share(r, "flintTranslate", func(text string) string { return Text(language, text) })
}

func rememberGuestPreferences(r *web.Request, response *web.Response, locales locale.Options) *web.Response {
	query := r.URL.Query()
	for _, preference := range []struct{ cookie, value string }{
		{authLanguageCookie, query.Get("lang")}, {authThemeCookie, query.Get("theme")},
	} {
		value := preference.value
		valid := validGuestMode(value)
		if preference.cookie == authLanguageCookie {
			value, valid = matchGuestLocale(value, locales)
		}
		if valid {
			cookie := (&http.Cookie{ //nolint:gosec // HTTPS uses Secure; local HTTP development uses the same guest preferences.
				Name: preference.cookie, Value: value, Path: "/", MaxAge: 365 * 24 * 60 * 60,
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
	return rememberGuestPreferences(r, next(guestPresentation(r, h.hasAppearance, h.config.Locales)), h.config.Locales)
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
	presented := guestPresentation(r, true, locale.Options{})
	return rememberGuestPreferences(r, web.Handler(func(*web.Request) *web.Response {
		return web.View(name, data).WithHeader("Cache-Control", "private, no-store")
	}).Respond(presented), locale.Options{})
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

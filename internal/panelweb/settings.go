package panelweb

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

func HasSettingGroup(items []SettingItem, group SettingGroup) bool {
	return slices.ContainsFunc(items, func(item SettingItem) bool { return item.Group == group })
}

type settingsContextKey struct{}

func WithSettings(r *web.Request, items []SettingItem) *web.Request {
	return r.WithContext(context.WithValue(r.Context(), settingsContextKey{}, items))
}

func RequestSettings(r *web.Request) ([]SettingItem, bool) {
	items, enabled := r.Context().Value(settingsContextKey{}).([]SettingItem)

	return items, enabled
}

func ProjectSettings(r *web.Request) *web.Response {
	items, enabled := RequestSettings(r)
	if !enabled {
		return inertia.Render(AppearancePage)
	}
	if !HasSettingGroup(items, SettingAppearance) {
		return web.Abort(http.StatusNotFound)
	}

	return RenderSettings(items, SettingAppearance)
}

func RenderSettings(items []SettingItem, section SettingGroup) *web.Response {
	return inertia.Render(SettingsPage, inertia.Props{"settingsItems": items, "settingsSection": section})
}

func ProfileSettingsURL(r *web.Request, state *PanelState) string {
	if state.HasModule(SettingsID) {
		if len(StateData(state).Settings) != 0 {
			return URL(BasePath(r.Context()), SettingsPath)
		}

		return ""
	}
	for _, item := range state.Navigation {
		if item.URL == URL(BasePath(r.Context()), AppearancePath) {
			return item.URL
		}
	}

	return ""
}

// SettingsLandingURL is shared by the hub and navigation's self-link check.
func SettingsLandingURL(base string, items []SettingItem) string {
	switch {
	case HasSettingGroup(items, SettingInterface):
		return URL(base, InterfacePath)
	case HasSettingGroup(items, SettingAppearance):
		return URL(base, AppearancePath)
	case len(items) != 0:
		return items[0].URL
	default:
		return ""
	}
}

// SettingsItemsProp names the Inertia prop that carries the settings navigation.
const SettingsItemsProp = "settingsItems"

const InvitationSettings = "/settings/admin-invitations"

// AdministratorsID names the administrator directory destination.
const AdministratorsID = "flint.access.administrators"

// SettingsReturn preserves the translated button labels on built-in settings pages.
func SettingsReturn(r *web.Request) (href, label string) {
	back := NavigationBack(r)
	switch back.ID {
	case AdministratorsID:
		return back.URL, "Back to administrators"
	case SettingsID:
		return back.URL, "Back to settings"
	default:
		return URL(BasePath(r.Context()), "/"), "Back to dashboard"
	}
}

// UnavailableOwner reports whether err means the caller cannot own an operation.
func UnavailableOwner(err error) bool {
	return errors.Is(err, resource.ErrForbidden) || errors.Is(err, auth.ErrUnauthenticated) || errors.Is(err, rbac.ErrDenied)
}

// IsLoopbackAppURL reports whether origin is a plain-HTTP loopback application URL.
func IsLoopbackAppURL(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "http" || u.User != nil || (u.Path != "" && u.Path != "/") ||
		u.ForceQuery || u.RawQuery != "" || strings.Contains(origin, "#") {
		return false
	}
	addr, err := netip.ParseAddr(u.Hostname())

	return err == nil && addr.Zone() == "" && addr.IsLoopback() || strings.EqualFold(u.Hostname(), "localhost")
}

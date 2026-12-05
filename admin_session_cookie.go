package flint

import (
	"errors"
	"net/netip"
	"net/url"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelstore"
)

const localAdminSessionSuffix = "FLINT_LOCAL_ADMIN_SESSION_SUFFIX"

func (h *panelHandler) configureIndependentSession(registrar *laravel.Registrar, prefix string) error {
	cfg := registrar.Config()
	cookieName, err := independentCookieName(cfg.App, registrar.Env().String(localAdminSessionSuffix, ""))
	if err != nil {
		return err
	}
	if cfg.Session.Cookie == cookieName || cfg.Session.Cookie == adminauth.SessionCookie {
		return errors.New("flint: the Laravel session cookie conflicts with the independent Flint cookie")
	}
	if cfg.Session.Driver == "database" &&
		(strings.EqualFold(cfg.Session.Table, prefix+panelstore.AdminSessions) ||
			strings.EqualFold(cfg.Session.Table, prefix+panelstore.AdminAccounts)) {
		return errors.New("flint: the Laravel session table conflicts with the independent Flint session table")
	}
	h.operations.adminSessionCookie = cookieName
	return nil
}

func independentCookieName(app config.App, suffix string) (string, error) {
	if suffix == "" {
		return adminauth.SessionCookie, nil
	}
	if app.Env != config.Local || !isLoopbackAppURL(app.URL) {
		return "", errors.New("flint: " + localAdminSessionSuffix + " requires APP_ENV=local and a loopback HTTP APP_URL")
	}
	if len(suffix) > 24 || strings.ContainsFunc(suffix, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-'
	}) {
		return "", errors.New("flint: " + localAdminSessionSuffix + " must contain up to 24 lowercase letters, digits, or hyphens")
	}
	return adminauth.SessionCookie + "_" + suffix, nil
}

func isLoopbackAppURL(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "http" || u.User != nil || (u.Path != "" && u.Path != "/") ||
		u.ForceQuery || u.RawQuery != "" || strings.Contains(origin, "#") {
		return false
	}
	addr, err := netip.ParseAddr(u.Hostname())
	return err == nil && addr.Zone() == "" && addr.IsLoopback() || strings.EqualFold(u.Hostname(), "localhost")
}

package adminauth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/auth/social"
	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/sociallogin"
)

// Provider registers one independent sign-in method. Key is a stable identifier,
// not a translated name. The key "default" retains the original callback and links.
type Provider struct {
	Key     string
	Label   string
	Adapter SSOProvider
}

// ProviderList is an ordered list of configured sign-in methods.
type ProviderList []Provider

// SocialProviderList lists the Laravel Social drivers enabled for the panel.
type SocialProviderList []sociallogin.Provider

// Providers is in display order. Lookup always uses an exact key.
type Providers []method

type method struct {
	Provider
	social *sociallogin.Provider
}

func (p method) Ready(ctx context.Context) error {
	if p.social != nil {
		return p.social.Validate()
	}
	return p.Adapter.Ready(ctx)
}

var providerKey = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,47}$`)

func NormalizeProviders(o Options) (Providers, error) {
	var result Providers
	if o.SSO != nil {
		if o.Providers != nil {
			return nil, errors.New("flint: use either SSO or Providers, register the original provider as default")
		}
		result = append(result, method{Provider: Provider{Key: adminauth.DefaultSSOProvider, Label: "SSO", Adapter: o.SSO}})
	}
	if o.Providers != nil {
		for _, p := range *o.Providers {
			result = append(result, method{Provider: p})
		}
	}
	if o.SocialProviders != nil {
		for _, p := range *o.SocialProviders {
			result = append(result, method{Provider: Provider{Key: string(p.Driver), Label: p.Label}, social: &p})
		}
	}
	return result, nil
}

// ValidateSocialDrivers rejects application overrides that would silently
// reuse a built-in provider's existing subject namespace.
func (providers Providers) ValidateSocialDrivers(registered map[social.Provider]social.OAuth2) error {
	for _, provider := range providers {
		if provider.social == nil {
			continue
		}
		switch driver := provider.social.Driver; driver {
		case social.Google, social.GitHub, social.Microsoft:
			if _, replaced := registered[driver]; replaced {
				return fmt.Errorf("flint: use a distinct driver name instead of overriding %q for social login", driver)
			}
		}
	}
	return nil
}

func (providers Providers) lookup(key string) (method, bool) {
	for _, p := range providers {
		if p.Key == key {
			return p, true
		}
	}
	return method{}, false
}

func (p Provider) callback() string {
	if p.Key == adminauth.DefaultSSOProvider {
		return ssoCallbackRoute
	}
	return "/auth/sso/" + p.Key + "/callback"
}

func (providers Providers) Validate(origin, base string, requireMFA bool) error {
	keys, labels := make(map[string]bool), make(map[string]bool)
	instances := make(map[SSOProvider]string)

	for _, p := range providers {
		if !providerKey.MatchString(p.Key) || keys[p.Key] {
			return fmt.Errorf("flint: invalid or duplicate SSO provider key %q", p.Key)
		}
		keys[p.Key] = true
		label := strings.ToLower(p.Label)
		if label == "" || !utf8.ValidString(label) || len(label) > 128 ||
			strings.TrimSpace(label) != label || strings.IndexFunc(label, unicode.IsControl) >= 0 || labels[label] {
			return fmt.Errorf("flint: invalid or duplicate SSO label for %s", p.Key)
		}
		labels[label] = true
		if p.social != nil {
			continue
		}
		v := reflect.ValueOf(p.Adapter)
		if !v.IsValid() || v.Kind() == reflect.Pointer && v.IsNil() {
			return fmt.Errorf("flint: SSO provider %s requires an adapter", p.Key)
		}
		// A callback-aware adapter may bind itself during validation. Catch
		// accidental reuse before either registration changes its state.
		if v.Kind() == reflect.Pointer && v.Elem().Type().Size() != 0 {
			if first := instances[p.Adapter]; first != "" {
				return fmt.Errorf("flint: SSO providers %s and %s require separate adapter instances", first, p.Key)
			}
			instances[p.Adapter] = p.Key
		}
	}
	return providers.validateDrivers(origin, base, requireMFA)
}

func (providers Providers) validateDrivers(origin, base string, requireMFA bool) error {
	migrations := map[string]bool{}
	for _, p := range providers {
		if p.social != nil {
			if err := p.social.Validate(); err != nil {
				return err
			}
			continue
		}
		if err := p.validate(origin, base, requireMFA); err != nil {
			return fmt.Errorf("flint: SSO provider %s: %w", p.Key, err)
		}
		for _, m := range p.Adapter.Migrations() {
			if migrations[m.Name] {
				return fmt.Errorf("flint: duplicate SSO migration %q, use independent provider stores", m.Name)
			}
			migrations[m.Name] = true
		}
	}
	return nil
}

func (p Provider) validate(origin, base string, requireMFA bool) error {
	if raw := p.Adapter.FactorSettingsURL(); raw != "" {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			return errors.New("invalid factor settings URL")
		}
	}
	if adapter, ok := p.Adapter.(SSOWithCallback); ok {
		return adapter.ValidateCallback(origin, panelweb.URL(base, p.callback()), requireMFA)
	}
	if p.Key != adminauth.DefaultSSOProvider {
		return errors.New("named providers require flint.AdminSSOWithCallback")
	}
	if base != panelweb.PanelPath {
		return errors.New("a custom panel base path requires an SSO provider that accepts the callback path")
	}
	return p.Adapter.Validate(origin, requireMFA)
}

func (providers Providers) LinkMigrations() []db.Migration {
	if len(providers) == 0 {
		return nil
	}
	_, legacy := providers.lookup(adminauth.DefaultSSOProvider)
	return adminauth.SSOMigrations(legacy)
}

func (providers Providers) Migrations() []db.Migration {
	var result []db.Migration
	for _, provider := range providers {
		if provider.social == nil {
			result = append(result, provider.Adapter.Migrations()...)
		}
	}
	return result
}

func (p *Service) ReadyAdminSSO(ctx context.Context) error {
	if !p.config.Enabled {
		return nil
	}
	providers := p.config.Providers
	keys := make([]string, 0, len(providers))
	for _, provider := range providers {
		keys = append(keys, provider.Key)
	}
	if prefix, registered := p.host.Registration(); registered {
		if err := adminauth.RetireSSOProviders(panelstore.WithPrefix(ctx, prefix), keys); err != nil {
			return err
		}
	}
	for _, provider := range providers {
		if err := provider.Ready(ctx); err != nil {
			if !errors.Is(err, ErrSSOUnavailable) {
				return fmt.Errorf("flint: SSO provider %s: %w", provider.Key, err)
			}
			slog.WarnContext(ctx, "Flint SSO provider unavailable", "provider", provider.Key)
		}
	}
	return nil
}

type ssoHandler struct {
	*Handler
	provider method
}

const (
	providerQuery    = "provider"
	ssoProviderField = "SSOProvider"
	ssoAttemptField  = "SSOAttempt"
	linkSSOAction    = "link_sso"
	unlinkSSOAction  = "unlink_sso"
)

func (h *Handler) selectedSSO(r *web.Request) (ssoHandler, bool) {
	key := adminauth.DefaultSSOProvider
	if requested, present := r.URL.Query()[providerQuery]; present {
		if len(requested) != 1 || requested[0] == "" {
			return ssoHandler{}, false
		}
		key = requested[0]
	}
	p, ok := h.config.Providers.lookup(key)
	return ssoHandler{Handler: h, provider: p}, ok
}

func (h *Handler) registerAdminSSO(group *routing.Router) {
	if len(h.config.Providers) == 0 {
		return
	}
	legacy := false
	for _, provider := range h.config.Providers {
		s := ssoHandler{Handler: h, provider: provider}
		if provider.social != nil {
			path := "/auth/social/" + provider.Key
			group.Get(path, s.socialBegin).Name("flint.admin.social." + provider.Key)
			group.Get(path+"/callback", s.socialCallback).Name("flint.admin.social." + provider.Key + ".callback")
			continue
		}
		legacy = true
		name := "flint.admin.sso.callback"
		if provider.Key != adminauth.DefaultSSOProvider {
			name += "." + provider.Key
		}
		group.Get(provider.callback(), s.ssoCallback).Name(name)
	}
	if legacy {
		h.securityRoute(group, "sso", h.ssoDispatch, h.ssoDispatch)
	}
}

func (h *Handler) ssoDispatch(r *web.Request) *web.Response {
	selected, ok := h.selectedSSO(r)
	if !ok || selected.provider.social != nil {
		return web.Abort(http.StatusNotFound)
	}
	if r.Method == http.MethodPost {
		return selected.ssoBegin(r)
	}
	return selected.ssoPage(r)
}

func (h ssoHandler) intentKey() string { return ssoIntentKey + "." + h.provider.Key }
func (h ssoHandler) noticeKey() string { return ssoGuestNoticeKey + "." + h.provider.Key }

func (h ssoHandler) ssoFormURL(attempt, linkIntent string, fresh bool) string {
	q := url.Values{}
	if h.provider.Key != adminauth.DefaultSSOProvider {
		q.Set(providerQuery, h.provider.Key)
	}
	if attempt != "" {
		q.Set(attemptQuery, attempt)
	}
	if linkIntent != "" {
		q.Set("linkIntent", linkIntent)
	}
	if fresh {
		q.Set("fresh", "1")
	}
	route := h.authPath("sso")
	if h.provider.social != nil {
		route = h.authPath("social/" + h.provider.Key)
		q.Del(providerQuery)
	}
	if len(q) > 0 {
		return route + "?" + q.Encode()
	}
	return route
}

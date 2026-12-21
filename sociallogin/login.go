// Package sociallogin binds Laravel Social profiles to an explicit account
// source. The site and panel choose their own providers, callbacks and policy.
package sociallogin

import (
	"context"
	"crypto/rand"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/auth/social"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/web"
)

// Provider selects one registered Laravel driver. For a custom driver,
// Source identifies the trusted authority and tenant. Change it when either
// changes. The optional verifier must validate the provider's evidence for
// this exchange, including subject, audience and freshness. Return false,
// nil for absent evidence and an error for an invalid assertion.
type Provider struct {
	Driver    social.Provider
	Label     string
	Source    string
	Client    config.OAuthClient
	VerifyMFA func(context.Context, string, social.Token) (bool, error)
}

var (
	ErrDenied  = errors.New("social login denied")
	driverName = regexp.MustCompile("^[a-z][a-z0-9_-]{0,47}$")
)

type Identity struct {
	Source, Subject string
	MFA             bool
}

func (p Provider) Validate() error {
	if !driverName.MatchString(string(p.Driver)) || p.Driver == "default" || strings.TrimSpace(p.Label) == "" {
		return errors.New("social login requires a named driver and label")
	}
	switch p.Driver {
	case social.Google, social.GitHub, social.Microsoft:
	default:
		if strings.TrimSpace(p.Source) == "" || p.Client.ClientID == "" {
			return errors.New("custom social login requires a stable source and client ID")
		}
	}
	return nil
}

// Settings pins the client and principal namespace for both halves of a flow.
// The framework owns provider endpoints, tenant selection and token exchange.
func (p Provider) Settings(ctx context.Context, callback string) (social.Options, string) {
	app := config.From(ctx)
	cfg := app.Social
	client := p.Client
	var builtin *config.OAuthClient
	var realm string
	switch p.Driver {
	case social.Google:
		builtin = cfg.Google
	case social.GitHub:
		builtin, realm = cfg.GitHub, cfg.GitHubURL
	case social.Microsoft:
		builtin, realm = cfg.Microsoft, cfg.MicrosoftTenant
	}
	if client.ClientID == "" && builtin != nil {
		client = *builtin
	}
	client.RedirectURI = ""
	if callback != "" {
		client.RedirectURI = strings.TrimRight(app.App.URL, "/") + callback
	}
	source := "laravel-social:" + string(p.Driver) + "?" + url.Values{
		"source": {p.Source}, "realm": {realm}, "client": {client.ClientID},
	}.Encode()
	// Leave the override unset for a missing built-in client. Laravel then
	// reports ErrNotConfigured instead of redirecting with an empty ID.
	if client.ClientID == "" {
		return social.Options{}, source
	}
	return social.Options{Client: &client}, source
}

type attempt struct {
	Source, Callback, ID string
	Expires              int64
}

func (p Provider) key() string { return "flint.social." + string(p.Driver) }

func (p Provider) Begin(r *web.Request, callback string) *web.Response {
	if p.Validate() != nil {
		return web.Abort(403)
	}
	options, source := p.Settings(r.Context(), callback)
	r.Session().Put(p.key(), attempt{
		Source: source, Callback: callback, ID: rand.Text(), Expires: date.Now(r).Add(5 * time.Minute).Unix(),
	})
	return social.RedirectWith(r, p.Driver, options)
}

func (p Provider) Finish(r *web.Request, callback string) (Identity, error) {
	options, source := p.Settings(r.Context(), callback)
	saved, ok := r.Session().Value[attempt](p.key())
	if !ok || saved.Source != source || saved.Callback != callback || saved.Expires <= date.Now(r).Unix() {
		return Identity{}, ErrDenied
	}
	for _, key := range []string{"state", "code", "error"} {
		if len(r.URL.Query()[key]) > 1 {
			return Identity{}, ErrDenied
		}
	}
	profile, err := social.UserWith(r, p.Driver, options)
	if !errors.Is(err, social.ErrInvalidState) {
		r.Session().Forget(p.key())
	}
	if err != nil || profile == nil || profile.Provider != p.Driver || !validSubject(profile.ID) {
		return Identity{}, ErrDenied
	}
	identity := Identity{Source: source, Subject: profile.ID}
	if p.VerifyMFA != nil {
		identity.MFA, err = p.VerifyMFA(r.Context(), identity.Subject, profile.Token)
		if err != nil {
			return Identity{}, ErrDenied
		}
	}
	if saved.Expires <= date.Now(r).Unix() {
		return Identity{}, ErrDenied
	}
	return identity, nil
}

func validSubject(id string) bool {
	return len(id) > 0 && len(id) <= 4096 && utf8.ValidString(id) &&
		strings.TrimSpace(id) == id && strings.IndexFunc(id, unicode.IsControl) < 0
}

// Builtins parses the site's or panel's separate opt-in list. Configuring
// OAuth credentials elsewhere never enables a login method.
func Builtins(names string) ([]Provider, error) {
	if strings.TrimSpace(names) == "" {
		return nil, nil
	}
	labels := map[social.Provider]string{social.Google: "Google", social.GitHub: "GitHub", social.Microsoft: "Microsoft"}
	var result []Provider
	for name := range strings.SplitSeq(names, ",") {
		key := social.Provider(strings.TrimSpace(name))
		if labels[key] == "" {
			return nil, errors.New("invalid or repeated social login provider")
		}
		result = append(result, Provider{Driver: key, Label: labels[key]})
		delete(labels, key)
	}
	return result, nil
}

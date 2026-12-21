package sociallogin_test

import (
	"net/url"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth/social"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/sociallogin"
)

func TestLoginSources(t *testing.T) {
	app := laraveltest.New(t, laravel.Options{}, laraveltest.Env(map[string]string{
		"APP_URL": "https://panel.example", "MICROSOFT_TENANT": "organizations",
		"GOOGLE_CLIENT_ID": "analytics-only", "GOOGLE_CLIENT_SECRET": "test",
	}))
	if providers, err := sociallogin.Builtins(""); err != nil || len(providers) != 0 {
		t.Fatal("implicit login")
	}
	if _, err := sociallogin.Builtins("github,github"); err == nil {
		t.Fatal("duplicate driver")
	}
	builtins, err := sociallogin.Builtins("google,github,microsoft")
	if err != nil || len(builtins) != 3 {
		t.Fatal("missing drivers", err)
	}
	ctx := app.Context()
	for _, p := range builtins {
		if err := p.Validate(); err != nil {
			t.Fatal(err)
		}
		opts, source := p.Settings(ctx, "/office/auth/social/"+string(p.Driver)+"/callback")
		if p.Driver == social.Microsoft && source != "laravel-social:microsoft?client=&realm=organizations&source=" {
			t.Fatal("tenant missing")
		}
		if p.Driver == social.Google {
			if opts.Client == nil || opts.Client.RedirectURI != "https://panel.example/office/auth/social/google/callback" {
				t.Fatal("configured Google client lost its callback")
			}
		} else if opts.Client != nil {
			t.Fatal("unconfigured driver received a client override")
		}
	}
	p := sociallogin.Provider{
		Driver: "company", Label: "Company", Source: "https://old.example",
		Client: config.OAuthClient{ClientID: "app"},
	}
	_, old := p.Settings(ctx, "")
	p.Source = "https://new.example"
	if _, current := p.Settings(ctx, ""); old == current {
		t.Fatal("source change retained identity")
	}
}

func TestBuiltinRedirects(t *testing.T) {
	drivers, err := sociallogin.Builtins("google,github,microsoft")
	if err != nil {
		t.Fatal(err)
	}
	const prefix = "/office/auth/social/"
	options := laravel.Options{Routes: laravel.Routes{Web: func(r *routing.Router, _ *config.Config) {
		for _, provider := range drivers {
			start := prefix + string(provider.Driver)
			r.Get(start, func(req *web.Request) *web.Response { return provider.Begin(req, start+"/callback") })
		}
	}}}
	env := map[string]string{
		"APP_URL": "https://login.example.test", "SESSION_DRIVER": "memory", "MICROSOFT_TENANT": "organizations",
	}
	for _, p := range drivers {
		key := strings.ToUpper(string(p.Driver))
		env[key+"_CLIENT_ID"], env[key+"_CLIENT_SECRET"] = "id-"+string(p.Driver), "private-credential"
	}
	app := laraveltest.New(t, options, laraveltest.Env(env)).Client.WithoutRedirects()
	for driver, endpoint := range map[string]string{
		"google":    "https://accounts.google.com/o/oauth2/v2/auth",
		"github":    "https://github.com/login/oauth/authorize",
		"microsoft": "https://login.microsoftonline.com/organizations/oauth2/v2.0/authorize",
	} {
		location := app.Get(prefix + driver).Header.Get("Location")
		u, err := url.Parse(location)
		if err != nil || u.Scheme+"://"+u.Host+u.Path != endpoint || strings.Contains(location, "private-credential") {
			t.Fatalf("incorrect authorization endpoint for %s", driver)
		}
		q := u.Query()
		if q.Get("client_id") != "id-"+driver || q.Get("redirect_uri") != env["APP_URL"]+prefix+driver+"/callback" ||
			q.Get("state") == "" || q.Get("code_challenge_method") != "S256" {
			t.Fatalf("incorrect parameters for %s, client %q, callback %q, PKCE %q",
				driver, q.Get("client_id"), q.Get("redirect_uri"), q.Get("code_challenge_method"))
		}
	}
}

package sociallogin_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth/social"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/sociallogin"
)

func TestLoginSources(t *testing.T) {
	app := laraveltest.New(t, laravel.Options{}, laraveltest.Env(map[string]string{
		"MICROSOFT_TENANT": "organizations", "GOOGLE_CLIENT_ID": "analytics-only", "GOOGLE_CLIENT_SECRET": "test",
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
		if opts.Client.RedirectURI == "" {
			t.Fatal("no callback")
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

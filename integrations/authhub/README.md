# Flint AuthHub SSO Adapter

`github.com/assurrussa/flint/integrations/authhub` connects an independent Flint
panel (`flint.IndependentAuth()`) to an AuthHub OpenID Connect issuer.

## Installation

```sh
go get github.com/assurrussa/flint/integrations/authhub@v0.1.0
```

## Configuration

Create a provider with `authhub.New(authhub.Config{...})` and attach it to
`flint.IndependentAuth()` via `flint.AdminAuthConfig{SSO: ...}` or
`flint.AdminAuthConfig{SSOProviders: ...}`.

```go
package bootstrap

import (
	"os"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/integrations/authhub"
)

func authHubProvider() *authhub.Provider {
	return authhub.New(authhub.Config{
		Issuer:       os.Getenv("AUTHHUB_ISSUER"),       // Exact HTTPS origin, distinct from APP_URL
		ClientID:     os.Getenv("AUTHHUB_CLIENT_ID"),
		ClientSecret: os.Getenv("AUTHHUB_CLIENT_SECRET"),
		ProjectID:    os.Getenv("AUTHHUB_PROJECT_ID"),
		StorageKey:   os.Getenv("AUTHHUB_STORAGE_KEY"),  // Standard base64-encoded 32-byte key
		ReverseProxy: false,
	})
}
```

## Requirements & Behavior

- **Distinct HTTPS origins:** `APP_URL` and `Config.Issuer` must both be `https://`
  origins with distinct hostnames.
- **Encrypted OIDC token storage:** `Config.StorageKey` must decode to exactly
  32 bytes (AES-256). The adapter provides `Migrations()` to create the OIDC
  store schema automatically on PostgreSQL, SQLite, and MySQL.
- **Single-panel binding:** One `*authhub.Provider` instance is bound to a single
  panel origin and callback path (`flint.AdminSSOWithCallback`). Construct
  separate instances when registering multiple panels.
- **MFA & session checks:** Exposes `FactorSettingsURL()` pointing to
  `<Issuer>/sso/mfa` and validates active AuthHub sessions on HTTP and realtime
  requests.

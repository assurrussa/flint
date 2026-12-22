package flintmcp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/internal/mcpwire"
)

// Identity contains the verified attributes of a user access token.
type Identity = flint.MCPIdentity

// ErrInvalidToken signals rejected credentials. Other verifier errors are
// reported as service outages. Neither error's text crosses the HTTP boundary.
var ErrInvalidToken = errors.New("flint: invalid MCP access token")

// VerifyAccessToken verifies a user access token for the configured issuer.
// The verifier must reject ID, refresh and service tokens, and enforce nbf.
type VerifyAccessToken = func(context.Context, string) (Identity, error)

// ResolveAccount returns the unique subject of the linked account at the
// configured issuer. Return an error when the link cannot be verified.
type ResolveAccount = func(context.Context, flint.Principal) (string, error)

// ClientSpec limits one registered OAuth client to selected resources.
type ClientSpec struct {
	client  flint.MCPRemoteClient
	invalid bool
}

// Client declares a trusted OAuth client ID and a name for the panel.
func Client(id, name string) ClientSpec {
	return ClientSpec{client: flint.MCPRemoteClient{ID: id, Name: name}}
}

// Read allows the client to request read access to these resource keys.
func (c ClientSpec) Read(keys ...string) ClientSpec {
	c.invalid = c.invalid || c.client.Read != nil || len(keys) == 0
	c.client.Read = slices.Clone(keys)
	return c
}

// DirectCreate explicitly permits requesting this operation on the selected resources.
func (c ClientSpec) DirectCreate(keys ...string) ClientSpec {
	c.invalid = c.invalid || c.client.DirectCreate != nil || len(keys) == 0
	c.client.DirectCreate = append([]string{}, keys...)
	return c
}

// DirectUpdate explicitly permits requesting this operation on the selected resources.
func (c ClientSpec) DirectUpdate(keys ...string) ClientSpec {
	c.invalid = c.invalid || c.client.DirectUpdate != nil || len(keys) == 0
	c.client.DirectUpdate = append([]string{}, keys...)
	return c
}

// BulkUpdate explicitly permits requesting this operation on the selected resources.
func (c ClientSpec) BulkUpdate(keys ...string) ClientSpec {
	c.invalid = c.invalid || c.client.BulkUpdate != nil || len(keys) == 0
	c.client.BulkUpdate = append([]string{}, keys...)
	return c
}

// QueueUpdate explicitly permits requesting this operation on the selected resources.
func (c ClientSpec) QueueUpdate(keys ...string) ClientSpec {
	c.invalid = c.invalid || c.client.QueueUpdate != nil || len(keys) == 0
	c.client.QueueUpdate = append([]string{}, keys...)
	return c
}

// Summary limits summaries to the listed resources already enabled for reads.
func (c ClientSpec) Summary(keys ...string) ClientSpec {
	c.invalid = c.invalid || c.client.Summary != nil || len(keys) == 0
	c.client.Summary = slices.Clone(keys)
	return c
}

// ProposeCreate allows this client to request creation proposals for these resources.
func (c ClientSpec) ProposeCreate(keys ...string) ClientSpec {
	c.invalid = c.invalid || c.client.ProposeCreate != nil || len(keys) == 0
	c.client.ProposeCreate = slices.Clone(keys)
	return c
}

// ProposeUpdate allows this client to request update proposals for these resources.
func (c ClientSpec) ProposeUpdate(keys ...string) ClientSpec {
	c.invalid = c.invalid || c.client.ProposeUpdate != nil || len(keys) == 0
	c.client.ProposeUpdate = slices.Clone(keys)
	return c
}

// RemoteSpec configures an HTTP endpoint. Methods return independent copies.
type RemoteSpec struct {
	config  flint.MCPRemoteConfig
	verify  VerifyAccessToken
	invalid bool
}

// Remote declares the canonical HTTPS resource URL including the route path.
func Remote(resourceURL string) RemoteSpec {
	return RemoteSpec{config: flint.MCPRemoteConfig{URL: resourceURL}}
}

// OAuth pins the issuer and the host's access token verifier.
func (r RemoteSpec) OAuth(issuer string, verify VerifyAccessToken) RemoteSpec {
	r.invalid = r.invalid || r.verify != nil || verify == nil
	r.config.Issuer, r.verify = issuer, verify
	return r
}

// Accounts provides the trusted subject binding for this issuer.
func (r RemoteSpec) Accounts(resolve ResolveAccount) RemoteSpec {
	r.invalid = r.invalid || r.config.ResolveAccount != nil || resolve == nil
	r.config.ResolveAccount = resolve
	return r
}

// Clients declares all accepted OAuth clients and their respective operation limits.
func (r RemoteSpec) Clients(clients ...ClientSpec) RemoteSpec {
	r.invalid = r.invalid || r.config.Clients != nil || len(clients) == 0
	r.config.Clients = make([]flint.MCPRemoteClient, len(clients))
	for i, c := range clients {
		r.invalid = r.invalid || c.invalid
		r.config.Clients[i] = c.client
	}
	return r
}

// WithStdio also enables personal keys and the local flint:mcp command.
func (r RemoteSpec) WithStdio() RemoteSpec {
	r.invalid = r.invalid || r.config.StdioReadOnly != nil
	r.config.Stdio = true
	return r
}

// WithStdioReadOnly enables personal keys for reads of just the selected
// resource keys. Use it instead of WithStdio to keep proposals HTTP-only.
func (r RemoteSpec) WithStdioReadOnly(keys ...string) RemoteSpec {
	r.invalid = r.invalid || r.config.Stdio || len(keys) == 0
	r.config.Stdio = true
	r.config.StdioReadOnly = slices.Clone(keys)
	return r
}

func (r RemoteSpec) scopes() []string {
	for _, c := range r.config.Clients {
		if len(c.DirectCreate)+len(c.DirectUpdate) > 0 {
			return []string{readScope, proposeScope, "flint.write"}
		}
	}
	for _, client := range r.config.Clients {
		if len(client.ProposeCreate)+len(client.ProposeUpdate) > 0 {
			return []string{readScope, proposeScope}
		}
	}
	return []string{readScope}
}

// New registers a single panel module for the selected transports.
func (r RemoteSpec) New(cfg Config, resources ...ResourceSpec) flint.Module {
	specs, err := declarations(resources)
	return flint.MCPRemoteModule(cfg, r.config, remotePackage{r, err}, specs...)
}

type remotePackage struct {
	spec RemoteSpec
	err  error
}

var endpointPath = regexp.MustCompile(`^(/[a-zA-Z0-9_.~-]+)+$`)

// Use static Laravel paths only. The advertised URLs must not depend on
// Host or forwarded headers, and must address exactly the registered route.
func httpsURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || !mcpwire.ValidAuthority(u) || raw != "https://"+u.Host+u.Path {
		return nil, errors.New("flint: invalid remote MCP HTTPS URL")
	}
	return u, nil
}

func (p remotePackage) Register(app *laravel.Registrar) error {
	if p.err != nil {
		return p.err
	}
	spec := p.spec
	cfg := spec.config
	if spec.invalid || spec.verify == nil || cfg.ResolveAccount == nil || len(cfg.Clients) == 0 {
		return errors.New("flint: remote MCP requires OAuth, Accounts and Clients specified once")
	}
	if _, err := httpsURL(cfg.Issuer); err != nil {
		return err
	}
	u, err := httpsURL(cfg.URL)
	if err != nil || !endpointPath.MatchString(u.Path) || path.Clean(u.Path) != u.Path {
		return errors.New("flint: remote MCP requires a canonical HTTPS URL with a static path")
	}
	if cfg.Stdio {
		if err := (command{}).Register(app); err != nil {
			return err
		}
	}
	app.Bare(func(router *routing.Router, _ *config.Config) {
		metadata := auth.ProtectedResourceMetadataHandler(&oauthex.ProtectedResourceMetadata{
			Resource: cfg.URL, AuthorizationServers: []string{cfg.Issuer}, ScopesSupported: spec.scopes(),
		})
		gate := web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
			if !r.IsSecure() || !strings.EqualFold(r.Host, u.Host) {
				return web.NoContent().WithStatus(http.StatusForbidden)
			}
			return next(r)
		})
		router.Handle(metadataPrefix+u.Path, metadata).Middleware(gate)
		// The SDK's MaxBytesReader needs one extra byte to distinguish a
		// full request from an oversized one. An earlier Laravel read error
		// would be reported as malformed JSON (400) instead of 413.
		router.Handle(u.Path, newEndpoint(spec, u)).Middleware(gate).Limits(web.Limits{Body: maxInput + 1})
	})
	return nil
}

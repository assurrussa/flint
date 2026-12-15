package flint

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/mcpwire"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

// DeveloperAccess is a host's current grant for an opaque developer identity.
// Empty selections never grant access. The host must verify token purpose and expiry.
type DeveloperAccess struct {
	Subject        string
	Resources      []string
	ClientContract bool
}

// MCPDeveloperConfig limits the metadata a local developer command can disclose.
type MCPDeveloperConfig struct {
	Authorize      func(context.Context, string) (DeveloperAccess, error)
	Resources      []string
	ClientContract bool
}

// DeveloperResource describes declarations, independent of any record or staff policy.
type DeveloperResource = laravelmodel.DeveloperResource

// DeveloperCatalogEntry summarizes an explicitly selected model registration.
type DeveloperCatalogEntry struct {
	Key        string `json:"key"`
	Title      string `json:"title"`
	Versioned  bool   `json:"versioned"`
	SoftDelete bool   `json:"softDelete"`
}

// DeveloperCapabilities controls tool discovery, never individual resource access.
type DeveloperCapabilities struct {
	Resources      bool `json:"resources"`
	ClientContract bool `json:"clientContract"`
}

type developerPackage struct {
	laravel.Package
	cfg MCPDeveloperConfig
}

func (pkg developerPackage) Register(app *laravel.Registrar) error {
	if app.Config().App.Env != config.Local {
		return errors.New("flint: developer MCP requires APP_ENV=local")
	}
	return pkg.Package.Register(app)
}

// MCPDeveloperModule connects a command to the local, metadata-only service.
// Applications normally use integrations/mcp.Developer.
func MCPDeveloperModule(cfg MCPDeveloperConfig, command laravel.Package) Module {
	cfg.Resources = slices.Clone(cfg.Resources)
	module := Module{ID: "flint.mcp-dev", Package: developerPackage{Package: command, cfg: cfg}}
	panelweb.SetCompileHooks(&module, nil, compileDeveloperAfter)
	return module
}

func compileDeveloperAfter(raw any) error {
	ctx, ok := raw.(*compileContext)
	if !ok {
		return errors.New("flint: invalid developer MCP compile context")
	}
	pkg, ok := ctx.module.Package.(developerPackage)
	if !ok {
		return nil
	}
	if ctx.operations.developer != nil || ctx.module.ID != "flint.mcp-dev" {
		return errors.New("flint: invalid or duplicate developer MCP module")
	}
	service, err := compileDeveloper(pkg, ctx.operations, ctx.panel.config.Client, ctx.bundle)
	if err != nil {
		return err
	}
	ctx.operations.developer = service
	return nil
}

type developerService struct {
	verify  func(context.Context, string) (DeveloperAccess, error)
	plans   map[string]laravelmodel.DeveloperPlan
	catalog []DeveloperCatalogEntry
	client  *developerBundle
}

func compileDeveloper(pkg developerPackage, ops *panelOperations, client Client, bundle clientBundle) (*developerService, error) {
	cfg := pkg.cfg
	command := reflect.ValueOf(pkg.Package)
	if !command.IsValid() || (command.Kind() == reflect.Pointer || command.Kind() == reflect.Func) && command.IsNil() ||
		cfg.Authorize == nil || len(cfg.Resources) == 0 && !cfg.ClientContract {
		return nil, errors.New("flint: developer MCP requires a command, an authorizer and at least one capability")
	}
	s := &developerService{verify: cfg.Authorize, plans: make(map[string]laravelmodel.DeveloperPlan)}
	for _, key := range cfg.Resources {
		model := ops.resources[key]
		if model == nil || s.plans[key] != nil {
			return nil, fmt.Errorf("flint: unknown or duplicate developer MCP resource %q", key)
		}
		plan := laravelmodel.CompileDeveloper(model, ops.resources)
		if plan == nil {
			return nil, fmt.Errorf("flint: unsupported developer MCP resource %q", key)
		}
		s.plans[key] = plan
	}
	for _, key := range slices.Sorted(maps.Keys(s.plans)) {
		d := ops.resources[key].Definition()
		s.catalog = append(s.catalog, DeveloperCatalogEntry{Key: key, Title: d.Title, Versioned: d.Versioned, SoftDelete: d.SoftDelete})
	}
	if cfg.ClientContract {
		c, err := compileDeveloperBundle(client, bundle)
		if err != nil {
			return nil, err
		}
		s.client = c
	}
	return s, nil
}

// DeveloperSession is bound to one installed panel and one developer.
// It retains a verifier for the supplied credential, never a cached grant.
type DeveloperSession struct {
	panel   *Panel
	ops     *panelOperations
	subject string
	verify  func(context.Context) (DeveloperAccess, error)
	done    chan struct{}
	stop    sync.Once
}

// Done closes when the host rejects the credential or changes its subject.
func (s *DeveloperSession) Done() <-chan struct{} { return s.done }

// OpenDeveloperMCP verifies a dedicated developer token before starting stdio.
func (p *Panel) OpenDeveloperMCP(ctx context.Context, token string) (*DeveloperSession, error) {
	ops := p.operations.Load()
	if ops == nil || ops.app != config.From(ctx) {
		return nil, ErrPanelNotRegistered
	}
	if ops.developer == nil || ops.app.App.Env != config.Local {
		return nil, ErrOperationUnavailable
	}
	if strings.TrimSpace(token) == "" || strings.HasPrefix(token, mcpPrefix) {
		return nil, ErrUnauthenticated
	}
	s := &DeveloperSession{
		panel: p, ops: ops, done: make(chan struct{}),
		verify: func(ctx context.Context) (DeveloperAccess, error) { return ops.developer.verify(ctx, token) },
	}
	grant, err := s.authorize(ctx)
	if err != nil {
		return nil, err
	}
	if len(grant.resources) == 0 && !grant.client {
		return nil, resource.ErrForbidden
	}
	s.subject = grant.subject
	return s, nil
}

type developerGrant struct {
	subject   string
	resources map[string]bool
	client    bool
}

func (s *DeveloperSession) current(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.panel.operations.Load() != s.ops || s.ops.app != config.From(ctx) || s.ops.app.App.Env != config.Local {
		return ErrPanelNotRegistered
	}
	select {
	case <-s.done:
		return ErrUnauthenticated
	default:
		return nil
	}
}

func (s *DeveloperSession) authorize(ctx context.Context) (developerGrant, error) {
	if err := s.current(ctx); err != nil {
		return developerGrant{}, err
	}
	access, err := s.verifyAccess(ctx)
	if errors.Is(err, ErrUnauthenticated) || err == nil && (strings.TrimSpace(access.Subject) == "" ||
		s.subject != "" && s.subject != access.Subject) {
		s.stop.Do(func() { close(s.done) })
		return developerGrant{}, ErrUnauthenticated
	}
	if check := s.current(ctx); check != nil {
		return developerGrant{}, check
	}
	if err != nil {
		return developerGrant{}, ErrAccessUnavailable
	}
	grant := developerGrant{
		subject: access.Subject, resources: make(map[string]bool),
		client: access.ClientContract && s.ops.developer.client != nil,
	}
	for _, key := range access.Resources {
		if s.ops.developer.plans[key] != nil {
			grant.resources[key] = true
		}
	}
	return grant, nil
}

// A host callback must never pass its diagnostics or panic payload to the transport.
func (s *DeveloperSession) verifyAccess(ctx context.Context) (access DeveloperAccess, err error) {
	defer func() {
		if recover() != nil {
			access, err = DeveloperAccess{}, ErrAccessUnavailable
		}
	}()
	return s.verify(ctx)
}

// Track resources used while projecting fields, including indirect targets.
// Recheck them after preparing the response, even if discovery already succeeded.
type developerView struct {
	developerGrant
	used map[string]bool
}

func (v *developerView) allows(key string) bool {
	if !v.resources[key] {
		return false
	}
	v.used[key] = true
	return true
}

func developerResult[T any](ctx context.Context, s *DeveloperSession, build func(*developerView) (T, error)) (T, error) {
	var zero T
	grant, err := s.authorize(ctx)
	if err != nil {
		return zero, err
	}
	view := &developerView{developerGrant: grant, used: make(map[string]bool)}
	value, err := build(view)
	if err != nil {
		return zero, err
	}
	sizeErr := mcpwire.CheckResult(value)
	current, err := s.authorize(ctx)
	if err != nil {
		return zero, err
	}
	if view.client && !current.client {
		return zero, resource.ErrNotFound
	}
	for key := range view.used {
		if !current.resources[key] {
			return zero, resource.ErrNotFound
		}
	}
	if sizeErr != nil {
		return zero, sizeErr
	}
	return value, nil
}

// Capabilities returns the current visibility of each group of developer tools.
func (s *DeveloperSession) Capabilities(ctx context.Context) (DeveloperCapabilities, error) {
	grant, err := s.authorize(ctx)
	if err != nil {
		return DeveloperCapabilities{}, err
	}
	return DeveloperCapabilities{Resources: len(grant.resources) != 0, ClientContract: grant.client}, nil
}

// Catalog lists the current developer's resources in key order.
func (s *DeveloperSession) Catalog(ctx context.Context) ([]DeveloperCatalogEntry, error) {
	return developerResult(ctx, s, func(v *developerView) ([]DeveloperCatalogEntry, error) {
		v.client = false
		entries := make([]DeveloperCatalogEntry, 0, len(v.resources))
		for _, entry := range s.ops.developer.catalog {
			if v.allows(entry.Key) {
				entries = append(entries, entry)
			}
		}
		if len(entries) == 0 {
			return nil, resource.ErrNotFound
		}
		return entries, nil
	})
}

// Describe projects a single declared resource, without loading forms or rows.
func (s *DeveloperSession) Describe(ctx context.Context, key string) (DeveloperResource, error) {
	return developerResult(ctx, s, func(v *developerView) (DeveloperResource, error) {
		if !v.allows(key) {
			return DeveloperResource{}, resource.ErrNotFound
		}
		return s.ops.developer.plans[key].Describe(v.allows, v.client), nil
	})
}

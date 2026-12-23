package mcp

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
	"go.laravel.com/auth"
	"go.laravel.com/config"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/mcpwire"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

// DeveloperAccess is a host's current grant for an opaque developer identity.
// Empty selections never grant access. The host must verify token purpose and expiry.
type DeveloperAccess struct {
	Subject        string
	Resources      []string
	ClientContract bool
}

// DeveloperConfig limits the metadata a local developer command can disclose.
type DeveloperConfig struct {
	Authorize      func(context.Context, string) (DeveloperAccess, error)
	Resources      []string
	ClientContract bool
}

// DeveloperResource describes declarations, independent of any record or staff policy.
type DeveloperResource = laravelmodel.DeveloperResource

// DeveloperField deliberately excludes column names, choices, initial values and condition operands.
type DeveloperField = laravelmodel.DeveloperField

// DeveloperRepeater contains the declared row structure without materializing a draft.
type DeveloperRepeater = laravelmodel.DeveloperRepeater

// DeveloperFilter describes a public filter without its accepted values or predicate.
type DeveloperFilter = laravelmodel.DeveloperFilter

// DeveloperRelation describes a registered collection tab.
type DeveloperRelation = laravelmodel.DeveloperRelation

// DeveloperPresentation describes the default surfaces and static order of controls.
type DeveloperPresentation = laravelmodel.DeveloperPresentation

// DeveloperLayout lists only controls available in one operation.
type DeveloperLayout = laravelmodel.DeveloperLayout

// DeveloperTab contains ungrouped fields followed by any populated sections.
type DeveloperTab = laravelmodel.DeveloperTab

// DeveloperSection describes the presentation of one field group.
type DeveloperSection = laravelmodel.DeveloperSection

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
	cfg DeveloperConfig
}

func (pkg developerPackage) Register(app *laravel.Registrar) error {
	if app.Config().App.Env != config.Local {
		return errors.New("flint: developer MCP requires APP_ENV=local")
	}
	return pkg.Package.Register(app)
}

// DeveloperModule connects a command to the local, metadata-only service.
// Applications normally use integrations/mcp.Developer.
func DeveloperModule(cfg DeveloperConfig, command laravel.Package) panelweb.Module {
	cfg.Resources = slices.Clone(cfg.Resources)
	module := panelweb.Module{ID: "flint.mcp-dev", Package: developerPackage{Package: command, cfg: cfg}}
	return module
}

type DeveloperHost interface {
	Active(ctx context.Context) (string, bool)
	BundleManifest() (BundleManifest, error)
}

type DeveloperService struct {
	host    DeveloperHost
	verify  func(context.Context, string) (DeveloperAccess, error)
	plans   map[string]laravelmodel.DeveloperPlan
	catalog []DeveloperCatalogEntry
	client  *developerBundle
}

func CompileDeveloper(
	mod panelweb.Module, host DeveloperHost, resources map[string]laravelmodel.Compiled, installed bool,
) (*DeveloperService, error) {
	pkg, ok := mod.Package.(developerPackage)
	if !ok {
		return nil, errors.New("flint: invalid developer MCP package")
	}
	if installed || mod.ID != "flint.mcp-dev" {
		return nil, errors.New("flint: invalid or duplicate developer MCP module")
	}
	cfg := pkg.cfg
	command := reflect.ValueOf(pkg.Package)
	if !command.IsValid() || (command.Kind() == reflect.Pointer || command.Kind() == reflect.Func) && command.IsNil() ||
		cfg.Authorize == nil || len(cfg.Resources) == 0 && !cfg.ClientContract {
		return nil, errors.New("flint: developer MCP requires a command, an authorizer and at least one capability")
	}
	s := &DeveloperService{host: host, verify: cfg.Authorize, plans: make(map[string]laravelmodel.DeveloperPlan)}
	for _, key := range cfg.Resources {
		model := resources[key]
		if model == nil || s.plans[key] != nil {
			return nil, fmt.Errorf("flint: unknown or duplicate developer MCP resource %q", key)
		}
		plan := laravelmodel.CompileDeveloper(model, resources)
		if plan == nil {
			return nil, fmt.Errorf("flint: unsupported developer MCP resource %q", key)
		}
		s.plans[key] = plan
	}
	for _, key := range slices.Sorted(maps.Keys(s.plans)) {
		d := resources[key].Definition()
		s.catalog = append(s.catalog, DeveloperCatalogEntry{Key: key, Title: d.Title, Versioned: d.Versioned, SoftDelete: d.SoftDelete})
	}
	if cfg.ClientContract {
		bundle, err := host.BundleManifest()
		if err != nil {
			return nil, err
		}
		s.client = compileDeveloperBundle(bundle)
	}
	return s, nil
}

// DeveloperSession is bound to one installed panel and one developer.
// It retains a verifier for the supplied credential, never a cached grant.
type DeveloperSession struct {
	service *DeveloperService
	subject string
	verify  func(context.Context) (DeveloperAccess, error)
	done    chan struct{}
	stop    sync.Once
}

// Done closes when the host rejects the credential or changes its subject.
func (s *DeveloperSession) Done() <-chan struct{} { return s.done }

// OpenDeveloperMCP verifies a dedicated developer token before starting stdio.
func (service *DeveloperService) OpenDeveloperMCP(ctx context.Context, token string) (*DeveloperSession, error) {
	if service == nil || config.From(ctx).App.Env != config.Local {
		return nil, panel.ErrOperationUnavailable
	}
	if strings.TrimSpace(token) == "" || strings.HasPrefix(token, mcpPrefix) {
		return nil, auth.ErrUnauthenticated
	}
	s := &DeveloperSession{
		service: service, done: make(chan struct{}),
		verify: func(ctx context.Context) (DeveloperAccess, error) { return service.verify(ctx, token) },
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
	if _, ok := s.service.host.Active(ctx); !ok || config.From(ctx).App.Env != config.Local {
		return panel.ErrPanelNotRegistered
	}
	select {
	case <-s.done:
		return auth.ErrUnauthenticated
	default:
		return nil
	}
}

func (s *DeveloperSession) authorize(ctx context.Context) (developerGrant, error) {
	if err := s.current(ctx); err != nil {
		return developerGrant{}, err
	}
	access, err := s.verifyAccess(ctx)
	if errors.Is(err, auth.ErrUnauthenticated) || err == nil && (strings.TrimSpace(access.Subject) == "" ||
		s.subject != "" && s.subject != access.Subject) {
		s.stop.Do(func() { close(s.done) })
		return developerGrant{}, auth.ErrUnauthenticated
	}
	if check := s.current(ctx); check != nil {
		return developerGrant{}, check
	}
	if err != nil {
		return developerGrant{}, rbac.ErrUnavailable
	}
	grant := developerGrant{
		subject: access.Subject, resources: make(map[string]bool),
		client: access.ClientContract && s.service.client != nil,
	}
	for _, key := range access.Resources {
		if s.service.plans[key] != nil {
			grant.resources[key] = true
		}
	}
	return grant, nil
}

// A host callback must never pass its diagnostics or panic payload to the transport.
func (s *DeveloperSession) verifyAccess(ctx context.Context) (access DeveloperAccess, err error) {
	defer func() {
		if recover() != nil {
			access, err = DeveloperAccess{}, rbac.ErrUnavailable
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
		for _, entry := range s.service.catalog {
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
		return s.service.plans[key].Describe(v.allows, v.client), nil
	})
}

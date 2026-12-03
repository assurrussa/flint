// Package flint registers an administrative panel in a Laravel Go application.
package flint

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	admincrud "github.com/assurrussa/flint/internal/modules/crud"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const panelPath = panelweb.PanelPath

// Resource describes a resource backed by a Laravel model.
type Resource[T any] = resource.Definition[T]

// Field declares a model field exposed to the panel.
type Field = resource.Field

// Concurrency configures the revision policy of a resource.
type Concurrency = resource.Concurrency

// ModelOptions configures model access and typed operation overrides.
type ModelOptions[T any] = laravelmodel.Options[T]

// Client selects the embedded browser client.
type Client string

const (
	// React is the default client.
	React Client = "react"
	// Vue is the Vue client.
	Vue Client = "vue"
)

// Config describes the panel installed by the host application.
type Config struct {
	Client    Client
	ClientFS  fs.FS
	LoginURL  string
	HomeURL   string
	Authorize func(*web.Request) error
	Resources []Registration
	// ResolvePrincipal supplies the trusted identity for this panel. A nil resolver uses Laravel authentication.
	ResolvePrincipal func(*web.Request) (Principal, bool, error)
	// TablePrefix overrides FLINT_TABLE_PREFIX for Flint-owned tables. Set it before migrating the database.
	TablePrefix string
	// AuthorizeAppearance grants permission to change the project palette and button fill.
	// A nil callback denies project changes. Use resource.ErrForbidden for a denial.
	AuthorizeAppearance func(*web.Request) error
	// DiagnoseError grants request-scoped access to a curated internal failure
	// description. A nil callback, an error, or an empty diagnostic withholds it.
	// The host must check the current administrator's permission and return only
	// content safe to include in a browser response.
	DiagnoseError func(r *web.Request, failure Failure) (Diagnostic, error)
}

// Registration binds a typed declaration to the panel at startup.
type Registration = panelweb.Registration

// Model registers a model-backed resource.
func Model[T any](definition Resource[T], options ModelOptions[T]) Registration {
	definition.Titles = maps.Clone(definition.Titles)
	definition.Fields = slices.Clone(definition.Fields)
	for i, field := range definition.Fields {
		definition.Fields[i].Labels = maps.Clone(field.Labels)
	}
	options.Filters = slices.Clone(options.Filters)

	return panelweb.NewRegistration(func() (laravelmodel.Compiled, error) {
		return laravelmodel.Compile(definition, options)
	})
}

// Panel is a Laravel package that mounts a Flint administrative panel.
type Panel struct {
	config  Config
	modules []Module
	legacy  bool
}

var _ laravel.Package = (*Panel)(nil)

// New prepares a panel with the compatibility set of built-in modules.
func New(cfg Config) *Panel {
	panel := newPanel(cfg, []Module{
		Dashboard(), CRUD(cfg.Resources...), ProjectAppearance(cfg.AuthorizeAppearance), PersonalTheme(), Sidebar(),
	})
	panel.legacy = true

	return panel
}

// NewWithModules prepares a panel with exactly the requested modules.
func NewWithModules(cfg Config, modules ...Module) *Panel {
	return newPanel(cfg, modules)
}

func newPanel(cfg Config, modules []Module) *Panel {
	cfg.Resources = slices.Clone(cfg.Resources)
	if cfg.LoginURL == "" {
		cfg.LoginURL = "/login"
	}

	if cfg.HomeURL == "" {
		cfg.HomeURL = "/"
	}

	if cfg.Client == "" {
		cfg.Client = React
	}

	owned := make([]Module, 0, len(modules))
	for _, module := range modules {
		owned = append(owned, panelweb.CloneModule(module))
	}

	return &Panel{config: cfg, modules: owned}
}

// Register validates the configuration before installing the panel.
func (p *Panel) Register(registrar *laravel.Registrar) error {
	if err := p.validate(); err != nil {
		return err
	}

	prefix := p.config.TablePrefix
	if prefix == "" {
		prefix = registrar.Env().String("FLINT_TABLE_PREFIX", panelstore.DefaultPrefix)
	}
	if err := panelstore.ValidatePrefix(prefix); err != nil {
		return err
	}

	bundle, err := loadBundle(p.config.Client, p.config.ClientFS)
	if err != nil {
		return err
	}

	handler, err := p.compile(bundle)
	if err != nil {
		return err
	}

	registrar.Views("flint", panelViews)
	registrar.Assets("flint", bundle.files)
	registrar.Migrations(bindMigrationPrefix(handler.registry.migrations, prefix)...)
	registrar.Commands(&prepareCommand{client: p.config.Client})
	handler.config.TablePrefix = prefix
	registrar.Web(handler.register)

	return nil
}

func bindMigrationPrefix(migrations []db.Migration, prefix string) []db.Migration {
	bound := slices.Clone(migrations)
	for i, migration := range migrations {
		if migration.Run != nil {
			bound[i].Run = func(ctx context.Context) error {
				return migration.Run(panelstore.WithPrefix(ctx, prefix))
			}
		}
	}
	return bound
}

func (p *Panel) validate() error {
	if p.config.Authorize == nil {
		return errors.New("flint: panel authorization is required")
	}

	if !panelweb.LocalURL(p.config.HomeURL) || !panelweb.LocalURL(p.config.LoginURL) {
		return errors.New("flint: home and login URLs must be local absolute paths")
	}

	if p.legacy && len(p.config.Resources) == 0 {
		return errors.New("flint: at least one resource is required")
	}

	if !p.legacy && len(p.config.Resources) != 0 {
		return errors.New("flint: pass resource registrations to the CRUD module with NewWithModules")
	}

	return nil
}

func (p *Panel) compile(bundle clientBundle) (*panelHandler, error) {
	modules := make([]Module, 0, len(p.modules))
	for _, module := range p.modules {
		resolved, err := admincrud.Compile(module, bundle.checkComponents)
		if err != nil {
			return nil, fmt.Errorf("flint: module %q: %w", module.ID, err)
		}
		modules = append(modules, resolved)
	}
	registry, err := compileRegistry(modules, bundle)
	if err != nil {
		return nil, err
	}

	return &panelHandler{config: p.config, version: bundle.version, registry: registry}, nil
}

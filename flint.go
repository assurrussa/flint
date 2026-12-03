// Package flint registers an administrative panel in a Laravel Go application.
package flint

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/appearance"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

const panelPath = "/admin"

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
	// AuthorizeAppearance grants permission to change the project palette and button fill.
	// A nil callback denies project changes. Use resource.ErrForbidden for a denial.
	AuthorizeAppearance func(*web.Request) error
}

// Registration binds a typed declaration to the panel at startup.
type Registration struct {
	compile func() (resource.Compiled, error)
}

// Model registers a model-backed resource.
func Model[T any](definition Resource[T], options ModelOptions[T]) Registration {
	definition.Fields = slices.Clone(definition.Fields)

	return Registration{compile: func() (resource.Compiled, error) {
		return laravelmodel.Compile(definition, options)
	}}
}

// Panel is a Laravel package that mounts a Flint administrative panel.
type Panel struct {
	config Config
}

var _ laravel.Package = (*Panel)(nil)

// New prepares a panel for installation in laravel.Options.Packages.
func New(cfg Config) *Panel {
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

	return &Panel{config: cfg}
}

// Register validates the configuration before installing the panel.
func (p *Panel) Register(registrar *laravel.Registrar) error {
	if err := p.validate(); err != nil {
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
	registrar.Migrations(appearance.Migrations...)
	registrar.Commands(&prepareCommand{client: p.config.Client})
	registrar.Web(handler.register)

	return nil
}

func (p *Panel) validate() error {
	if p.config.Authorize == nil {
		return errors.New("flint: panel authorization is required")
	}

	if !localURL(p.config.HomeURL) || !localURL(p.config.LoginURL) {
		return errors.New("flint: home and login URLs must be local absolute paths")
	}

	if len(p.config.Resources) == 0 {
		return errors.New("flint: at least one resource is required")
	}

	return nil
}

func localURL(value string) bool {
	parsed, err := url.Parse(value)

	return err == nil && parsed.Host == "" && strings.HasPrefix(value, "/") &&
		!strings.HasPrefix(value, "//") && !strings.Contains(value, "\\")
}

func (p *Panel) compile(bundle clientBundle) (*panelHandler, error) {
	h := &panelHandler{config: p.config, version: bundle.version}
	seen := make(map[string]bool, len(p.config.Resources))
	for _, registration := range p.config.Resources {
		if registration.compile == nil {
			return nil, errors.New("flint: invalid resource registration")
		}

		compiled, err := registration.compile()
		if err != nil {
			return nil, fmt.Errorf("flint: compile resource: %w", err)
		}

		definition := compiled.Definition()
		if definition.Key == settingsKey {
			return nil, fmt.Errorf("flint: resource key %q is reserved for panel settings", settingsKey)
		}
		if seen[definition.Key] {
			return nil, fmt.Errorf("flint: duplicate resource %q", definition.Key)
		}

		if err := bundle.checkComponents(definition); err != nil {
			return nil, err
		}

		seen[definition.Key] = true
		h.resources = append(h.resources, compiled)
	}

	return h, nil
}

func resourceRoutes(router *routing.Router, compiled resource.Compiled) {
	h := resourceHandler{
		resource: compiled,
		base:     panelPath + "/" + compiled.Definition().Key,
	}
	group := router.Prefix("/" + compiled.Definition().Key)
	group.Get("/", h.index)
	group.Get("/create", h.createForm)
	group.Get("/{id}/edit", h.editForm)
	group.Post("/", h.create)
	group.Patch("/{id}", h.update)
	group.Delete("/{id}", h.delete)
}

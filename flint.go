// Package flint registers an administrative panel in a Laravel Go application.
package flint

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"reflect"
	"slices"
	"sync/atomic"

	audit "github.com/assurrussa/laravel-go-audit"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/feature"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/vite"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/clientbundle"
	"github.com/assurrussa/flint/internal/featuregate"
	"github.com/assurrussa/flint/internal/laravelmodel"
	modadminauth "github.com/assurrussa/flint/internal/modules/adminauth"
	admincrud "github.com/assurrussa/flint/internal/modules/crud"
	"github.com/assurrussa/flint/internal/modules/dashboard"
	"github.com/assurrussa/flint/internal/modules/notifprefs"
	"github.com/assurrussa/flint/internal/modules/projectappearance"
	"github.com/assurrussa/flint/internal/modules/search"
	"github.com/assurrussa/flint/internal/panelregistry"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbacsql"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

const panelPath = panelweb.PanelPath

// Resource describes the screens for a Laravel model. Key determines the
// resource URL under the panel. Fields declare which model values to expose.
// For editable fields, choose a Concurrency policy or supply custom writers.
type Resource[T any] = resource.Definition[T]

// Field declares a model field exposed to the panel.
type Field = resource.Field

type BulkUpdate = resource.BulkUpdate

// Concurrency configures how a resource handles concurrent edits.
type Concurrency = resource.Concurrency

// ModelOptions connects a [Resource] to the host application. Scope limits
// the query to visible rows. Authorize checks each operation. It receives
// nil for collection and create checks. Both callbacks are required.
type ModelOptions[T any] = laravelmodel.Options[T]

// Relation connects a resource field to a Laravel model relationship.
type Relation[T any] = laravelmodel.Relation[T]

// RelationManager adds a native collection to a saved record's viewer and editor.
// Use [Related] to bind the collection to a registered resource.
type RelationManager[T any] = laravelmodel.RelationManager[T]

// Collection configures a typed relationship between a parent and its related model.
type Collection[T, R any] = laravelmodel.Collection[T, R]

// Related displays a native has_many or belongs_to_many association in a tab.
// The target resource supplies columns, filters, forms and access rules.
// Each write operation must be enabled explicitly.
func Related[T, R any](name, resourceKey string) Collection[T, R] {
	return laravelmodel.Related[T, R](name, resourceKey)
}

// BelongsTo declares a labelled list column backed by a Laravel belongs_to
// association. Use fields.Editable to enable the scoped form selector. The
// foreign key defaults to <association>_id; override it with fields.Column.
// Scope must add only WHERE predicates.
func BelongsTo[T, R any](
	key, title, name string,
	scope func(context.Context, *model.Builder[R]) *model.Builder[R],
	label func(R) string,
	options ...fields.Option,
) Relation[T] {
	return laravelmodel.BelongsTo[T](key, title, name, scope, label, options...)
}

// ManyRelation configures a many-to-many selector before Build adds it to Relations.
type ManyRelation[T, R any] = laravelmodel.ManyRelation[T, R]

// BelongsToMany edits links to existing records together with the parent form.
// Declare the pivot on the native model, then grant each kind of change explicitly.
func BelongsToMany[T, R any](
	key, title, name string,
	scope func(context.Context, *model.Builder[R]) *model.Builder[R],
	label func(R) string, options ...fields.Option,
) ManyRelation[T, R] {
	return laravelmodel.BelongsToMany[T](key, title, name, scope, label, options...)
}

// HasOne declares a read-only display column backed by a Laravel has_one association.
// Scope must add only WHERE predicates; label formats each loaded related record.
func HasOne[T, R any](
	key, title, name string,
	scope func(context.Context, *model.Builder[R]) *model.Builder[R],
	label func(R) string,
	options ...fields.Option,
) Relation[T] {
	return laravelmodel.HasOne[T](key, title, name, scope, label, options...)
}

// MorphTo declares a read-only display column backed by a Laravel polymorphic
// morph_to interface field. Label formats each loaded target; nil renders as empty.
func MorphTo[T any](
	key, title, name string,
	label func(any) string,
	options ...fields.Option,
) Relation[T] {
	return laravelmodel.MorphTo[T](key, title, name, label, options...)
}

// Client selects the embedded browser client.
type Client = panelweb.Client

const (
	// React is the default client.
	React = panelweb.React
	// Vue is the Vue client.
	Vue = panelweb.Vue
)

// FeatureScope resolves the active scope for non-global go.laravel.com/feature
// flags. Construct one with [FeatureScopeFor]. Global flags work automatically
// without configuring FeatureScope.
type FeatureScope = featuregate.ScopeResolver

// FeatureScopeFor binds a typed scope resolver (such as auth.User[User]) to
// evaluate non-global Laravel feature flags across routes, navigation,
// dashboard widgets and record actions.
func FeatureScopeFor[S feature.Scope](resolve func(context.Context) S) FeatureScope {
	if resolve == nil {
		return nil
	}
	return func(ctx context.Context, flag feature.Definition) (any, error) {
		return feature.For(resolve(ctx)).ValueOf(ctx, flag)
	}
}

// Config describes the core panel settings installed by the host application.
// Optional subsystems such as IndependentAuth, Access, NotificationPreferences
// and CRUD are configured through their respective modules passed to [New].
type Config struct {
	// BasePath mounts panel routes. An empty value defaults to /admin.
	BasePath string
	Client   Client
	ClientFS fs.FS
	LoginURL string
	HomeURL  string
	// TablePrefix overrides FLINT_TABLE_PREFIX for Flint-owned tables. Set it before migrating the database.
	TablePrefix string
	// UploadProfiles supplies shared settings for fields.FileFromProfile.
	// An unspecified disk still uses the host application's default Laravel disk.
	UploadProfiles map[string]resource.Upload
	// ResolvePrincipal supplies the trusted identity for this panel. A nil resolver uses Laravel authentication.
	ResolvePrincipal func(*web.Request) (Principal, bool, error)
	// Authorize checks panel admission for browser, direct Go, MCP and realtime callers.
	// Omit when Access supplies admission through RBAC.
	Authorize func(context.Context, Principal) error
	// DiagnoseError grants request-scoped access to a curated internal failure
	// description. A nil callback, an error, or an empty diagnostic withholds it.
	// The host must check the current administrator's permission and return only
	// content safe to include in a browser response.
	DiagnoseError func(r *web.Request, failure Failure) (Diagnostic, error)
	// Journal connects opted-in resources and modules to the application's audit journal.
	// Register its migrations once with Laravel, even when several panels share it.
	Journal *audit.Journal
	// FeatureScope evaluates non-global go.laravel.com/feature flags. Build it
	// with [FeatureScopeFor]. Global flags are evaluated automatically.
	FeatureScope FeatureScope
	// Vite optionally enables Vite HMR in APP_ENV=local when the dev server hot
	// file is active. Outside APP_ENV=local, Vite is strictly ignored (fail-closed)
	// and Flint serves its embedded assets.
	Vite *vite.Vite
	// ViteEntries lists the Vite entry points passed to Vite.Tags during local HMR.
	// Defaults to []string{"app.ts"} when empty.
	ViteEntries []string
}

type panelConfig struct {
	Config
	independentAuth      bool
	adminSecurity        AdminSecurityConfig
	adminSSO             AdminSSO
	adminInvitations     bool
	firstAdminSetupToken string
	adminProfile         *ProfileEditor
	access               *AccessConfig
	notifications        *notifprefs.Service
}

// Registration is a resource returned by [Model]. Pass it to [CRUD] or
// contribute it through [Module].Resources when the panel already has CRUD.
type Registration = panelweb.Registration

// Model combines the fields and presentation of a [Resource] with the host's
// [ModelOptions]. Flint validates the registration when Laravel boots the panel.
// The host owns the model and its migrations.
func Model[T any](definition Resource[T], options ModelOptions[T]) Registration {
	base := cloneResourceDraft(definition, options)

	return panelweb.NewRegistration(
		base.definition.Key,
		reflect.TypeFor[T](),
		func(profiles map[string]resource.Upload, patches []panelweb.ResourcePatch) (laravelmodel.Compiled, error) {
			draft := cloneResourceDraft(base.definition, base.options)
			for _, patch := range patches {
				if err := panelweb.PatchApply(patch, &draft); err != nil {
					return nil, err
				}
			}
			resolved, err := laravelmodel.ResolveUploadProfiles(
				draft.definition.Fields, profiles, draft.definition.UploadDirectory,
			)
			if err != nil {
				return nil, fmt.Errorf("resource %s: %w", draft.definition.Key, err)
			}
			draft.definition.Fields = resolved
			return laravelmodel.Compile(draft.definition, draft.options)
		},
	)
}

// Panel is a Laravel package that mounts a Flint administrative panel.
type Panel struct {
	config        panelConfig
	modules       []Module
	initErr       error
	customProfile bool
	operations    atomic.Pointer[panelOperations]
	authMailReady atomic.Bool
}

var _ laravel.Package = (*Panel)(nil)

// From returns the panel registered with the Laravel application carrying ctx.
// Like laravel.ServicesOf, it panics if the package was not installed. It does
// not start server services or grant the caller any permissions.
func From(ctx context.Context) *Panel {
	return laravel.ServicesOf[*Panel](ctx)
}

// New prepares a panel for the host's laravel.Options.Packages.
// With Laravel authentication, set Config.Authorize to admit staff or install
// [Access]. Add [CRUD] once for model resources ([StandardModules] includes it).
// Install [IndependentAuth] for Flint's own administrator accounts and sessions.
func New(cfg Config, modules ...Module) *Panel {
	return newPanel(cfg, modules)
}

func newPanel(cfg Config, modules []Module) *Panel {
	cfg.UploadProfiles = maps.Clone(cfg.UploadProfiles)
	cfg.ViteEntries = slices.Clone(cfg.ViteEntries)
	for name, upload := range cfg.UploadProfiles {
		upload.MediaTypes = slices.Clone(upload.MediaTypes)
		cfg.UploadProfiles[name] = upload
	}
	if cfg.BasePath == "" {
		cfg.BasePath = panelPath
	}
	if cfg.HomeURL == "" {
		cfg.HomeURL = "/"
	}
	if cfg.Client == "" {
		cfg.Client = React
	}

	resolved := panelConfig{Config: cfg}
	var initErrs []error
	owned := make([]Module, 0, len(modules)+1)
	hasProfile := false
	for _, module := range modules {
		cloned := panelweb.CloneModule(module)
		hasProfile = hasProfile || cloned.ID == panelweb.ProfileID
		switch feature := panelweb.ModuleFeature(cloned).(type) {
		case independentAuthFeature:
			switch {
			case feature.err != nil:
				initErrs = append(initErrs, feature.err)
			case resolved.independentAuth:
				initErrs = append(initErrs, errors.New("flint: duplicate IndependentAuth module"))
			default:
				resolved.independentAuth = true
				resolved.adminSecurity = feature.cfg.Security
				resolved.adminSSO = feature.cfg.SSO
				resolved.adminInvitations = feature.cfg.Invitations
				resolved.firstAdminSetupToken = feature.cfg.FirstAdminSetupToken
				resolved.adminProfile = feature.cfg.Profile
			}
		case accessFeature:
			switch {
			case feature.err != nil:
				initErrs = append(initErrs, feature.err)
			case resolved.access != nil:
				initErrs = append(initErrs, errors.New("flint: duplicate Access module"))
			default:
				resolved.access = cloneAccessConfig(feature.cfg)
			}
		case notificationsFeature:
			if resolved.notifications != nil {
				initErrs = append(initErrs, errors.New("flint: duplicate NotificationPreferences module"))
			} else {
				resolved.notifications = notifprefs.New(feature.cfg.Config)
				cloned = resolved.notifications.Module(resolved.BasePath)
			}
		}
		owned = append(owned, cloned)
	}

	if resolved.independentAuth && resolved.LoginURL == "" {
		resolved.LoginURL = panelweb.URL(resolved.BasePath, panelweb.AdminLoginPath)
	} else if resolved.LoginURL == "" {
		resolved.LoginURL = "/login"
	}

	if resolved.independentAuth && !hasProfile {
		owned = append(owned, independentProfileModule(resolved))
	}

	return &Panel{config: resolved, modules: owned, initErr: errors.Join(initErrs...), customProfile: hasProfile}
}

func cloneAccessConfig(cfg AccessConfig) *AccessConfig {
	access := cfg
	access.Permissions = slices.Clone(access.Permissions)
	access.Delegated = maps.Clone(access.Delegated)
	if access.Policies != nil {
		policies := *access.Policies
		policies.ByPermission = maps.Clone(policies.ByPermission)
		access.Policies = &policies
	}
	return &access
}

// Register validates the configuration before installing the panel.
func (p *Panel) Register(registrar *laravel.Registrar) error {
	if err := p.validate(); err != nil {
		return err
	}
	if err := p.validateIndependent(registrar.Config().App); err != nil {
		return err
	}

	prefix := p.config.TablePrefix
	if prefix == "" {
		prefix = registrar.Env().String("FLINT_TABLE_PREFIX", panelstore.DefaultPrefix)
	}
	if err := panelstore.ValidatePrefix(prefix); err != nil {
		return err
	}

	bundle, err := clientbundle.Load(p.config.Client, p.config.ClientFS, browserFiles)
	if err != nil {
		return err
	}

	var invitation *invitationPanel
	if p.config.adminInvitations {
		invitation, err = p.newInvitationPanel(registrar.Config(), prefix)
		if err != nil {
			return err
		}
	}
	handler, err := p.compile(bundle, invitation)
	if err != nil {
		return err
	}

	if p.config.independentAuth {
		prepared, err := handler.config.adminSecurity.PrepareTemplates()
		if err != nil {
			return err
		}
		handler.config.adminSecurity = prepared
		if err := handler.operations.mcp.ConfigureSession(registrar.Config().App, prepared); err != nil {
			return err
		}
		if err := handler.configureIndependentSession(registrar, prefix); err != nil {
			return err
		}
	}

	if invitation != nil {
		if err := invitation.Register(registrar, handler.config.adminSecurity); err != nil {
			return err
		}
	}
	handler.config.adminSecurity.RegisterMailViews(registrar)
	registrar.Services(p)
	if handler.operations.inbox != nil {
		registrar.Services(handler.operations.inbox)
	}
	registrar.Views("flint", panelViews)
	registrar.Assets("flint", bundle.Files)
	registrar.Migrations(bindMigrationPrefix(handler.registry.Migrations, prefix)...)
	// Commands remain discoverable independently of feature registration.
	p.registerCommands(registrar, handler, bundle, prefix, invitation)
	if p.setupUsesBuiltInAccess() {
		registrar.Migrations(bindMigrationPrefix(rbacsql.Migrations(), prefix)...)
	}
	if handler.registry.Modules[panelweb.AppearanceID] {
		registrar.Bare(func(router *routing.Router, _ *config.Config) {
			for _, mode := range []string{modadminauth.ThemeModeLight, modadminauth.ThemeModeDark} {
				router.Get("/flint/brand/"+mode, func(r *web.Request) *web.Response {
					return projectappearance.ServeBrandLogo(r.WithContext(panelstore.WithPrefix(r.Context(), prefix)), mode)
				}).Name("flint.brand." + mode)
			}
		})
	}
	handler.config.TablePrefix = prefix
	handler.operations.prefix = prefix
	if err := handler.registry.RegisterPackages(registrar); err != nil {
		return err
	}
	register := func(router *routing.Router, cfg *config.Config) {
		handler.register(router, cfg)
		// Laravel also calls Register when collecting migrations. Publish only
		// after the real application mounts the routes with its configuration.
		handler.operations.app = cfg
		p.operations.Store(handler.operations)
	}
	if p.config.independentAuth {
		registrar.Migrations(bindMigrationPrefix(adminauth.Migrations(), prefix)...)
		registrar.Migrations(bindMigrationPrefix(rbacsql.AdminSetupMigrations(), prefix)...)
		if p.config.adminSSO != nil {
			registrar.Migrations(bindMigrationPrefix([]db.Migration{
				adminauth.SSOLinkMigration(), adminauth.SSOLinkIndexMigration(),
			}, prefix)...)
			registrar.Migrations(p.config.adminSSO.Migrations()...)
		}
		registrar.Bare(func(router *routing.Router, _ *config.Config) {
			modadminauth.RegisterFormScripts(router, p.config.BasePath, nativeFormScripts)
		})
		registrar.Bare(register)
	} else {
		registrar.Web(register)
	}

	return nil
}

func (p *Panel) validateIndependent(app config.App) error {
	if p.config.adminProfile != nil && (!p.config.independentAuth || p.customProfile) {
		return errors.New("flint: IndependentAuth.Profile requires the built-in independent profile")
	}
	if err := validateAdminSetup(p.config); err != nil {
		return err
	}
	if !p.config.independentAuth {
		return nil
	}
	if err := adminauth.ValidateIndependentSettings(p.config.adminSecurity, app.URL, app.Env == config.Local); err != nil {
		return err
	}
	if p.config.adminSSO != nil {
		requireMFA := p.config.adminSecurity.MFA == MFARequired
		if provider, ok := p.config.adminSSO.(AdminSSOWithCallback); ok {
			return provider.ValidateCallback(app.URL, p.AdminSSOCallbackPath(), requireMFA)
		}
		if p.config.BasePath != panelPath {
			return errors.New("flint: a custom panel base path requires an SSO provider that accepts the callback path")
		}
		return p.config.adminSSO.Validate(app.URL, requireMFA)
	}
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
	if p.initErr != nil {
		return p.initErr
	}
	if !panelweb.ValidBasePath(p.config.BasePath) {
		return errors.New("flint: invalid panel base path")
	}
	if p.hasCustomAdmission() && p.config.Authorize != nil {
		return errors.New("flint: configure one panel admission policy")
	}
	if p.config.access == nil && !p.config.independentAuth && p.config.Authorize == nil {
		return errors.New("flint: panel authorization is required")
	}

	if !panelweb.LocalURL(p.config.HomeURL) || !panelweb.LocalURL(p.config.LoginURL) {
		return errors.New("flint: home and login URLs must be local absolute paths")
	}

	if p.config.independentAuth {
		if p.config.ResolvePrincipal != nil {
			return errors.New("flint: independent authentication supplies its own principal resolver")
		}
		if p.config.LoginURL != p.URL(panelweb.AdminLoginPath) {
			return fmt.Errorf("flint: independent authentication uses %s", p.URL(panelweb.AdminLoginPath))
		}
	}

	return nil
}

type compileContext struct {
	panel      *Panel
	bundle     clientBundle
	invitation *invitationPanel
	modules    []Module
	index      int
	module     Module
	registry   *registry
	operations *panelOperations
}

func (p *Panel) compile(bundle clientBundle, invitation *invitationPanel) (*panelHandler, error) {
	ctx := &compileContext{
		panel:      p,
		bundle:     bundle,
		invitation: invitation,
		modules:    make([]Module, 0, len(p.modules)+1),
		operations: &panelOperations{},
	}
	for _, module := range p.modules {
		ctx.modules = append(ctx.modules, panelweb.CloneModule(module))
	}
	ordered, err := panelregistry.OrderModules(ctx.modules)
	if err != nil {
		return nil, err
	}
	ctx.modules = ordered
	resources, err := admincrud.InstallResources(
		ctx.modules, bundle.CheckComponents, p.config.UploadProfiles, p.config.Journal != nil,
	)
	if err != nil {
		return nil, fmt.Errorf("flint: %w", err)
	}
	ctx.operations.resources = resources

	initial := len(ctx.modules)
	for i := range initial {
		hook := panelweb.ModuleBeforeCompile(ctx.modules[i])
		if hook == nil {
			continue
		}
		ctx.index = i
		ctx.module = ctx.modules[i]
		if err := hook(ctx); err != nil {
			return nil, err
		}
	}

	ops := ctx.operations
	registry, err := panelregistry.Compile(ctx.modules, bundle, p.config.BasePath, panelregistry.Contributions{
		ValidateWidgets: dashboard.ValidateWidgets, SearchPath: search.ProvidersPath,
		SearchHandler: func(r *web.Request) *web.Response { return search.ServeProviders(r, ops.searchProviders) },
	})
	if err != nil {
		return nil, err
	}
	ctx.registry = registry
	ctx.operations.searchProviders = registry.SearchProviders
	for _, module := range registry.Ordered {
		if module.ServerRuntime != nil {
			ctx.operations.serverRuntimes = append(ctx.operations.serverRuntimes, module.ServerRuntime)
		}
		if hook := panelweb.ModuleAfterCompile(module); hook != nil {
			ctx.module = module
			if err := hook(ctx); err != nil {
				return nil, err
			}
		}
	}
	if p.config.access == nil {
		if err := validateWithoutAccess(ctx.operations, registry); err != nil {
			return nil, err
		}
	}
	return &panelHandler{
		panel: p, config: p.config, version: bundle.Version, registry: registry, operations: ctx.operations,
		invitation: invitation,
	}, nil
}

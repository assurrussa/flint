// Package flint registers an administrative panel in a Laravel Go application.
package flint

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"sync"
	"sync/atomic"

	audit "github.com/assurrussa/laravel-go-audit"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/laravelmodel"
	admincrud "github.com/assurrussa/flint/internal/modules/crud"
	"github.com/assurrussa/flint/internal/modules/projectappearance"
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
	// Journal connects opted-in resources to the application's audit journal.
	// Register its migrations once with Laravel, even when several panels share it.
	Journal *audit.Journal
	// Notifications opts into personal delivery preferences for host-defined events.
	// For the built-in screen install Settings alongside it with NewWithModules.
	// Set Headless to keep only resolution and storage. No delivery provider is installed.
	Notifications *NotificationPreferencesConfig
	// Access enables role-based authorization and the local permission snapshot.
	Access *AccessConfig
	// BasePath mounts panel routes. An empty value defaults to /admin.
	BasePath  string
	Client    Client
	ClientFS  fs.FS
	LoginURL  string
	HomeURL   string
	Authorize func(*web.Request) error
	// Resources configures the CRUD module installed by New.
	// With NewWithModules, use Module.Resources or pass registrations to CRUD.
	Resources []Registration
	// UploadProfiles supplies shared settings for fields.FileFromProfile.
	// An unspecified disk still uses the host application's default Laravel disk.
	UploadProfiles map[string]resource.Upload
	// AuthorizePrincipal checks panel access for browser and direct Go calls.
	// The legacy Authorize callback supports browser requests only. If both
	// callbacks are omitted, Access can supply admission through RBAC.
	AuthorizePrincipal func(context.Context, Principal) error
	// IndependentAuth enables Flint accounts and a separate browser session under BasePath.
	// Authorize can add an application policy for those accounts.
	IndependentAuth bool
	// AdminProfile adds host-owned fields to the built-in independent profile.
	// For a host-owned profile, set ProfileOptions.Editor instead.
	AdminProfile *ProfileEditor
	// AdminSecurity configures independent login, recovery and optional mail.
	AdminSecurity AdminSecurityConfig
	// AdminSSO is an optional external browser identity provider for IndependentAuth.
	AdminSSO AdminSSO
	// AdminInvitations enables owner-issued invitations for independent accounts.
	AdminInvitations bool
	// FirstAdminSetupToken enables one-time browser setup for an empty installation.
	FirstAdminSetupToken string
	// ResolvePrincipal supplies the trusted identity for this panel. A nil resolver uses Laravel authentication.
	ResolvePrincipal func(*web.Request) (Principal, bool, error)
	// TablePrefix overrides FLINT_TABLE_PREFIX for Flint-owned tables. Set it before migrating the database.
	TablePrefix string
	// AuthorizeAppearance grants permission to change the project palette and button fill.
	// A nil callback denies project changes. Use resource.ErrForbidden for a denial.
	AuthorizeAppearance func(*web.Request) error
	// AuthorizeAppearancePrincipal grants edit access in every transport when
	// New installs the project appearance module. NewWithModules lets the host
	// set this policy through ProjectAppearanceWithPolicy.
	AuthorizeAppearancePrincipal func(context.Context, Principal) error
	// DiagnoseError grants request-scoped access to a curated internal failure
	// description. A nil callback, an error, or an empty diagnostic withholds it.
	// The host must check the current administrator's permission and return only
	// content safe to include in a browser response.
	DiagnoseError func(r *web.Request, failure Failure) (Diagnostic, error)
}

// Registration is a resource returned by [Model]. Pass it to [CRUD] or
// contribute it through [Module].Resources when the panel already has CRUD.
type Registration = panelweb.Registration

// Model combines the fields and presentation of a [Resource] with the host's
// [ModelOptions]. Flint validates the registration when Laravel boots the panel.
// The host owns the model and its migrations.
func Model[T any](definition Resource[T], options ModelOptions[T]) Registration {
	definition.Titles = maps.Clone(definition.Titles)
	definition.Presentation.Grid = laravelmodel.CloneGridPresentation(definition.Presentation.Grid)
	definition.Actions = slices.Clone(definition.Actions)
	for i := range definition.Actions {
		definition.Actions[i].Labels = maps.Clone(definition.Actions[i].Labels)
	}
	definition.Fields = slices.Clone(definition.Fields)
	for i, field := range definition.Fields {
		definition.Fields[i].Badges = resource.CloneBadges(field.Badges)
		if field.UploadProfile != nil {
			name := *field.UploadProfile
			definition.Fields[i].UploadProfile = &name
		}
		definition.Fields[i].Labels = maps.Clone(field.Labels)
		definition.Fields[i].Options = slices.Clone(field.Options)
		definition.Fields[i].ToggleFilter.Labels = maps.Clone(field.ToggleFilter.Labels)
	}
	options.Filters = slices.Clone(options.Filters)
	options.DefaultFilters = maps.Clone(options.DefaultFilters)
	options.Relations = slices.Clone(options.Relations)
	options.RelationManagers = slices.Clone(options.RelationManagers)
	options.Reactive = slices.Clone(options.Reactive)
	options.RecordActions = slices.Clone(options.RecordActions)
	options.Repeaters = slices.Clone(options.Repeaters)

	return panelweb.NewRegistration(func(profiles map[string]resource.Upload) (laravelmodel.Compiled, error) {
		resolved, err := laravelmodel.ResolveUploadProfiles(definition.Fields, profiles, definition.UploadDirectory)
		if err != nil {
			return nil, fmt.Errorf("resource %s: %w", definition.Key, err)
		}
		def := definition
		def.Fields = resolved
		return laravelmodel.Compile(def, options)
	})
}

// Panel is a Laravel package that mounts a Flint administrative panel.
type Panel struct {
	config        Config
	modules       []Module
	legacy        bool
	customProfile bool
	operations    atomic.Pointer[panelOperations]
	accessMu      sync.Mutex
	authMailReady atomic.Bool
}

var _ laravel.Package = (*Panel)(nil)

// From returns the panel registered with the Laravel application carrying ctx.
// Like laravel.ServicesOf, it panics if the package was not installed. It does
// not start server services or grant the caller any permissions.
func From(ctx context.Context) *Panel {
	return laravel.ServicesOf[*Panel](ctx)
}

// New prepares a panel with the compatibility set of built-in modules.
func New(cfg Config) *Panel {
	panel := newPanel(cfg, []Module{
		Dashboard(), CRUD(cfg.Resources...),
		projectappearance.New(cfg.AuthorizeAppearance, cfg.AuthorizeAppearancePrincipal), PersonalTheme(), Sidebar(),
	})
	panel.legacy = true

	return panel
}

// NewWithModules prepares a panel for the host's laravel.Options.Packages.
// With Laravel authentication, set Config.AuthorizePrincipal to admit staff.
// Add [CRUD] once for model resources. [StandardModules] already includes it.
// IndependentAuth adds a profile if needed.
func NewWithModules(cfg Config, modules ...Module) *Panel {
	return newPanel(cfg, modules)
}

func newPanel(cfg Config, modules []Module) *Panel {
	cfg.Resources = slices.Clone(cfg.Resources)
	cfg.UploadProfiles = maps.Clone(cfg.UploadProfiles)
	for name, upload := range cfg.UploadProfiles {
		upload.MediaTypes = slices.Clone(upload.MediaTypes)
		cfg.UploadProfiles[name] = upload
	}
	if cfg.Access != nil {
		access := *cfg.Access
		access.Permissions = slices.Clone(access.Permissions)
		access.Delegated = maps.Clone(access.Delegated)
		if access.Policies != nil {
			policies := *access.Policies
			policies.ByPermission = maps.Clone(policies.ByPermission)
			access.Policies = &policies
		}
		cfg.Access = &access
	}
	if cfg.BasePath == "" {
		cfg.BasePath = panelPath
	}
	if cfg.IndependentAuth && cfg.LoginURL == "" {
		cfg.LoginURL = panelweb.URL(cfg.BasePath, panelweb.AdminLoginPath)
	} else if cfg.LoginURL == "" {
		cfg.LoginURL = "/login"
	}

	if cfg.HomeURL == "" {
		cfg.HomeURL = "/"
	}

	if cfg.Client == "" {
		cfg.Client = React
	}

	owned := make([]Module, 0, len(modules)+2)
	if cfg.Notifications != nil {
		cfg.Notifications = cfg.Notifications.clone()
	}
	hasProfile := false
	for _, module := range modules {
		owned = append(owned, panelweb.CloneModule(module))
		hasProfile = hasProfile || module.ID == panelweb.ProfileID
	}

	if cfg.IndependentAuth && !hasProfile {
		owned = append(owned, independentProfileModule(cfg))
	}

	return &Panel{config: cfg, modules: owned, customProfile: hasProfile}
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

	bundle, err := loadBundle(p.config.Client, p.config.ClientFS)
	if err != nil {
		return err
	}

	var invitation *invitationPanel
	if p.config.AdminInvitations {
		invitation, err = p.newInvitationPanel(registrar.Config(), prefix)
		if err != nil {
			return err
		}
	}
	handler, err := p.compile(bundle, invitation)
	if err != nil {
		return err
	}

	if p.config.IndependentAuth {
		prepared, err := handler.config.AdminSecurity.PrepareTemplates()
		if err != nil {
			return err
		}
		handler.config.AdminSecurity = prepared
		if err := handler.operations.mcp.configureSession(registrar.Config().App, prepared); err != nil {
			return err
		}
		if err := handler.configureIndependentSession(registrar, prefix); err != nil {
			return err
		}
	}

	if invitation != nil {
		invitation.service.Mail = handler.config.AdminSecurity
		if err := invitation.register(registrar); err != nil {
			return err
		}
	}
	handler.config.AdminSecurity.RegisterMailViews(registrar)
	registrar.Services(p)
	registrar.Views("flint", panelViews)
	registrar.Assets("flint", bundle.files)
	registrar.Migrations(bindMigrationPrefix(handler.registry.migrations, prefix)...)
	// Commands remain discoverable independently of feature registration.
	p.registerCommands(registrar, prefix, handler.config.AdminSecurity, invitation)
	if p.setupUsesBuiltInAccess() {
		registrar.Migrations(bindMigrationPrefix(rbacsql.Migrations(), prefix)...)
	}
	if handler.registry.modules[panelweb.AppearanceID] {
		registrar.Bare(func(router *routing.Router, _ *config.Config) {
			for _, mode := range []string{themeModeLight, themeModeDark} {
				router.Get("/flint/brand/"+mode, func(r *web.Request) *web.Response {
					return projectappearance.ServeBrandLogo(r.WithContext(panelstore.WithPrefix(r.Context(), prefix)), mode)
				}).Name("flint.brand." + mode)
			}
		})
	}
	handler.config.TablePrefix = prefix
	handler.operations.prefix = prefix
	if err := handler.registry.registerPackages(registrar); err != nil {
		return err
	}
	register := func(router *routing.Router, cfg *config.Config) {
		handler.register(router, cfg)
		// Laravel also calls Register when collecting migrations. Publish only
		// after the real application mounts the routes with its configuration.
		handler.operations.app = cfg
		p.operations.Store(handler.operations)
	}
	if p.config.IndependentAuth {
		registrar.Migrations(bindMigrationPrefix(adminauth.Migrations(), prefix)...)
		registrar.Migrations(bindMigrationPrefix(rbacsql.AdminSetupMigrations(), prefix)...)
		if p.config.AdminSSO != nil {
			registrar.Migrations(bindMigrationPrefix([]db.Migration{
				adminauth.SSOLinkMigration(), adminauth.SSOLinkIndexMigration(),
			}, prefix)...)
			registrar.Migrations(p.config.AdminSSO.Migrations()...)
		}
		registrar.Bare(func(router *routing.Router, _ *config.Config) { registerAdminFormScripts(router, p.config.BasePath) })
		registrar.Bare(register)
	} else {
		registrar.Web(register)
	}

	return nil
}

func (r *registry) registerPackages(registrar *laravel.Registrar) error {
	for _, module := range r.ordered {
		if module.Package == nil {
			continue
		}
		if err := module.Package.Register(registrar); err != nil {
			return fmt.Errorf("flint: module %s package: %w", module.ID, err)
		}
	}
	return nil
}

func (p *Panel) validateIndependent(app config.App) error {
	if p.config.AdminProfile != nil && (!p.config.IndependentAuth || p.customProfile) {
		return errors.New("flint: AdminProfile requires the built-in IndependentAuth profile")
	}
	if err := validateAdminSetup(p.config); err != nil {
		return err
	}
	if !p.config.IndependentAuth {
		if p.config.AdminSecurity.Configured() || p.config.AdminSSO != nil {
			return errors.New("flint: admin security requires IndependentAuth")
		}
		return nil
	}
	if err := adminauth.ValidateIndependentSettings(p.config.AdminSecurity, app.URL, app.Env == config.Local); err != nil {
		return err
	}
	if p.config.AdminSSO != nil {
		requireMFA := p.config.AdminSecurity.MFA == MFARequired
		if provider, ok := p.config.AdminSSO.(AdminSSOWithCallback); ok {
			return provider.ValidateCallback(app.URL, p.AdminSSOCallbackPath(), requireMFA)
		}
		if p.config.BasePath != panelPath {
			return errors.New("flint: a custom panel base path requires an SSO provider that accepts the callback path")
		}
		return p.config.AdminSSO.Validate(app.URL, requireMFA)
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
	if !panelweb.ValidBasePath(p.config.BasePath) {
		return errors.New("flint: invalid panel base path")
	}
	if p.config.Authorize != nil && p.config.AuthorizePrincipal != nil {
		return errors.New("flint: configure one panel authorization policy")
	}
	if p.hasCustomAdmission() && (p.config.Authorize != nil || p.config.AuthorizePrincipal != nil) {
		return errors.New("flint: configure one panel admission policy")
	}
	if p.config.AuthorizeAppearance != nil && p.config.AuthorizeAppearancePrincipal != nil {
		return errors.New("flint: configure one project appearance authorization policy")
	}
	if p.config.Access == nil && !p.config.IndependentAuth && p.config.Authorize == nil && p.config.AuthorizePrincipal == nil {
		return errors.New("flint: panel authorization is required")
	}

	if !panelweb.LocalURL(p.config.HomeURL) || !panelweb.LocalURL(p.config.LoginURL) {
		return errors.New("flint: home and login URLs must be local absolute paths")
	}

	if p.config.IndependentAuth {
		if p.config.ResolvePrincipal != nil {
			return errors.New("flint: independent authentication supplies its own principal resolver")
		}
		if p.config.LoginURL != p.URL(panelweb.AdminLoginPath) {
			return fmt.Errorf("flint: independent authentication uses %s", p.URL(panelweb.AdminLoginPath))
		}
	}

	if p.legacy && p.config.Access == nil && !p.config.IndependentAuth && len(p.config.Resources) == 0 {
		return errors.New("flint: at least one resource is required")
	}

	if !p.legacy && len(p.config.Resources) != 0 {
		return errors.New("flint: NewWithModules requires registrations in Module.Resources or flint.CRUD(...)")
	}

	return nil
}

func (p *Panel) compile(bundle clientBundle, invitation *invitationPanel) (*panelHandler, error) {
	modules := make([]Module, 0, len(p.modules)+1)
	if preferences := p.config.Notifications; preferences != nil {
		modules = append(modules, preferences.module(p.config.BasePath))
	}
	operations := &panelOperations{}
	for _, module := range p.modules {
		modules = append(modules, withAdministratorGrid(module, bundle))
		if service, ok := panelweb.ProjectAppearanceService(module); ok {
			operations.appearance = &service
		}
	}
	resources, err := admincrud.InstallResources(modules, bundle.checkComponents, p.config.UploadProfiles, p.config.Journal != nil)
	if err != nil {
		return nil, fmt.Errorf("flint: %w", err)
	}
	operations.resources = resources
	if err := p.installMCP(modules, operations); err != nil {
		return nil, err
	}
	if err := p.installBackground(modules, operations); err != nil {
		return nil, err
	}
	operations.auditLog = slices.ContainsFunc(modules, func(m Module) bool { return m.ID == auditModuleID })
	if operations.auditLog && p.config.Journal == nil {
		return nil, errors.New("flint: AuditLog requires Config.Journal")
	}
	if invitation != nil {
		modules = append(modules, invitation.module(modules))
	}
	registry, err := compileRegistry(modules, bundle, p.config.BasePath)
	if err != nil {
		return nil, err
	}
	operations.installModules(registry)

	if p.config.IndependentAuth {
		for _, page := range []string{accountSecurityPage, guestPage} {
			if !slices.Contains(bundle.pages, page) {
				return nil, fmt.Errorf("independent authentication requires page %q in the selected client", page)
			}
		}
		for _, route := range registry.routes {
			if isAdminAuthRoute(route.Path) || (invitation != nil && route.Path == invitationAcceptRoute) {
				return nil, fmt.Errorf("flint: independent authentication reserves %s%s", p.config.BasePath, route.Path)
			}
		}
	}

	if err := p.compileAccess(operations, registry); err != nil {
		return nil, err
	}
	if err := p.installDeveloper(registry.ordered, operations, bundle); err != nil {
		return nil, err
	}
	return &panelHandler{
		panel: p, config: p.config, version: bundle.version, registry: registry, operations: operations,
		invitation: invitation,
	}, nil
}

func (operations *panelOperations) installModules(registry *registry) {
	for _, module := range registry.ordered {
		if pkg, ok := module.Package.(inboxPackage); ok {
			operations.inbox = &inboxService{inboxPackage: pkg, registry: registry}
		}
		if module.ServerRuntime != nil {
			operations.serverRuntimes = append(operations.serverRuntimes, module.ServerRuntime)
		}
	}
}

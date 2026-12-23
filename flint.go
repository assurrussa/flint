// Package flint registers an administrative panel in a Laravel Go application.
package flint

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
	"sync/atomic"

	audit "github.com/assurrussa/laravel-go-audit"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/feature"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/vite"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/history"
	"github.com/assurrussa/flint/inspector"
	intadminauth "github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/clientbundle"
	"github.com/assurrussa/flint/internal/featuregate"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/locale"
	accessmod "github.com/assurrussa/flint/internal/modules/access"
	modadminauth "github.com/assurrussa/flint/internal/modules/adminauth"
	admincrud "github.com/assurrussa/flint/internal/modules/crud"
	"github.com/assurrussa/flint/internal/modules/dashboard"
	"github.com/assurrussa/flint/internal/modules/notifprefs"
	"github.com/assurrussa/flint/internal/modules/projectappearance"
	"github.com/assurrussa/flint/internal/modules/search"
	"github.com/assurrussa/flint/internal/modules/sidebar"
	"github.com/assurrussa/flint/internal/modules/staffprofiles"
	"github.com/assurrussa/flint/internal/panelregistry"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbacsql"
	"github.com/assurrussa/flint/operations"
	"github.com/assurrussa/flint/profile"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

const panelPath = panelweb.PanelPath

// Resource declares a model-backed Flint CRUD resource in one cohesive struct.
// Key determines the resource URL under the panel. Fields, Relations and Repeaters
// declare exposed data; Scope and Authorize are required and fail closed.
type Resource[T any] struct {
	// Identity, navigation and presentation.
	Key              string
	Title            string
	Titles           map[string]string
	PrimaryKeyColumn string
	Navigation       resource.Navigation
	Presentation     resource.Presentation
	Pagination       datagrid.Pagination
	UploadDirectory  string
	DirectView       bool
	CompactActions   bool
	OverflowActions  []resource.RowAction

	// Fields, relationships, repeaters and reactivity.
	Fields           []Field
	Relations        []Relation[T]
	RelationManagers []RelationManager[T]
	Repeaters        []Group[T]
	Reactive         []Reaction[T]
	Translations     *resource.TranslationColumns
	Wizard           *Wizard[T]

	// Concurrency, trash, bulk/batch operations and actions.
	Concurrency     Concurrency
	SoftDelete      bool
	BulkRestore     bool
	BulkTrash       bool
	ForceDelete     bool
	BulkForceDelete bool
	BulkUpdates     []BulkUpdate
	BatchEdit       []string
	Actions         []RecordAction[T]
	TitleAction     func(context.Context, resource.ListContext) (resource.ListTitleAction, error)

	// Filtering, scoping and authorization.
	Connection            *db.DB
	Scope                 func(context.Context, *model.Builder[T]) *model.Builder[T]
	MediaScope            func(*model.Builder[T]) *model.Builder[T]
	Authorize             func(context.Context, resource.Operation, *T) error
	AuthorizeEdit         func(context.Context, T) error
	AuthorizeFields       func(context.Context) (resource.FieldPolicy, error)
	AuthorizeRecordFields func(context.Context, T) (resource.FieldPolicy, error)
	AccessScopes          func(ctx context.Context, row T) ([]access.ScopeRef, error)
	AccessScopeQuery      func(ctx context.Context, grants []access.ScopeRef) (*db.Query, error)
	Filters               []crud.Option[T]
	DefaultFilters        map[string]string
	ListScope             func(ctx context.Context, filters map[string]string) (crud.Predicate[T], error)

	// Validation, custom persistence hooks and data lifecycle.
	ValidateCreate     func(context.Context, T) (validation.Errors, error)
	ValidateUpdate     func(context.Context, T) (validation.Errors, error)
	ValidateUpdateWith func(context.Context, UpdateCheck[T]) (validation.Errors, error)
	ValidateDelete     func(context.Context, resource.Operation, T) error
	Create             func(context.Context, *T) error
	Update             func(context.Context, *T, db.Values) error
	Delete             func(context.Context, *T) error
	AfterWrite         func(context.Context, resource.Operation, T) error
	History            *history.Options[T]
	Export             *operations.ExportOptions[T]
	Import             *operations.ImportOptions[T]
}

// Field declares a model field exposed to the panel.
type Field = resource.Field

type BulkUpdate = resource.BulkUpdate

// Concurrency configures how a resource handles concurrent edits.
type Concurrency = resource.Concurrency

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

// MorphTarget configures one allowed polymorphic model target for [MorphToSelect].
type MorphTarget = laravelmodel.MorphTarget

// MorphOption declares one allowed polymorphic target model for [MorphToSelect].
// If morphType is empty, it defaults to model.MorphName[R]().
func MorphOption[R any](
	morphType, title string,
	scope func(context.Context, *model.Builder[R]) *model.Builder[R],
	label func(R) string,
) MorphTarget {
	return laravelmodel.MorphOption[R](morphType, title, scope, label)
}

// MorphToSelect declares an editable polymorphic selector backed by a Laravel
// model:"morph_to" association and its <name>_type and <name>_id columns.
func MorphToSelect[T any](
	key, title, name string,
	targets []MorphTarget,
	options ...fields.Option,
) Relation[T] {
	return laravelmodel.MorphToSelect[T](key, title, name, targets, options...)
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
	// Inspector measures authorized page and table reads. Install the same
	// inspector on laravel.Options to receive SQL events.
	Inspector *inspector.Inspector
	// Journal connects opted-in resources and modules to the application's audit journal.
	// Register its migrations once with Laravel, even when several panels share it.
	Journal *audit.Journal
	// FeatureScope evaluates non-global go.laravel.com/feature flags. Build it
	// with [FeatureScopeFor]. Global flags are evaluated automatically.
	FeatureScope FeatureScope
	// Icons optionally registers custom SVG path icons available to sidebar navigation,
	// actions, and <Icon name="..." /> without requiring a custom frontend bundle.
	Icons map[string]IconSpec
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
	adminSecurity        adminauth.SecurityConfig
	adminSSO             modadminauth.Providers
	adminInvitations     bool
	firstAdminSetupToken string
	adminProfile         *profile.Editor
	access               *access.Config
	notifications        *notifprefs.Service
	locales              locale.Options
}

// IconSpec defines a custom SVG path icon registered via [Config.Icons].
type IconSpec = panelweb.IconSpec

// Registration is a resource returned by [Model]. Pass it to [CRUD] or
// contribute it through [Module].Resources when the panel already has CRUD.
type Registration = panelweb.Registration

// Model compiles a unified [Resource] declaration into a panel registration.
// Flint validates the registration when Laravel boots the panel; the host owns
// the model and its migrations.
func Model[T any](res Resource[T]) Registration {
	definition := resource.Definition[T]{
		Key:              res.Key,
		Title:            res.Title,
		Titles:           res.Titles,
		PrimaryKeyColumn: res.PrimaryKeyColumn,
		Navigation:       res.Navigation,
		Fields:           res.Fields,
		Concurrency:      res.Concurrency,
		Pagination:       res.Pagination,
		UploadDirectory:  res.UploadDirectory,
		SoftDelete:       res.SoftDelete,
		BulkRestore:      res.BulkRestore,
		BulkTrash:        res.BulkTrash,
		ForceDelete:      res.ForceDelete,
		BulkForceDelete:  res.BulkForceDelete,
		BulkUpdates:      res.BulkUpdates,
		BatchEdit:        res.BatchEdit,
		CompactActions:   res.CompactActions,
		OverflowActions:  res.OverflowActions,
		DirectView:       res.DirectView,
		Presentation:     res.Presentation,
	}
	options := laravelmodel.Options[T]{
		Translations:          res.Translations,
		Wizard:                res.Wizard,
		Connection:            res.Connection,
		Scope:                 res.Scope,
		MediaScope:            res.MediaScope,
		Authorize:             res.Authorize,
		AuthorizeEdit:         res.AuthorizeEdit,
		AuthorizeFields:       res.AuthorizeFields,
		AuthorizeRecordFields: res.AuthorizeRecordFields,
		Actions:               res.Actions,
		History:               res.History,
		Export:                res.Export,
		Import:                res.Import,
		AccessScopes:          res.AccessScopes,
		AccessScopeQuery:      res.AccessScopeQuery,
		ValidateCreate:        res.ValidateCreate,
		ValidateUpdate:        res.ValidateUpdate,
		ValidateUpdateWith:    res.ValidateUpdateWith,
		ValidateDelete:        res.ValidateDelete,
		Create:                res.Create,
		Update:                res.Update,
		Delete:                res.Delete,
		AfterWrite:            res.AfterWrite,
		TitleAction:           res.TitleAction,
		Filters:               res.Filters,
		DefaultFilters:        res.DefaultFilters,
		ListScope:             res.ListScope,
		Relations:             res.Relations,
		RelationManagers:      res.RelationManagers,
		Reactive:              res.Reactive,
		Repeaters:             res.Repeaters,
	}
	return panelweb.Model(definition, options)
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
	registerPanelBridge()
	cfg.UploadProfiles = maps.Clone(cfg.UploadProfiles)
	cfg.ViteEntries = slices.Clone(cfg.ViteEntries)
	if len(cfg.Icons) > 0 {
		clonedIcons := make(map[string]IconSpec, len(cfg.Icons))
		for k, v := range cfg.Icons {
			v.Paths = slices.Clone(v.Paths)
			clonedIcons[k] = v
		}
		cfg.Icons = clonedIcons
	}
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
		case modadminauth.Feature:
			switch {
			case feature.Err != nil:
				initErrs = append(initErrs, feature.Err)
			case resolved.independentAuth:
				initErrs = append(initErrs, errors.New("flint: duplicate IndependentAuth module"))
			default:
				resolved.independentAuth = true
				resolved.adminSecurity = feature.Config.Security
				resolved.adminSSO = modadminauth.NormalizeProviders(feature.Config)
				resolved.adminInvitations = feature.Config.Invitations
				resolved.firstAdminSetupToken = feature.Config.FirstAdminSetupToken
				resolved.adminProfile = feature.Config.Profile
			}
		case accessmod.Feature:
			switch {
			case feature.Err != nil:
				initErrs = append(initErrs, feature.Err)
			case resolved.access != nil:
				initErrs = append(initErrs, errors.New("flint: duplicate Access module"))
			default:
				resolved.access = cloneAccessConfig(feature.Config)
			}
		case *notifprefs.Service:
			if resolved.notifications != nil {
				initErrs = append(initErrs, errors.New("flint: duplicate NotificationPreferences module"))
			} else {
				resolved.notifications = notifprefs.New(feature.Config)
				cloned = resolved.notifications.Bind(cloned, resolved.BasePath)
			}
		case locale.Options:
			resolved.locales = feature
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

func cloneAccessConfig(cfg access.Config) *access.Config {
	copied := cfg
	copied.Permissions = slices.Clone(copied.Permissions)
	if copied.Policies != nil {
		policies := *copied.Policies
		policies.ByPermission = maps.Clone(policies.ByPermission)
		copied.Policies = &policies
	}
	return &copied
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

	var invitation *invitationPanel
	if p.config.adminInvitations {
		var err error
		invitation, err = p.newInvitationPanel(registrar.Config(), prefix)
		if err != nil {
			return err
		}
	}
	handler, bundle, bundleErrText, err := p.compileForRegister(registrar.Config().App.Env, invitation)
	if err != nil {
		return err
	}

	if p.config.independentAuth {
		if err := p.configureIndependentAuth(registrar, handler, prefix); err != nil {
			return err
		}
	}
	if invitation != nil {
		if err := invitation.Register(registrar, handler.config.adminSecurity); err != nil {
			return err
		}
	}
	handler.config.adminSecurity.RegisterMailViews(registrar)
	p.registerServices(registrar, handler.operations)
	registrar.Views("flint", panelViews)
	if bundle.Files != nil {
		registrar.Assets("flint", bundle.Files)
	}
	registrar.Migrations(bindMigrationPrefix(handler.registry.Migrations, prefix)...)
	// Commands remain discoverable independently of feature registration and unbuilt UI assets.
	p.registerCommands(registrar, handler, bundle, bundleErrText, prefix, invitation)
	if p.setupUsesBuiltInAccess() {
		registrar.Migrations(bindMigrationPrefix(rbacsql.Migrations(), prefix)...)
	}
	if p.config.independentAuth {
		registrar.Migrations(bindMigrationPrefix(intadminauth.Migrations(), prefix)...)
		registrar.Migrations(bindMigrationPrefix(rbacsql.AdminSetupMigrations(), prefix)...)
		if p.config.adminSSO != nil {
			registrar.Migrations(bindMigrationPrefix(p.config.adminSSO.LinkMigrations(), prefix)...)
			registrar.Migrations(p.config.adminSSO.Migrations()...)
		}
	}
	handler.config.TablePrefix = prefix
	handler.operations.prefix = prefix
	if err := handler.registry.RegisterPackages(registrar); err != nil {
		return err
	}
	if bundleErrText != "" {
		// CLI scaffolding mode only: never mount HTTP routes with an unverified client bundle.
		return nil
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
	register := func(router *routing.Router, cfg *config.Config) {
		handler.register(router, cfg)
		// Laravel also calls Register when collecting migrations. Publish only
		// after the real application mounts the routes with its configuration.
		handler.operations.app = cfg
		p.operations.Store(handler.operations)
	}
	if p.config.independentAuth {
		registrar.Bare(func(router *routing.Router, _ *config.Config) {
			modadminauth.RegisterFormScripts(router, p.config.BasePath, nativeFormScripts)
		})
		registrar.Bare(register)
	} else {
		registrar.Web(register)
	}

	return nil
}

func (p *Panel) compileForRegister(
	env config.Environment, invitation *invitationPanel,
) (*panelHandler, clientBundle, string, error) {
	cliScaffolding := isCLIScaffoldingArgs(os.Args[1:])
	var bundleErrText string
	bundle, err := p.loadClientBundle(env)
	if err != nil {
		if !cliScaffolding {
			return nil, clientBundle{}, "", err
		}
		bundleErrText = err.Error()
		bundle = clientbundle.Dev(p.config.Client)
	}
	handler, err := p.compile(bundle, invitation)
	if err != nil {
		if !cliScaffolding || bundleErrText != "" {
			return nil, clientBundle{}, "", err
		}
		bundleErrText = err.Error()
		bundle = clientbundle.Dev(p.config.Client)
		handler, err = p.compile(bundle, invitation)
		if err != nil {
			return nil, clientBundle{}, "", err
		}
	}
	return handler, bundle, bundleErrText, nil
}

func (p *Panel) configureIndependentAuth(registrar *laravel.Registrar, handler *panelHandler, prefix string) error {
	prepared, err := handler.config.adminSecurity.PrepareTemplates()
	if err != nil {
		return err
	}
	handler.config.adminSecurity = prepared
	if err := handler.operations.mcp.ConfigureSession(registrar.Config().App, prepared); err != nil {
		return err
	}
	return handler.configureIndependentSession(registrar, prefix)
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
	if err := intadminauth.ValidateIndependentSettings(p.config.adminSecurity, app.URL, app.Env == config.Local); err != nil {
		return err
	}
	return p.config.adminSSO.Validate(app.URL, p.config.BasePath, p.config.adminSecurity.MFA == adminauth.MFARequired)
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
	return validateIcons(p.config.Icons)
}

func validateIcons(icons map[string]IconSpec) error {
	for name, spec := range icons {
		if strings.TrimSpace(name) == "" || len(name) > 64 {
			return fmt.Errorf("flint: invalid icon name %q", name)
		}
		if spec.ViewBox != "" && !validIconViewBox(spec.ViewBox) {
			return fmt.Errorf("flint: icon %q has invalid viewBox %q", name, spec.ViewBox)
		}
		if len(spec.Paths) == 0 || len(spec.Paths) > 32 {
			return fmt.Errorf("flint: icon %q requires 1–32 SVG paths", name)
		}
		for _, path := range spec.Paths {
			trimmed := strings.TrimSpace(path)
			if trimmed == "" || len(trimmed) > 8192 || !validSVGPathData(trimmed) {
				return fmt.Errorf("flint: icon %q contains an invalid SVG path", name)
			}
		}
	}
	return nil
}

func validIconViewBox(v string) bool {
	parts := strings.Fields(v)
	if len(parts) != 4 {
		return false
	}
	for _, part := range parts {
		for _, r := range part {
			if (r < '0' || r > '9') && r != '.' && r != '-' && r != '+' {
				return false
			}
		}
	}
	return true
}

func validSVGPathData(d string) bool {
	for _, r := range d {
		switch {
		case r >= '0' && r <= '9':
		case r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == ',' || r == '.' || r == '-' || r == '+':
		case strings.ContainsRune("MmLlHhVvCcSsQqTtAaZz", r):
		default:
			return false
		}
	}
	return true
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
	if observe := p.config.Inspector; observe != nil {
		for _, compiled := range resources {
			laravelmodel.ObserveSelections(compiled, observe.ForTable)
		}
	}
	ctx.operations.resources = resources

	if err := runBeforeCompileHooks(ctx); err != nil {
		return nil, err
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
	if err := sidebar.ValidateHeaderLinks(registry.HeaderLinks, registry.NavByID, ops.resources); err != nil {
		return nil, err
	}
	if err := panelweb.ValidateWidgetLinks(registry.Widgets, ops.resources); err != nil {
		return nil, err
	}
	ctx.operations.searchProviders = registry.SearchProviders
	if err := runAfterCompileHooks(ctx); err != nil {
		return nil, err
	}
	ctx.operations.needsServerRuntime = p.config.access != nil || p.config.independentAuth || len(ctx.operations.serverRuntimes) > 0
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

func runBeforeCompileHooks(ctx *compileContext) error {
	initial := len(ctx.modules)
	for i := range initial {
		ctx.index = i
		ctx.module = ctx.modules[i]
		if err := runBuiltinBeforeCompile(ctx); err != nil {
			return err
		}
		if feature, ok := panelweb.ModuleFeature(ctx.modules[i]).(staffprofiles.Feature); ok {
			if err := compileStaffProfilesBefore(ctx, feature.Options); err != nil {
				return err
			}
		}
		if hook := panelweb.ModuleBeforeCompile(ctx.modules[i]); hook != nil {
			if err := hook(ctx); err != nil {
				return err
			}
		}
	}
	return nil
}

func runBuiltinBeforeCompile(ctx *compileContext) error {
	switch ctx.module.ID {
	case "flint.mcp":
		return compileMCPBefore(ctx)
	case accessModuleID:
		return compileAccessBefore(ctx)
	case independentAuthModuleID:
		return compileIndependentBefore(ctx)
	case "flint.operations":
		return compileBackgroundBefore(ctx)
	case "flint.audit":
		return compileAuditBefore(ctx)
	case "flint.model-fields":
		return compileModelFieldsBefore(ctx)
	default:
		return nil
	}
}

func compileStaffProfilesBefore(ctx *compileContext, opts staffprofiles.Options) error {
	p := ctx.panel
	var hasAdminDirectory bool
	hooks := staffprofiles.HostHooks{
		Journal: func() *audit.Journal { return p.config.Journal },
		AdminDirectoryURL: func(r *web.Request) string {
			if !hasAdminDirectory {
				return ""
			}
			if err := p.Access().CanManage(r.Context()); err != nil {
				return ""
			}
			return panelweb.URL(panelweb.BasePath(r.Context()), accessAdministratorsPath)
		},
	}
	for _, m := range ctx.modules {
		for _, nav := range m.Navigation {
			if nav.ID == accessAdministratorsID && nav.Path == accessAdministratorsPath {
				hasAdminDirectory = true
			}
		}
	}
	rebuilt := staffprofiles.New(opts, hooks)
	if rebuilt.Validate != nil {
		if err := rebuilt.Validate(); err != nil {
			return err
		}
	}
	ctx.modules[ctx.index] = rebuilt
	return nil
}

func runAfterCompileHooks(ctx *compileContext) error {
	for _, module := range ctx.registry.Ordered {
		if module.ServerRuntime != nil {
			ctx.operations.serverRuntimes = append(ctx.operations.serverRuntimes, module.ServerRuntime)
		}
		ctx.module = module
		switch module.ID {
		case "flint.mcp-dev":
			if err := compileDeveloperAfter(ctx); err != nil {
				return err
			}
		case accessModuleID:
			if err := compileAccessAfter(ctx); err != nil {
				return err
			}
		case independentAuthModuleID:
			if err := compileIndependentAfter(ctx); err != nil {
				return err
			}
		case "flint.inbox":
			if err := compileInboxAfter(ctx); err != nil {
				return err
			}
		}
		if hook := panelweb.ModuleAfterCompile(module); hook != nil {
			if err := hook(ctx); err != nil {
				return err
			}
		}
	}
	return nil
}

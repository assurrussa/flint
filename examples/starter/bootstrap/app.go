// Package bootstrap assembles the example Laravel Go application.
package bootstrap

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"go.laravel.com/workflow"

	"github.com/assurrussa/flint"
	flintaccess "github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/examples/starter/database/migrations"
	"github.com/assurrussa/flint/examples/starter/database/seeders"
	"github.com/assurrussa/flint/examples/starter/handlers/sessions"
	starterlang "github.com/assurrussa/flint/examples/starter/lang"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/examples/starter/policies"
	"github.com/assurrussa/flint/examples/starter/resources"
	"github.com/assurrussa/flint/inbox"
	"github.com/assurrussa/flint/monitor"
	"github.com/assurrussa/flint/operations"
	flintprofile "github.com/assurrussa/flint/profile"
	"github.com/assurrussa/flint/realtime"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
	"github.com/assurrussa/flint/telemetry"
)

// DefaultClientFS optionally supplies embedded client assets (for example
// github.com/assurrussa/flint-assets/{react,vue}) when FLINT_CLIENT_DIR is unset.
var DefaultClientFS func(flint.Client) fs.FS

const (
	databaseDriver        = "database"
	disabledMode          = "off"
	automaticMode         = "auto"
	localEnvironment      = "local"
	starterRevisionColumn = "revision"
	neutralBadgeTone      = "neutral"
)

func independentAuth(env *config.Env) bool {
	if _, configured := env.Lookup("FLINT_INDEPENDENT_AUTH"); !configured {
		return true
	}
	return env.Bool("FLINT_INDEPENDENT_AUTH", false)
}

// Options builds the same application for local use and for integration tests.
func Options(env *config.Env) laravel.Options {
	return OptionsWithDemoVideo(env, DemoVideo{})
}

// OptionsWithDemoVideo installs the example's authenticated TUS modules.
func OptionsWithDemoVideo(env *config.Env, video DemoVideo, queueSnapshots ...monitor.QueueSnapshotSource) laravel.Options {
	options, _ := Build(env, video, queueSnapshots...)
	return options
}

// Build returns the application options and the panel whose runtime the HTTP process owns.
func Build(env *config.Env, video DemoVideo, queueSnapshots ...monitor.QueueSnapshotSource) (laravel.Options, *flint.Panel) {
	return BuildWithExtras(env, video, nil, queueSnapshots...)
}

// BuildWithExtras installs optional integrations owned by the executable.
func BuildWithExtras(env *config.Env, video DemoVideo, extras []flint.Module,
	queueSnapshots ...monitor.QueueSnapshotSource,
) (laravel.Options, *flint.Panel) {
	return build(env, video, func(modules []flint.Module) []flint.Module {
		return append(modules, extras...)
	}, queueSnapshots...)
}

// BuildWithModules lets a host compose the starter modules before the panel
// is created, so the registered package and its routes share the same panel.
func BuildWithModules(env *config.Env, compose func([]flint.Module) []flint.Module) (laravel.Options, *flint.Panel) {
	if compose == nil {
		return Build(env, DemoVideo{})
	}
	return build(env, DemoVideo{}, compose)
}

func configureClient(env *config.Env, panel *flint.Config) {
	if name := env.String("FLINT_CLIENT", ""); name != "" {
		panel.Client = flint.Client(name)
	}
	if directory := env.String("FLINT_CLIENT_DIR", ""); directory != "" {
		panel.ClientFS = os.DirFS(directory)
	} else if DefaultClientFS != nil {
		panel.ClientFS = DefaultClientFS(panel.Client)
	}
}

func build(
	raw *config.Env, video DemoVideo, compose func([]flint.Module) []flint.Module, queueSnapshots ...monitor.QueueSnapshotSource,
) (laravel.Options, *flint.Panel) {
	env := applyExampleDefaults(raw)
	independent := independentAuth(env)
	panel := flint.Config{BasePath: env.String("FLINT_BASE_PATH", "")}
	site, signIn, signOut := "/", "/login", "/logout"
	if panel.BasePath == "/" {
		site, signIn, signOut = "/site", "/site/login", "/site/logout"
	}
	panel.HomeURL = site
	var (
		adminErr       error
		independentCfg adminauth.Config
		accessCfg      *flintaccess.Config
		pilot          *categoryLivePilot
	)
	if independent {
		independentCfg, accessCfg, adminErr = configureIndependentAuth(env)
		independentCfg.Invitations = starterInvitations(env, independent, accessCfg != nil, independentCfg)
	}
	if video.Live && independent && accessCfg != nil {
		configureUploadLiveAccess(accessCfg)
	}
	if env.Bool("FLINT_REALTIME", false) && !independent {
		pilot = new(categoryLivePilot)
		accessCfg = categoryLiveAccess()
		accessCfg.Headless = true
	}
	configureClient(env, &panel)

	profileMigrations := configureProfileEditor(env, independent, &independentCfg)
	surfaces := demoResources(env, independent, accessCfg != nil)
	demoMessages := surfaces.messages
	auditModules, auditMigrations := catalogueHistory(env, &panel, accessCfg, surfaces.editableProducts)
	var modules []flint.Module
	if independent {
		modules = independentModules(env, independentCfg, accessCfg, surfaces)
	} else {
		panel.LoginURL = signIn
		if pilot == nil {
			panel.Authorize = policies.PanelPrincipal
		}
		if env.Bool("FLINT_DIAGNOSTICS", false) {
			panel.DiagnoseError = diagnoseStarterError
		}
		modules = hostModules(env, accessCfg, pilot, signOut)
	}
	modules = append(modules, auditModules...)
	monitor, monitorErr := starterMonitor(env)
	modules, photoUploads := independentDemoCatalog(env, &panel, modules, video, surfaces, monitor.Imports())
	modules, clients := appendEditorExamples(modules, surfaces.posts, independent, accessCfg != nil, env)
	modules = appendDemoAssistant(raw, modules, surfaces.editableProducts && panel.Journal != nil, surfaces.posts)
	modules, backgroundErr := backgroundModules(env, surfaces.editableProducts, modules)
	modules = append(modules, demoNavigation(independent))
	modules = append(modules, workspaceModules(env, independent, surfaces)...)
	modules = applyTestSidebar(env, modules)

	modules, monitorDemo := monitoringModules(env, independent, accessCfg != nil, modules, queueSnapshots)
	if pilot != nil {
		modules = append(modules, flint.Module{ID: "starter.category-realtime", ServerRuntime: pilot.gateway.serverRuntime})
	}
	// The implicit local app default must not enable inspection without an explicit APP_ENV.
	modules, inspectorErr := developerModules(raw, &panel, accessCfg != nil, modules)
	appPanel := flint.New(panel, compose(modules)...)
	options := laravel.Options{
		Env:      env,
		Packages: []laravel.Package{appPanel},
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			webRoutes(route, env.String("FLINT_TABLE_PREFIX", ""), appPanel, site, signIn, signOut)
		}, Bare: func(route *routing.Router, _ *config.Config) {
			route.Get("/healthz", func(r *web.Request) *web.Response {
				return starterReadiness(r, appPanel).WithHeader("Cache-Control", "no-store")
			})
		}},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			middleware(m, appPanel, demoMessages)
			configureTrustedProxies(m, env.String("TRUSTED_PROXIES", ""))
		},
		Views:        resources.Views(),
		Translations: starterlang.Files,
		Migrations:   append(slices.Clone(migrations.All), auditMigrations...),
		Seeders:      seeders.All,
		Drivers:      []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver},
		Register: func(registrar *laravel.Registrar) error {
			if err := errors.Join(adminErr, backgroundErr, monitorErr, inspectorErr); err != nil {
				return err
			}
			disks := registrar.Config().Filesystems
			if err := validateDemoMedia(photoUploads, demoMessages, video, disks); err != nil {
				return err
			}
			root := env.String("APP_BASE_PATH", ".")
			registrar.Assets("starter", os.DirFS(filepath.Join(root, "web", "dist")))
			registrar.Bare(func(router *routing.Router, _ *config.Config) {
				router.Handle("GET /favicon.ico", http.HandlerFunc(resources.Favicon))
			})

			return nil
		},
	}
	options.Migrations = append(options.Migrations, profileMigrations...)
	options.Migrations = append(options.Migrations, venueMigrations(env, surfaces.editableProducts)...)
	if clients {
		options.Migrations = append(options.Migrations, migrations.DemoClients()...)
		options.Seeders = append(slices.Clone(options.Seeders), seeders.DemoClients)
	}
	if !independent && env.Bool("FLINT_DEMO_ADMIN_PROFILES", false) {
		options.Migrations = append(slices.Clone(options.Migrations), migrations.AdminProfile())
		options.Seeders = append(slices.Clone(options.Seeders), seeders.AdminProfile)
	}
	if demoMessages {
		options.Migrations = append(slices.Clone(options.Migrations),
			migrations.DemoMessage(), migrations.DemoMessageSeedKey(), migrations.DemoMessageVideo(),
			migrations.DemoMessageAttachments(), migrations.DemoMessageTrash(), migrations.DemoMessageHTMLAnnotation(),
			migrations.WidenDemoMessageHTMLAnnotation(),
		)
		options.Seeders = append(slices.Clone(options.Seeders), seeders.DemoMessage)
	}
	if monitorDemo {
		options.Seeders = append(slices.Clone(options.Seeders), seeders.Monitoring)
		options.Jobs = append(options.Jobs, seeders.MonitorJob{})
	}
	if independentCfg.Invitations || env.String("QUEUE_CONNECTION", "") == databaseDriver {
		options.Migrations = append(slices.Clone(options.Migrations),
			db.Migration{Name: "2026_12_06_100001_create_queue_tables", Run: queue.CreateTables},
		)
	}
	if independentCfg.Invitations || env.String("WORKFLOW_STORE", "") == databaseDriver {
		options.Migrations = append(slices.Clone(options.Migrations),
			db.Migration{Name: "2026_12_06_100002_create_workflow_tables", Run: workflow.CreateTables},
		)
	}
	if pilot != nil {
		wireCategoryPilot(&options, pilot, appPanel)
	}
	panel.Inspector.Install(&options)
	monitor.Install(&options)
	installExporter(&options, env, monitor)
	return options, appPanel
}

func wireCategoryPilot(options *laravel.Options, pilot *categoryLivePilot, panel *flint.Panel) {
	pilot.panel = panel
	register := options.Register
	options.Register = func(registrar *laravel.Registrar) error {
		if registrar.Config().Session.Driver != databaseDriver {
			return errors.New("flint starter realtime requires SESSION_DRIVER=database")
		}
		return register(registrar)
	}
	pilot.gateway.Wire(options, realtime.Config{
		Panel: panel, Autonomous: true, MaxRevocationDelay: categoryAccessWindow,
		Identity: liveIdentity, ReadSession: readLiveSession, Channel: liveChannel,
	}, "category.{id}", false)
	bare := options.Routes.Bare
	options.Routes.Bare = func(route *routing.Router, cfg *config.Config) {
		bare(route, cfg)
		pilot.bareRoutes(route)
	}
	baseWeb := options.Routes.Web
	options.Routes.Web = func(route *routing.Router, cfg *config.Config) {
		baseWeb(route, cfg)
		pilot.webRoutes(route)
	}
}

func developerModules(
	env *config.Env, panel *flint.Config, access bool, modules []flint.Module,
) ([]flint.Module, error) {
	if env.Bool("FLINT_MODEL_FIELDS", false) && access {
		modules = append(modules, monitor.ModelFields(func(r *web.Request, _ string) bool {
			return flint.Can(r, monitor.ModelFieldsView)
		}))
	}
	return starterInspector(env, panel, access, modules)
}

func applyTestSidebar(env *config.Env, modules []flint.Module) []flint.Module {
	if env.Bool("FLINT_TEST_CUSTOM_SIDEBAR", false) {
		modules = slices.DeleteFunc(modules, func(m flint.Module) bool { return m.ID == "flint.sidebar" })
		const customSidebarID = "starter.sidebar"
		modules = append(modules, flint.Module{
			ID:    customSidebarID,
			Slots: []flint.Slot{{ID: customSidebarID, Position: flint.SlotSidebar, Order: 10}},
			Share: func(_ *web.Request, state *flint.PanelState) error {
				state.SlotProps[customSidebarID] = inertia.Props{"label": "Consumer navigation"}

				return nil
			},
		})
	}
	return modules
}

func appendDemoAssistant(env *config.Env, modules []flint.Module, products, personal bool) []flint.Module {
	if (products || personal) && env.String("APP_ENV", "") == localEnvironment && env.Bool("FLINT_DEMO_AI", false) {
		return append(modules, demoAssistant(products, personal))
	}
	return modules
}

func backgroundModules(env *config.Env, editable bool, modules []flint.Module) ([]flint.Module, error) {
	background, err := starterOperations(env, editable)
	if !background {
		return modules, err
	}
	return append(modules, operations.Module(operations.Config{
		Connection: databaseDriver, Disk: "local", Retention: 24 * time.Hour,
	})), nil
}

func workspaceModules(env *config.Env, independent bool, surfaces demoResourceAvailability) []flint.Module {
	var modules []flint.Module
	if env.Bool("FLINT_NOTIFICATION_CENTER", true) {
		modules = append(modules, inbox.Module())
	}
	if env.Bool("FLINT_WORKSPACE", true) {
		withGallery := env.Bool("FLINT_DEMO_GALLERY", env.String("FLINT_CLIENT_DIR", "") == "")
		modules = append(modules, demoWorkspace(env, independent, surfaces, withGallery)...)
		if withGallery {
			modules = append(modules, demoGallery())
		}
	}
	return modules
}

func independentModules(
	env *config.Env, independentCfg adminauth.Config, accessCfg *flintaccess.Config, surfaces demoResourceAvailability,
) []flint.Module {
	var locale flint.LocaleOptions
	if surfaces.posts {
		locale.Messages = map[string]map[string]string{"ru": postRussian}
	}
	modules := append(flint.StandardModules(), adminauth.Module(independentCfg), flint.Locale(locale), flint.PersonalTheme(),
		flint.ProjectAppearance(nil), flint.Version(), flint.Settings())
	if accessCfg != nil {
		cfg := *accessCfg
		cfg.Administrators = env.Bool("FLINT_ACCESS_DIRECTORY", true)
		modules = append(modules, flintaccess.Module(cfg))
		if env.Bool("FLINT_ROLE_PREVIEW", true) {
			modules = append(modules, flint.RolePreview())
		}
	}
	return modules
}

func hostModules(env *config.Env, accessCfg *flintaccess.Config, pilot *categoryLivePilot, signOut string) []flint.Module {
	registrations := []flint.Registration{categoryResource(
		env.Bool("FLINT_CUSTOM_FIELD", false), env.Bool("FLINT_TEST_AUDIT_FAILURE", false), pilot,
	)}
	if env.Bool("FLINT_DEMO_CATALOG", true) {
		registrations = append(registrations, demoCatalog(false, false, false, false, false, telemetry.ImportObserver{}, "")...)
	}
	if env.Bool("FLINT_DEMO_ADMIN_PROFILES", false) {
		registrations = append(registrations, adminProfileResource())
	}
	if env.Bool("FLINT_TEST_EXTRA_RESOURCE", false) {
		registrations = append(registrations, archiveResource())
	}
	profile := flintprofile.Options{Identity: profileIdentity, LogoutURL: signOut}
	if env.Bool(profileEditorOption, false) {
		profile.Identity = editableHostIdentity
		profile.Editor = demoProfileEditor(false)
	}
	modules := append(flint.StandardModules(),
		flint.Module{ID: "starter.host-resources", Resources: registrations},
		flint.ProjectAppearance(policies.AppearancePrincipal),
		flint.Locale(), flint.PersonalTheme(), flintprofile.Module(profile), flint.Version(), flint.Settings(),
	)
	if accessCfg != nil {
		modules = append(modules, flintaccess.Module(*accessCfg))
	}
	return modules
}

var errExampleAudit = errors.New("example audit participant rejected the transaction")

func diagnoseStarterError(r *web.Request, failure flint.Failure) (flint.Diagnostic, error) {
	// The example project owner also holds its diagnostics permission.
	if err := policies.ProjectAppearance(r); err != nil {
		return flint.Diagnostic{}, err
	}
	switch {
	case errors.Is(failure.Err, errExampleAudit):
		return flint.Diagnostic{
			Code: "category_audit_rejected", Reason: "The category audit rejected the transaction.",
		}, nil
	case errors.Is(failure.Err, context.DeadlineExceeded):
		return flint.Diagnostic{
			Code: "deadline_exceeded", Reason: "A server operation exceeded its deadline.",
		}, nil
	default:
		return flint.Diagnostic{}, nil
	}
}

func applyExampleDefaults(env *config.Env) *config.Env {
	working, _ := os.Getwd()
	defaults := map[string]string{
		"APP_BASE_PATH":    working,
		"APP_NAME":         "Flint example",
		"APP_ENV":          localEnvironment,
		"DATABASE_URL":     starterDatabaseURL(env),
		"SESSION_DRIVER":   databaseDriver,
		"LOG_LEVEL":        "warn",
		"QUEUE_CONNECTION": "sync",
	}
	// Only an explicit development environment opts into local diagnostics.
	if starterDevelopment(env) {
		defaults["FLINT_TELEMETRY"] = "extended"
	}
	// Screens observe the configured drivers. Hiding a monitor must never
	// change execution, migration registration or invitation availability.
	if independentAuth(env) && env.Bool("FLINT_ACCESS", true) {
		defaults["QUEUE_CONNECTION"] = databaseDriver
		defaults["WORKFLOW_STORE"] = databaseDriver
	}
	for key := range defaults {
		if _, ok := env.Lookup(key); ok {
			delete(defaults, key)
		}
	}

	return env.With(defaults)
}

func middleware(m *laravel.Middleware, panel *flint.Panel, demoMessages bool) {
	if demoMessages {
		m.Global.Append(legacyAttachmentLink(panel.URL("/" + demoAttachmentKey + "/create")))
	}
	m.Web.Append(auth.Session[models.User]{}, inertia.Middleware{
		RootView: "app",
		Version:  func(_ *web.Request) string { return "starter:host-react" },
	})
}

func webRoutes(route *routing.Router, prefix string, panel *flint.Panel, site, signIn, signOut string) {
	route.Get(site, func(r *web.Request) *web.Response {
		return inertia.Render("Host/Home", inertia.Props{
			"signedIn": auth.User[models.User](r) != nil, "panelURL": panel.URL("/"), "signInURL": signIn,
		})
	}).Name("home")
	route.Get(signIn, sessions.Create(prefix, signIn, panel.URL("/"))).Name("login")
	route.Post(signIn, func(r *web.Request) *web.Response { return sessions.Store(r, site) })
	route.Post(signOut, func(r *web.Request) *web.Response { return sessions.Destroy(r, signIn) })
}

func profileIdentity(r *web.Request) (flintprofile.Identity, error) {
	user := auth.User[models.User](r)
	if user == nil {
		return flintprofile.Identity{}, auth.ErrUnauthenticated
	}
	name, role := "Editor", "Editor"
	if user.Email == seeders.DemoEmail {
		name, role = "Demo", "Administrator"
	}

	return flintprofile.Identity{Name: name, Email: user.Email, Role: role}, nil
}

func categoryResource(customField, failAudit bool, pilot *categoryLivePilot) flint.Registration {
	const protected, unprotected = "true", "false"
	descriptionOptions := []fields.Option{fields.Editable(), fields.Labels(map[string]string{"ru": "Описание"})}
	if customField {
		descriptionOptions = append(descriptionOptions, fields.Component("demo.description"))
	} else {
		descriptionOptions = append(descriptionOptions, fields.Placeholder("Describe the category briefly"),
			fields.MaxLength(300, fields.SoftLimit), fields.Counter())
	}

	return flint.Model(flint.Resource[models.Category]{
		Key:    "categories",
		Title:  "Categories",
		Titles: map[string]string{"ru": "Категории"},
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Column("display_name"), fields.Editable(), fields.Required(), fields.Sortable(),
				fields.MaxLength(255, fields.StrictLimit), fields.Placeholder("Enter a category name"),
				fields.Tooltip("Shown in the catalog"), fields.Labels(map[string]string{"ru": "Название"})),
			fields.Boolean("locked", "Deletion protection", fields.Filterable(),
				fields.Labels(map[string]string{"ru": "Защита от удаления"}),
				fields.Badges(map[string]resource.Badge{
					protected:   {Label: "On", Labels: map[string]string{"ru": "Включена"}, Tone: "info"},
					unprotected: {Label: "Off", Labels: map[string]string{"ru": "Выключена"}, Tone: neutralBadgeTone},
				})),
			fields.Textarea("description", "Description", descriptionOptions...),
			fields.Boolean("enabled", "Enabled", fields.Editable(), fields.Initial(true),
				fields.Labels(map[string]string{"ru": "Активна"}),
				fields.ToggleFilter("active", "Only active", map[string]string{"ru": "Только активные"})),
		},
		Presentation: resource.Presentation{
			Grid: &resource.GridPresentation{
				FilterLinks: &resource.GridFilterLinks{
					Key: "locked", Values: []string{protected, unprotected},
					Labels: map[string]map[string]string{
						protected:   {"en": "Protected", "ru": "С защитой"},
						unprotected: {"en": "Unprotected", "ru": "Без защиты"},
					},
				},
			},
		},
		Concurrency: flint.Concurrency{RevisionColumn: starterRevisionColumn},

		Scope:      policies.CategoryScope,
		Authorize:  policies.Category,
		Filters:    []crud.Option[models.Category]{crud.WithFilters(crud.Exact[models.Category]("name"))},
		AfterWrite: categoryAudit(failAudit, pilot),
	},
	)
}

func archiveResource() flint.Registration {
	return flint.Model(flint.Resource[models.Category]{
		Key:   "archived-categories",
		Title: "Archived categories",
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Column("display_name")),
		},

		Scope: func(ctx context.Context, query *model.Builder[models.Category]) *model.Builder[models.Category] {
			return policies.CategoryScope(ctx, query).OrWhere("team_id", "=", 0)
		},
		Authorize: policies.Category,
		Filters: []crud.Option[models.Category]{
			crud.WithFilters(crud.Scope("enabled", "Enabled", func(
				query *model.Builder[models.Category], enabled bool,
			) *model.Builder[models.Category] {
				return query.WhereEq("enabled", enabled).OrWhere("display_name", "=", "Other team")
			}), crud.Scope("revision", "Revision", func(
				query *model.Builder[models.Category], revision int64,
			) *model.Builder[models.Category] {
				return query.WhereEq("revision", revision)
			})),
		},
	},
	)
}

func categoryAudit(failAudit bool, pilot *categoryLivePilot) func(context.Context, resource.Operation, models.Category) error {
	return func(ctx context.Context, operation resource.Operation, category models.Category) error {
		change := models.CategoryChange{CategoryID: category.ID, Operation: string(operation)}
		if err := model.Create(ctx, &change); err != nil {
			return err
		}
		if failAudit && category.Name == "Rollback example" {
			return errExampleAudit
		}
		if pilot != nil && operation == resource.Update {
			return db.AfterCommit(ctx, func(ctx context.Context) error {
				// A closed edit request does not cancel notification of a committed write.
				publishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
				defer cancel()
				if err := pilot.publish(publishCtx, category.ID); err != nil {
					slog.WarnContext(ctx, "could not notify live category viewers", "category_id", category.ID, "error", err)
				}
				return nil
			})
		}

		return nil
	}
}

func appendEditorExamples(modules []flint.Module, posts, independent, access bool, env *config.Env) ([]flint.Module, bool) {
	clients := independent && access && env.Bool("FLINT_DEMO_CLIENTS", true)
	if clients {
		modules = append(modules, demoClients())
	}
	if posts {
		modules = append(modules, Posts())
	}
	return modules, clients
}

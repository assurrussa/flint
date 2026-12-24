package e2etest_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/dashboard"
	"github.com/assurrussa/flint/inbox"
	"github.com/assurrussa/flint/resource"
)

func testClientWithSlots(t *testing.T, extraSlots ...string) fs.FS {
	t.Helper()
	base := []string{
		"flint.breadcrumbs", "flint.inbox", "flint.operations", "flint.search",
		"flint.sidebar", "flint.theme", "flint.locale", "flint.profile",
		"flint.settings.appearance", "flint.settings.locale", "flint.settings.theme",
	}
	slots := make([]string, 0, len(base)+len(extraSlots))
	slots = append(slots, base...)
	slots = append(slots, extraSlots...)
	encodedSlots, err := json.Marshal(slots)
	if err != nil {
		t.Fatalf("marshal slots: %v", err)
	}
	manifest := `{"client":"react","contract":9,"components":[],` +
		`"pages":["Flint/Root","Flint/Error","Flint/Dashboard","Flint/Resources/Index","Flint/Resources/Form",` +
		`"Flint/Notifications","Flint/Operations","Host/Report"],` +
		`"slots":` + string(encodedSlots) + `}`
	return fstest.MapFS{
		"app.js":              {Data: []byte("// stub\n")},
		"style.css":           {Data: []byte("/* stub */\n")},
		"flint-manifest.json": {Data: []byte(manifest)},
	}
}

func TestGranularSlotsFilteringTargetAuthAndNoPropLeak(t *testing.T) {
	t.Parallel()
	type bannerPayload struct {
		Message string `json:"message"`
	}
	var allowAuthSlot bool

	cfg := panelConfig()
	cfg.ClientFS = testClientWithSlots(t,
		"ext.dash.before",
		"ext.dash.after",
		"ext.items.before",
		"ext.items.actions",
		"ext.items.detail",
		"ext.items.aside",
		"ext.other.before",
		"ext.denied.slot",
	)

	slotMod := flint.Module{
		ID: "ext.slots",
		Slots: []flint.Slot{
			{ID: "ext.dash.before", Position: flint.SlotDashboardBefore, Order: 10},
			{ID: "ext.dash.after", Position: flint.SlotDashboardAfter, Order: 10},
			{ID: "ext.items.before", Position: flint.SlotResourceIndexBefore, Target: "items", Order: 10},
			{ID: "ext.items.actions", Position: flint.SlotResourceHeaderActions, Target: "items", Order: 10},
			{ID: "ext.items.detail", Position: flint.SlotResourceDetail, Target: "items", Order: 10},
			{ID: "ext.items.aside", Position: flint.SlotResourceFormAside, Target: "items", Order: 10},
			{ID: "ext.other.before", Position: flint.SlotResourceIndexBefore, Target: "other-resource", Order: 10},
			{
				ID:       "ext.denied.slot",
				Position: flint.SlotResourceIndexAfter,
				Target:   "items",
				Order:    10,
				Authorize: func(*web.Request) error {
					if !allowAuthSlot {
						return resource.ErrForbidden
					}
					return nil
				},
			},
		},
		Share: func(r *web.Request, state *flint.PanelState) error {
			if err := flint.ShareSlot("ext.dash.before", func(*web.Request) (bannerPayload, error) {
				return bannerPayload{Message: "Dashboard notice"}, nil
			})(r, state); err != nil {
				return err
			}
			if err := flint.ShareSlot("ext.items.before", func(*web.Request) (bannerPayload, error) {
				return bannerPayload{Message: "Items notice"}, nil
			})(r, state); err != nil {
				return err
			}
			// Populate SlotProps for slots that should be pruned on non-matching/unauthorized requests.
			state.SlotProps["ext.other.before"] = bannerPayload{Message: "Other secret"}
			state.SlotProps["ext.denied.slot"] = bannerPayload{Message: "Denied secret"}
			return nil
		},
	}

	base := baseExtendRegistration(nil, nil)
	panel := flint.New(cfg, flint.Dashboard(), flint.CRUD(base), slotMod)
	client := newExtendTestApp(t, panel)

	// Dashboard gets dashboard.* slots + ext.dash.before SlotProps, NOT resource slots or pruned SlotProps.
	dash := client.Get("/admin").AssertOK().AssertInertia("Flint/Dashboard").
		AssertSee(`"ext.dash.before"`).
		AssertSee(`"ext.dash.after"`).
		AssertSee(`"Dashboard notice"`).
		AssertDontSee(`"ext.items.before"`).
		AssertDontSee(`"Items notice"`).
		AssertDontSee(`"Other secret"`).
		AssertDontSee(`"Denied secret"`)
	_ = dash

	// Items index gets items resource.* slots (except denied slot) and prunes dashboard/other/denied SlotProps!
	client.Get("/admin/items").AssertOK().AssertInertia("Flint/Resources/Index").
		AssertSee(`"ext.items.before"`).
		AssertSee(`"ext.items.actions"`).
		AssertSee(`"ext.items.detail"`).
		AssertSee(`"Items notice"`).
		AssertDontSee(`"ext.dash.before"`).
		AssertDontSee(`"Dashboard notice"`).
		AssertDontSee(`"ext.other.before"`).
		AssertDontSee(`"Other secret"`).
		AssertDontSee(`"ext.denied.slot"`).
		AssertDontSee(`"Denied secret"`)

	// Items create form gets resource.form.aside (since destination is flint.resource.items.create).
	client.Get("/admin/items/create").AssertOK().AssertInertia("Flint/Resources/Form").
		AssertSee(`"ext.items.aside"`).
		AssertDontSee(`"ext.other.before"`)

	// When Authorize passes, ext.denied.slot and its SlotProps appear.
	allowAuthSlot = true
	client.Get("/admin/items").AssertOK().
		AssertSee(`"ext.denied.slot"`).
		AssertSee(`"Denied secret"`)
}

func TestHeaderSlotsOperationsAndNotificationsOrder(t *testing.T) {
	t.Parallel()
	cfg := panelConfig()
	cfg.ClientFS = testClientWithSlots(t)

	panel := flint.New(cfg, flint.Dashboard(), flint.Search(), inbox.Module())
	client := laraveltest.New(t, laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV":        "testing",
			"APP_KEY":        crypt.GenerateKey(crypt.AES256CBC),
			"DATABASE_URL":   "sqlite:" + t.TempDir() + "/inbox.sqlite",
			"SESSION_DRIVER": "memory",
		}),
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{panel},
	})
	client.Command("migrate --force").AssertSuccessful()

	page := client.Get("/admin").AssertOK().AssertInertia("Flint/Dashboard")
	slotsProp := page.Prop[map[string]any]("slots")
	headerRaw, _ := slotsProp["header"].([]any)
	var ids []string
	for _, entry := range headerRaw {
		if m, ok := entry.(map[string]any); ok {
			if id, ok := m["id"].(string); ok {
				ids = append(ids, id)
			}
		}
	}
	want := []string{"flint.search", "flint.inbox"}
	if !slices.Equal(ids, want) {
		t.Fatalf("header slots = %#v, want %#v", ids, want)
	}
}

func TestCustomWidgetAndGenericHelpersAndSlotPermission(t *testing.T) {
	t.Parallel()
	type funnelData struct {
		Stages []string `json:"stages"`
		Rate   int      `json:"rate"`
	}
	type reportData struct {
		Total int `json:"total"`
	}

	who := func(subject string) flint.Principal { return flint.Principal{Namespace: "staff", Subject: subject} }
	owner, viewer := who("owner"), who("viewer")

	cfg := panelConfig()
	cfg.ClientFS = testClientWithSlots(t, "sales.funnel", "sales.restricted.slot")
	cfg.ResolvePrincipal = func(r *web.Request) (flint.Principal, bool, error) {
		subject := r.Header.Get("X-Test-Subject")
		return who(subject), subject != "", nil
	}
	accessCfg := access.Config{
		Headless:        true,
		RefreshInterval: time.Hour,
		Source: &accessFixtureSource{snapshot: access.Snapshot{
			Generation: 1,
			Members:    []flint.Principal{owner, viewer},
			Superusers: []flint.Principal{owner},
			Roles: []access.Role{
				{ID: "viewer", Name: "Viewer", Permissions: []string{"sales.read"}},
			},
			Assignments: []access.Assignment{
				{Principal: viewer, RoleID: "viewer"},
			},
		}},
	}

	funnelWidget := dashboard.Custom[funnelData]("sales-funnel", "Sales funnel", "sales.funnel").
		Span(6).
		Permission("sales.read").
		Load(func(*web.Request) (funnelData, error) {
			return funnelData{Stages: []string{"lead", "won"}, Rate: 35}, nil
		})
	failingWidget := dashboard.Custom[funnelData]("broken-funnel", "Broken", "sales.funnel").
		Span(6).
		Load(func(*web.Request) (funnelData, error) {
			return funnelData{}, errors.New("backend timeout")
		})
	hiddenWidget := dashboard.Custom[funnelData]("hidden-funnel", "Hidden", "sales.funnel").
		Span(6).
		Load(func(*web.Request) (funnelData, error) {
			return funnelData{}, resource.ErrForbidden
		})

	salesMod := flint.Module{
		ID:      "ext.sales",
		Widgets: []dashboard.Widget{funnelWidget, failingWidget, hiddenWidget},
		Slots: []flint.Slot{
			{ID: "sales.restricted.slot", Position: flint.SlotDashboardAfter, Permission: "sales.admin"},
		},
	}

	pageMod := flint.PageWith(flint.PageOptions{
		ID:         "ext.report",
		Path:       "/sales-report",
		Title:      "Sales Report",
		Component:  "Host/Report",
		Permission: "sales.read",
	}, func(*web.Request) (reportData, error) {
		return reportData{Total: 128}, nil
	})

	panel := flint.New(cfg, flint.Dashboard(), access.Module(accessCfg), salesMod, pageMod)
	client := laraveltest.New(t, laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
		}),
		Packages: []laravel.Package{panel},
	})
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatalf("StartAccess: %v", err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)

	// Viewer sees custom funnel widget with typed data and failed widget fallback,
	// does NOT see hiddenWidget (ErrForbidden) or sales.restricted.slot (needs sales.admin).
	viewerClient := client.WithHeader("X-Test-Subject", "viewer")
	viewerClient.Get("/admin").AssertOK().AssertInertia("Flint/Dashboard").
		AssertSee(`"kind":"custom"`).
		AssertSee(`"component":"sales.funnel"`).
		AssertSee(`"rate":35`).
		AssertSee(`"key":"broken-funnel"`).
		AssertSee(`"failed":true`).
		AssertDontSee(`"key":"hidden-funnel"`).
		AssertDontSee(`"sales.restricted.slot"`)

	// Owner sees sales.restricted.slot too.
	client.WithHeader("X-Test-Subject", "owner").Get("/admin").AssertOK().
		AssertSee(`"sales.restricted.slot"`)

	// PageWith[reportData] delivers typed data prop directly.
	viewerClient.Get("/admin/sales-report").AssertOK().AssertInertia("Host/Report").
		AssertProp("data.total", float64(128))
}

func TestGranularSlotAndCustomWidgetStartupValidation(t *testing.T) {
	t.Parallel()
	// Missing custom widget component in client manifest fails startup.
	w := dashboard.Custom[map[string]int]("missing-comp", "Missing", "unregistered.widget").
		Span(6).Load(func(*web.Request) (map[string]int, error) { return map[string]int{}, nil })
	assertStartupError(t, flint.New(
		panelConfig(),
		flint.Dashboard(),
		flint.Module{ID: "ext.badwidget", Widgets: []dashboard.Widget{w}},
	), `requires custom widget component "unregistered.widget"`)

	// Dashboard slot with Target fails startup.
	assertStartupError(t, flint.New(
		panelConfig(),
		flint.Module{
			ID:    "ext.badslot",
			Slots: []flint.Slot{{ID: "host.first", Position: flint.SlotDashboardBefore, Target: "items"}},
		},
	), "does not accept target")

	// Slot.Permission without AccessConfig fails closed at startup.
	assertStartupError(t, flint.New(
		panelConfig(),
		flint.Module{
			ID:    "ext.slotperm",
			Slots: []flint.Slot{{ID: "host.first", Position: flint.SlotHeader, Permission: "sales.read"}},
		},
	), `slot permission "sales.read" requires AccessConfig`)
}

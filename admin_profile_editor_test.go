package flint_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

const (
	profileEditorPath = "/admin/settings/profile"
	profileExtraKey   = "patronymic"
	profileFirstValue = "profileForm.fields.0.value"
	profileExtraValue = "profileForm.fields.1.value"
)

func profileEditorFixture() *flint.ProfileEditor {
	return &flint.ProfileEditor{
		Fields: []flint.ProfileField{{Key: profileExtraKey, Label: "Patronymic", Labels: map[string]string{"ru": "Отчество"}}},
		Load: func(ctx context.Context, p flint.Principal) (map[string]string, error) {
			value, err := db.SelectOne[string](ctx, "SELECT extra FROM profile_extras WHERE account = ?", p.Subject)
			if db.IsNotFound(err) {
				return nil, nil
			}
			return map[string]string{profileExtraKey: value}, err
		},
		Validate: func(_ context.Context, _ flint.Principal, values map[string]string) (map[string]string, error) {
			if raw, ok := values[profileExtraKey]; ok {
				values[profileExtraKey] = strings.TrimSpace(raw)
				if raw == "bad" {
					return map[string]string{profileExtraKey: "Invalid entry."}, nil
				}
				if raw == "extra key" {
					values["id"] = "2"
				}
			}
			return map[string]string{}, nil
		},
		Save: func(ctx context.Context, p flint.Principal, values map[string]string) (bool, error) {
			if p.Namespace != "flint-admin" || !db.InTransaction(ctx) || len(values) != 1 {
				return false, errors.New("expected the independent profile transaction")
			}
			value := values[profileExtraKey]
			err := db.Table("profile_extras").UpdateOrInsert(ctx, db.Values{"account": p.Subject}, db.Values{"extra": value})
			if err == nil && value == "rollback" {
				return false, errors.New("failure after writing the extension")
			}
			return true, err
		},
	}
}

func TestIndependentProfileEditor(t *testing.T) {
	for _, backend := range []struct {
		name, variable string
		driver         db.Driver
	}{
		{"sqlite", "", sqlite.Driver},
		{"postgres", "FLINT_TEST_ADMIN_POSTGRES_URL", postgres.Driver},
		{"mysql", "FLINT_TEST_ADMIN_MYSQL_URL", mysql.Driver},
	} {
		t.Run(backend.name, func(t *testing.T) {
			editor := profileEditorFixture()
			panel := flint.NewWithModules(flint.Config{IndependentAuth: true, AdminProfile: editor})
			// The panel owns the form definition after construction.
			editor.Fields[0].Labels["ru"] = "changed"
			editor.Fields[0].Key = "id"
			editor.Load = nil
			options := appearanceAppOptions(t, panel, policyPrefix)
			options.Drivers = []db.Driver{backend.driver}
			if backend.variable != "" {
				dsn := os.Getenv(backend.variable)
				if dsn == "" {
					t.Skip("set " + backend.variable + " to a disposable database")
				}
				options.Env = options.Env.With(map[string]string{"DATABASE_URL": dsn})
			}
			options.Migrations = append(options.Migrations, db.Migration{
				Name: "2026_12_15_100000_test_profile_extras",
				Run: func(ctx context.Context) error {
					_, err := db.Exec(ctx, "CREATE TABLE profile_extras (account VARCHAR(64) PRIMARY KEY, extra VARCHAR(120) NOT NULL)")
					return err
				},
			})
			verifyIndependentProfileEditor(t, startPolicyBrowser(t, options, true))
		})
	}
}

func verifyIndependentProfileEditor(t *testing.T, app *laraveltest.Client) {
	t.Helper()
	client := app.Client.WithoutRedirects()
	cookie := flintWireCookie(t, policyLogin(t, client, recoveryLogin, false).AssertRedirect("/admin"))
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, cookie).AssertOK().AssertPropMissing("profileForm")
	page := sendAdminCookieRequest(t, client, http.MethodGet, profileEditorPath, nil, cookie).AssertOK().
		AssertProp("profileForm.url", profileEditorPath).AssertProp(profileFirstValue, "").
		AssertProp("profileForm.fields.1.labels.ru", "Отчество").AssertProp(profileExtraValue, "")
	token := page.Request.Session().Token()
	save := func(name, extra string, status int) {
		t.Helper()
		form := url.Values{"_token": {token}, "name": {name}, profileExtraKey: {extra}}
		sendAdminCookieRequest(t, client, http.MethodPost, profileEditorPath, form, cookie).AssertStatus(status)
	}
	check := func(name, extra string) {
		t.Helper()
		sendAdminCookieRequest(t, client, http.MethodGet, profileEditorPath, nil, cookie).AssertOK().
			AssertProp(profileFirstValue, name).AssertProp(profileExtraValue, extra)
	}
	save("", "  Ivanovich  ", http.StatusSeeOther)
	check("", "Ivanovich")
	save("Alex", "Petrovich", http.StatusSeeOther)
	check("Alex", "Petrovich")
	save("Rejected", "rollback", http.StatusInternalServerError)
	check("Alex", "Petrovich")
	save("Rejected", "extra key", http.StatusInternalServerError)
	check("Alex", "Petrovich")
	save("", "not saved", http.StatusUnprocessableEntity)
	check("Alex", "Petrovich")
	save("Alex", "", http.StatusSeeOther)
	check("Alex", "")
	save("Alex", "Ivanovich", http.StatusSeeOther)
	sendAdminCookieRequest(t, client, http.MethodPost, profileEditorPath,
		url.Values{"_token": {token}, "name": {"Renamed"}}, cookie).AssertRedirect(profileEditorPath)
	check("Renamed", "Ivanovich")
	sendAdminCookieRequest(t, client, http.MethodPost, profileEditorPath,
		url.Values{"_token": {token}, "id": {"2"}, profileExtraKey: {"forged"}}, cookie).AssertStatus(http.StatusBadRequest)
	sendAdminCookieRequest(t, client, http.MethodPost, profileEditorPath,
		url.Values{"_token": {"invalid"}, profileExtraKey: {"forged"}}, cookie).AssertStatus(419)
	for _, request := range nonNativeProfileClients(client) {
		form := url.Values{"_token": {token}, "name": {"Rejected"}, profileExtraKey: {"unexpected"}}
		sendAdminCookieRequest(t, request, http.MethodPost, profileEditorPath, form, cookie).AssertStatus(http.StatusBadRequest)
	}
	check("Renamed", "Ivanovich")
}

func nonNativeProfileClients(client *webtest.Client) []*webtest.Client {
	return []*webtest.Client{
		client.WithHeader("Accept", "application/json"),
		client.WithHeader("Accept", "application/json, text/html;q=0.9"),
		client.WithHeader("Accept", "text/plain"),
		client.WithHeader("X-Requested-With", "XMLHttpRequest"),
		client.WithHeader("X-Flint-Form", "1"),
		client.WithHeader("X-Inertia", "true"),
		client.WithHeader("X-Inertia", "true").WithHeader("X-Flint-Form", "1"),
	}
}

func profileTestIdentity(*web.Request) (flint.ProfileIdentity, error) {
	return flint.ProfileIdentity{Name: "Profile owner"}, nil
}

func TestHostProfileEditor(t *testing.T) {
	const path = "/office/settings/profile"
	user := flint.Principal{Namespace: "staff", Subject: "42"}
	stored := make(map[flint.Principal]map[string]string)
	editor := profileEditorFixture()
	editor.Fields = append([]flint.ProfileField{{Key: "name", Label: "Name", Required: true}}, editor.Fields...)
	loads := 0
	validations := 0
	saves := 0
	validate := editor.Validate
	editor.Validate = func(ctx context.Context, p flint.Principal, values map[string]string) (map[string]string, error) {
		validations++
		return validate(ctx, p, values)
	}
	editor.Load = func(_ context.Context, p flint.Principal) (map[string]string, error) {
		loads++
		return stored[p], nil
	}
	editor.Save = func(_ context.Context, p flint.Principal, values map[string]string) (bool, error) {
		saves++
		stored[p] = values
		return true, nil
	}
	allowed := true
	cfg := flint.Config{
		BasePath: "/office",
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) {
			return user, user.Subject != "", nil
		},
		AuthorizePrincipal: func(context.Context, flint.Principal) error {
			if !allowed {
				return resource.ErrForbidden
			}
			return nil
		},
	}
	panel := flint.NewWithModules(cfg, flint.Profile(flint.ProfileOptions{Identity: profileTestIdentity, Editor: editor}))
	opts := appearanceAppOptions(t, panel, policyPrefix)
	opts.Env = opts.Env.With(map[string]string{"SESSION_DRIVER": "memory"})
	client := laraveltest.New(t, opts).WithoutRedirects()
	client.Get("/office").AssertOK().AssertPropMissing("profileForm")
	if loads != 0 {
		t.Fatal("profile fields loaded on home page")
	}
	page := client.Get(path).AssertOK().AssertProp("profileForm.url", path).AssertPropMissing("profile.securityUrl")
	token := page.Request.Session().Token()
	form := url.Values{"_token": {token}, "name": {"Jane"}, profileExtraKey: {"Value"}}
	for _, request := range nonNativeProfileClients(client.Client) {
		request.Post(path, url.Values{profileExtraKey: {"bad"}}).AssertStatus(http.StatusBadRequest)
		request.Post(path, form).AssertStatus(http.StatusBadRequest)
	}
	if loads != 1 || validations != 0 || saves != 0 {
		t.Fatalf("unexpected profile callbacks: loads=%d validations=%d saves=%d", loads, validations, saves)
	}
	client.WithHeader("Accept", "text/html, */*;q=0.8").Post(path, form).AssertRedirect(path)
	client.Get(path).AssertOK().AssertProp(profileFirstValue, "Jane").AssertProp(profileExtraValue, "Value")
	user.Namespace = "partners"
	other := client.NewBrowser().WithoutRedirects().WithHeader("Sec-Fetch-Site", "same-origin")
	otherPage := other.Get(path).AssertOK().AssertProp(profileFirstValue, "").AssertProp(profileExtraValue, "")
	otherToken := otherPage.Request.Session().Token()
	// An older tab keeps its form when another account starts a new session.
	other.Post(path, form).AssertStatus(419)
	other.Post(path, url.Values{"name": {"Missing token"}}).AssertStatus(419)
	if validations != 1 || saves != 1 {
		t.Fatalf("stale profile reached the host: validations=%d saves=%d", validations, saves)
	}
	other.Get(path).AssertOK().AssertProp(profileFirstValue, "").AssertProp(profileExtraValue, "")
	other.Post(path, url.Values{"_token": {otherToken}, "name": {"John"}}).AssertRedirect(path)
	user.Namespace = "staff"
	client.Post(path, url.Values{"_token": {token}, "name": {"Draft"}, profileExtraKey: {"bad"}}).
		AssertStatus(http.StatusUnprocessableEntity).AssertProp(profileFirstValue, "Draft").
		AssertProp("profileForm.fields.1.error", "Invalid entry.")
	client.Post(path, url.Values{"_token": {token}, "name": {" "}}).AssertStatus(http.StatusUnprocessableEntity)
	client.Post(path, url.Values{"_token": {token}, "name": {"Jane", "Joe"}}).AssertStatus(http.StatusBadRequest)
	client.Post(path+"?id=2", form).AssertStatus(http.StatusBadRequest)
	client.PostJSON(path, map[string]string{"name": "Joe", "id": "2"}).AssertStatus(http.StatusBadRequest)
	client.Get(path).AssertOK().AssertProp(profileFirstValue, "Jane").AssertProp(profileExtraValue, "Value")
	allowed = false
	client.Post(path, url.Values{"name": {"denied"}}).AssertStatus(http.StatusForbidden)
	user.Subject = ""
	client.Post(path, form).AssertRedirect("/login")
	if len(stored) != 2 || saves != 2 {
		t.Fatalf("got %d saves for identities %v", saves, stored)
	}
}

func TestProfileEditorGuardrails(t *testing.T) {
	editor := profileEditorFixture()
	module := func() flint.Module {
		return flint.Profile(flint.ProfileOptions{Identity: profileTestIdentity, Editor: editor})
	}
	cfg := panelConfig()
	p := flint.NewWithModules(cfg, module())
	client := laraveltest.New(t, appearanceAppOptions(t, p, policyPrefix))
	client.Get(profileEditorPath).AssertStatus(http.StatusForbidden)
	client.Post(profileEditorPath, url.Values{profileExtraKey: {"test"}}).AssertStatus(http.StatusForbidden)
	cfg.AdminProfile = editor
	assertStartupError(t, flint.NewWithModules(cfg), "AdminProfile requires")
	cfg.IndependentAuth = true
	assertStartupError(t, flint.NewWithModules(cfg, module()), "AdminProfile requires")
	cfg = panelConfig()
	editor.Fields[0].Key = "id"
	assertStartupError(t, flint.NewWithModules(cfg, module()), "invalid or reserved profile field")
	editor.Fields[0].Key = profileExtraKey
	editor.Fields = append(editor.Fields, editor.Fields[0])
	assertStartupError(t, flint.NewWithModules(cfg, module()), "duplicate profile field")
}

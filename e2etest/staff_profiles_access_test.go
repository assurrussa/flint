package e2etest_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	panelidentity "github.com/assurrussa/flint/internal/panel"
)

type staffAccessSource struct {
	snapshot flint.AccessSnapshot
}

func (s staffAccessSource) Load(context.Context) (flint.AccessSnapshot, error) {
	return s.snapshot, nil
}

func testStaffProfileOptions() flint.StaffProfileOptions {
	return flint.StaffProfileOptions{
		Path: "/staff",
		Fields: []flint.ProfileField{
			{Key: "job_title", Label: "Job title"},
		},
		List: func(context.Context, flint.Principal, flint.StaffListQuery) (flint.StaffListPage, error) {
			return flint.StaffListPage{
				Items: []flint.StaffListItem{{
					ID: "emp-1", Name: "Alice", Values: flint.ProfileValues{"job_title": "Lead"}, Editable: true,
				}},
				Page:     1,
				PageSize: 25,
				Total:    1,
			}, nil
		},
		Authorize: func(context.Context, flint.Principal, string) (flint.StaffFieldGrants, error) {
			return flint.StaffFieldGrants{Readable: []string{"job_title"}, Editable: []string{"job_title"}}, nil
		},
		Load: func(context.Context, flint.Principal, string, []string) (flint.StaffRecord, error) {
			return flint.StaffRecord{
				ID: "emp-1", Version: "1", Name: "Alice", Values: flint.ProfileValues{"job_title": "Lead"},
			}, nil
		},
		Save: func(context.Context, flint.Principal, string, flint.StaffSaveInput) (flint.StaffSaveResult, error) {
			return flint.StaffSaveResult{Version: "2", Changed: true}, nil
		},
	}
}

func TestStaffProfilesRolePreviewForcesReadOnly(t *testing.T) {
	t.Parallel()
	owner := flint.Principal{Namespace: "staff", Subject: "owner-1"}
	manager := flint.Principal{Namespace: "staff", Subject: "mgr-2"}
	currentSubject := owner.Subject

	source := staffAccessSource{
		snapshot: flint.AccessSnapshot{
			Generation: 1,
			Members:    []flint.Principal{owner, manager},
			Superusers: []flint.Principal{owner},
			Roles: []flint.AccessRole{
				{ID: "admin", Name: "Admin", Permissions: []string{flint.AccessManage, flint.AccessPreview}},
				{ID: "manager", Name: "Manager", Permissions: []string{}},
			},
			Assignments: []flint.AccessAssignment{
				{Principal: owner, RoleID: "admin"},
				{Principal: manager, RoleID: "manager"},
			},
		},
	}

	panel := flint.New(flint.Config{
		BasePath: "/office",
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) {
			return flint.Principal{Namespace: "staff", Subject: currentSubject}, true, nil
		},
	}, flint.Access(flint.AccessConfig{Source: source}), flint.RolePreview(), flint.StaffProfiles(testStaffProfileOptions()))

	app := laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{panel},
	}, laraveltest.Env(map[string]string{
		"APP_KEY":        crypt.GenerateKey(crypt.AES256CBC),
		"DATABASE_URL":   "sqlite:" + filepath.Join(t.TempDir(), "staff-access.sqlite"),
		"SESSION_DRIVER": "memory",
	}))
	if err := panel.Access().Start(app.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitCtx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := panel.Access().WaitReady(waitCtx); err != nil {
		t.Fatal(err)
	}

	// Owner with AccessManage gets writable view; without Administrators module, adminDirectoryUrl stays hidden.
	currentSubject = owner.Subject
	app.Get("/office/staff").AssertOK().
		AssertProp("writable", true).
		AssertPropMissing("adminDirectoryUrl")

	// Regular manager without AccessManage never receives adminDirectoryUrl.
	currentSubject = manager.Subject
	app.Get("/office/staff").AssertOK().
		AssertProp("writable", true).
		AssertPropMissing("adminDirectoryUrl")

	// RolePreview narrows owner to manager role, forces read-only UI, and rejects PATCH with 403.
	currentSubject = owner.Subject
	previewBase := "/office/access/preview/view/manager/" + base64.RawURLEncoding.EncodeToString([]byte("/office"))
	app.Get(previewBase+"/staff").AssertOK().
		AssertProp("writable", false).
		AssertProp("staff.items.0.editable", false)
	app.PatchJSON(previewBase+"/staff/emp-1", map[string]any{
		"expectedVersion": "1",
		"values":          map[string]string{"job_title": "Preview Write"},
	}).AssertStatus(http.StatusForbidden)
}

func TestStaffProfilesAdminDirectoryLinkAuthorizedOnly(t *testing.T) {
	t.Parallel()
	const ordinaryEmail = "staff-ordinary@example.test"
	panel := flint.New(
		flint.Config{BasePath: "/panel"},
		flint.IndependentAuth(),
		flint.Access(flint.AccessConfig{Administrators: true}),
		flint.StaffProfiles(testStaffProfileOptions()),
	)

	options := appearanceAppOptions(t, panel, "staff_dir_")
	app := laraveltest.New(t, options, laraveltest.Env(map[string]string{
		"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4",
	}))
	app.Command("migrate --force").AssertSuccessful()
	for _, email := range []string{recoveryEmail, ordinaryEmail} {
		app.Command("flint:admin:create "+email,
			laraveltest.Answer("Administrator password", recoveryPassword),
			laraveltest.Answer("Repeat the administrator password", recoveryPassword),
		).AssertSuccessful()
	}
	if err := panel.Access().Start(app.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitCtx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := panel.Access().WaitReady(waitCtx); err != nil {
		t.Fatal(err)
	}

	client := app.Client.WithoutRedirects()
	ownerCookie := signInForInvitation(t, client, recoveryEmail, recoveryPassword)

	// Owner has AccessManage -> receives adminDirectoryUrl link.
	ownerResp := sendAdminCookieRequest(t, client, http.MethodGet, "/panel/staff", nil, ownerCookie).AssertOK().
		AssertInertia("Flint/StaffProfiles").
		AssertProp("adminDirectoryUrl", "/panel/access/administrators")

	// Add second administrator as an ordinary panel member (without AccessManage).
	token := ownerResp.Request.Session().Token()
	catalogue := sendAdminJSONRequest(t, client, http.MethodGet, "/panel/access", "", ownerCookie, token).AssertOK()
	var snapshot struct {
		Snapshot struct {
			Generation uint64 `json:"generation,string"`
		} `json:"snapshot"`
	}
	if err := json.Unmarshal([]byte(catalogue.Body), &snapshot); err != nil {
		t.Fatal(err)
	}
	addOrdinary, err := json.Marshal(struct {
		flint.AccessChange
		Generation uint64 `json:"expectedGeneration,string"`
	}{
		AccessChange: flint.AccessChange{
			Operation: flint.AccessAddMember,
			Principal: flint.Principal{Namespace: panelidentity.AdminNamespace, Subject: "2"},
		},
		Generation: snapshot.Snapshot.Generation,
	})
	if err != nil {
		t.Fatal(err)
	}
	sendAdminJSONRequest(t, client, http.MethodPost, "/panel/access", string(addOrdinary), ownerCookie, token).AssertOK()

	wantGen := snapshot.Snapshot.Generation + 1
	watch := panel.Access().Watch(waitCtx)
	for panel.Access().Status().Generation < wantGen {
		select {
		case <-watch:
		case <-waitCtx.Done():
			t.Fatalf("timed out waiting for access generation %d (got %d)", wantGen, panel.Access().Status().Generation)
		}
	}

	ordinaryCookie := signInForInvitation(t, client, ordinaryEmail, recoveryPassword)
	// Ordinary member without AccessManage never receives adminDirectoryUrl.
	sendAdminCookieRequest(t, client, http.MethodGet, "/panel/staff", nil, ordinaryCookie).AssertOK().
		AssertInertia("Flint/StaffProfiles").
		AssertPropMissing("adminDirectoryUrl")
}

func sendAdminJSONRequest(
	t *testing.T, client *webtest.Client, method, path, body string, cookie *http.Cookie, csrf string,
) *webtest.Response {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), method, recoveryOrigin+path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json")
	r.Header.Set("X-CSRF-Token", csrf)
	r.AddCookie(cookie)
	return client.Do(r)
}

func TestStaffProfilesDisabledExposesNoRoutes(t *testing.T) {
	t.Parallel()
	panel := flint.New(flint.Config{
		BasePath: "/office",
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) {
			return flint.Principal{Namespace: "staff", Subject: "owner-1"}, true, nil
		},
		Authorize: func(context.Context, flint.Principal) error { return nil },
	})
	app := laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{panel},
	}, laraveltest.Env(map[string]string{
		"APP_KEY":        crypt.GenerateKey(crypt.AES256CBC),
		"DATABASE_URL":   "sqlite:" + filepath.Join(t.TempDir(), "staff-disabled.sqlite"),
		"SESSION_DRIVER": "memory",
	}))
	app.Get("/office/staff").AssertStatus(http.StatusNotFound)
	app.PatchJSON("/office/staff/emp-1", map[string]any{
		"expectedVersion": "1",
		"values":          map[string]string{"job_title": "Nope"},
	}).AssertStatus(http.StatusNotFound)
}

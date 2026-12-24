package e2etest_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/adminauth"
	panelidentity "github.com/assurrussa/flint/internal/panel"
)

func TestAdministratorDirectoryTrashContract(t *testing.T) {
	for _, frontend := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(frontend), func(t *testing.T) {
			checkAdministratorDirectoryTrash(t, frontend)
		})
	}
}

func checkAdministratorDirectoryTrash(t *testing.T, frontend flint.Client) {
	t.Helper()
	const targetEmail = "directory-ordinary@example.test"
	const path = "/panel/access/administrators"
	const loginReturn = inviteLogin + "?return_to=%2Fpanel%2Faccess%2Fadministrators"
	panel := flint.New(flint.Config{
		BasePath: "/panel", Client: frontend,
	}, adminauth.Module(), access.Module(access.Config{Administrators: true}))
	const prefix = "directory_trash_"
	options := appearanceAppOptions(t, panel, prefix)
	var events []any
	listenerErr := errors.New("test administrator trash listener failed")
	checkCommitted := func(ctx context.Context, id, actor, revision int64, deleted bool) {
		t.Helper()
		if id != 2 || actor != 1 || db.InTransaction(ctx) {
			t.Errorf("event target=%d actor=%d in transaction=%t", id, actor, db.InTransaction(ctx))
		}
		q := db.Table(prefix+"admin_accounts").On(db.From(ctx).Writer()).
			WhereEq("id", id).WhereEq("security_version", revision)
		if deleted {
			q = q.WhereNotNull("deleted_at")
		} else {
			q = q.WhereNull("deleted_at")
		}
		if exists, err := q.Exists(ctx); err != nil || !exists {
			t.Errorf("listener did not see committed revision %d (deleted=%t): %v", revision, deleted, err)
		}
	}
	options.Listeners = []laravel.Listener{
		laravel.ListenAtDispatch(func(ctx context.Context, event access.AdministratorTrashed) error {
			checkCommitted(ctx, event.AdministratorID, event.ActorID, 1, true)
			events = append(events, event)
			return listenerErr
		}),
		laravel.Listen(func(ctx context.Context, event access.AdministratorRestored) error {
			checkCommitted(ctx, event.AdministratorID, event.ActorID, 2, false)
			events = append(events, event)
			return nil
		}),
	}
	app := laraveltest.New(t, options, laraveltest.Env(map[string]string{
		"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4",
	}))
	app.Command("migrate --force").AssertSuccessful()
	for _, email := range []string{recoveryEmail, targetEmail} {
		app.Command("flint:admin:create "+email, laraveltest.Answer("Administrator password", recoveryPassword),
			laraveltest.Answer("Repeat the administrator password", recoveryPassword)).AssertSuccessful()
	}
	if err := panel.Access().Start(app.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	if err := panel.Access().WaitReady(app.Context()); err != nil {
		t.Fatal(err)
	}
	client := app.Client.WithoutRedirects()
	owner := signInForInvitation(t, client, recoveryEmail, recoveryPassword)
	index := sendAdminCookieRequest(t, client, http.MethodGet, path, nil, owner).AssertOK().
		AssertInertia("Flint/Access/AdministratorGrid").AssertProp("total", 2).
		AssertProp("rows.1.deleteUrl", path+"/2").AssertProp("rows.1.revision", "0").
		AssertPropMissing("titleAction.url").AssertProp("titleAction.label",
		"Administrator invitations are disabled. Enable invitations and configure an authentication mail sender.")
	if strings.Contains(index.Body, path+"/1") || strings.Contains(index.Body, "securityVersion") {
		t.Fatal("owner action or raw security version appeared")
	}
	token := index.Request.Session().Token()
	send := func(cookie *http.Cookie, method, target, body, csrf string) *webtest.Response {
		r := httptest.NewRequestWithContext(t.Context(), method, recoveryOrigin+target, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json")
		r.Header.Set("X-CSRF-Token", csrf)
		r.AddCookie(cookie)
		return client.Do(r)
	}
	assertStatus := func(method, target, json, csrf string, status int) {
		t.Helper()
		send(owner, method, target, json, csrf).AssertStatus(status)
	}
	// An ordinary access manager may read the directory and manage roles, but only
	// the actual owner may enter the trash or invoke either lifecycle route.
	manager := flint.Principal{Namespace: panelidentity.AdminNamespace, Subject: "2"}
	changes := []access.Change{
		{Operation: access.AddMember, Principal: manager},
		{Operation: access.CreateRole, Role: access.Role{
			ID: "manager", Name: "Manager", Permissions: []string{access.Manage},
		}},
		{Operation: access.AssignRole, Assignment: access.Assignment{Principal: manager, RoleID: "manager"}},
	}
	catalogue := send(owner, http.MethodGet, "/panel/access", "", token).AssertOK()
	var snapshot struct {
		Snapshot struct {
			Generation uint64 `json:"generation,string"`
		} `json:"snapshot"`
	}
	if err := json.Unmarshal([]byte(catalogue.Body), &snapshot); err != nil {
		t.Fatal(err)
	}
	for offset, change := range changes {
		payload, err := json.Marshal(struct {
			access.Change
			Generation uint64 `json:"expectedGeneration,string"`
		}{change, snapshot.Snapshot.Generation + uint64(offset)})
		if err != nil {
			t.Fatal(err)
		}
		send(owner, http.MethodPost, "/panel/access", string(payload), token).AssertOK()
	}
	managerCookie := signInForInvitation(t, client, targetEmail, recoveryPassword)
	managerIndex := sendAdminCookieRequest(t, client, http.MethodGet, path, nil, managerCookie).AssertOK().
		AssertInertia("Flint/Access/AdministratorGrid").AssertPropMissing("rows.0.deleteUrl").
		AssertPropMissing("rows.1.deleteUrl").AssertPropMissing("titleAction")
	managerToken := managerIndex.Request.Session().Token()
	send(managerCookie, http.MethodDelete, path+"/2", `{"revision":"0"}`, managerToken).AssertForbidden()
	send(managerCookie, http.MethodPatch, path+"/2/restore", `{"revision":"0"}`, managerToken).AssertForbidden()
	sendAdminCookieRequest(t, client, http.MethodGet, path+"?filter.deleted=true", nil, managerCookie).AssertForbidden()

	assertStatus(http.MethodDelete, path+"/1", `{"revision":"0"}`, token, http.StatusForbidden)
	assertStatus(http.MethodDelete, path+"/2", `{}`, token, http.StatusBadRequest)
	assertStatus(http.MethodDelete, path+"/2", `{"revision":"0"}`, "", 419)
	wantTrash := access.AdministratorTrashed{AdministratorID: 2, ActorID: 1}
	if len(events) != 0 {
		t.Fatalf("rejected mutations dispatched events: %+v", events)
	}
	send(owner, http.MethodDelete, path+"/2", `{"revision":"0"}`, token).AssertOK().AssertReported(listenerErr)
	if !slices.Equal(events, []any{wantTrash}) {
		t.Fatalf("trash events = %+v", events)
	}
	assertStatus(http.MethodDelete, path+"/2", `{"revision":"0"}`, token, http.StatusConflict)
	sendAdminCookieRequest(t, client, http.MethodGet, path, nil, managerCookie).
		AssertRedirect(loginReturn)
	sendAdminCookieRequest(t, client, http.MethodGet, path, nil, owner).AssertOK().AssertInertia("Flint/Access/AdministratorGrid").
		AssertProp("total", 1)
	sendAdminCookieRequest(t, client, http.MethodGet, path+"?filter.deleted=true", nil, owner).AssertOK().
		AssertInertia("Flint/Access/AdministratorGrid").AssertProp("total", 1).
		AssertProp("rows.0.restoreUrl", path+"/2/restore").AssertProp("rows.0.revision", "1").AssertPropMissing("titleAction")
	assertStatus(http.MethodPatch, path+"/2/restore", `{"revision":"0"}`, token, http.StatusConflict)
	if !slices.Equal(events, []any{wantTrash}) {
		t.Fatalf("stale or duplicate mutations dispatched events: %+v", events)
	}
	assertStatus(http.MethodPatch, path+"/2/restore", `{"revision":"1"}`, token, http.StatusOK)
	assertStatus(http.MethodPatch, path+"/2/restore", `{"revision":"1"}`, token, http.StatusConflict)
	wantRestore := access.AdministratorRestored{AdministratorID: 2, ActorID: 1}
	if !slices.Equal(events, []any{wantTrash, wantRestore}) {
		t.Fatalf("trash/restore events = %+v", events)
	}
	sendAdminCookieRequest(t, client, http.MethodGet, path, nil, managerCookie).
		AssertRedirect(loginReturn)
	freshCookie := signInForInvitation(t, client, targetEmail, recoveryPassword)
	sendAdminCookieRequest(t, client, http.MethodGet, path, nil, freshCookie).AssertOK().
		AssertInertia("Flint/Access/AdministratorGrid").AssertProp("rows.1.values.roles", "Manager · Entire panel")
	sendAdminCookieRequest(t, client, http.MethodGet, path+"?filter.deleted=true", nil, owner).AssertOK().
		AssertInertia("Flint/Access/AdministratorGrid").AssertProp("total", 0)
	sendAdminCookieRequest(t, client, http.MethodGet, path, nil, owner).AssertOK().AssertInertia("Flint/Access/AdministratorGrid").
		AssertProp("total", 2).AssertProp("rows.1.deleteUrl", path+"/2").AssertProp("rows.1.revision", "2")
}

package flint_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint"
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
	panel := flint.NewWithModules(flint.Config{
		BasePath: "/panel", Client: frontend, IndependentAuth: true, Access: &flint.AccessConfig{},
	}, flint.AccessWithAdministrators())
	app := laraveltest.New(t, appearanceAppOptions(t, panel, "directory_trash_"), laraveltest.Env(map[string]string{
		"APP_URL": recoveryOrigin, "BCRYPT_ROUNDS": "4",
	}))
	app.Command("migrate --force").AssertSuccessful()
	for _, email := range []string{recoveryEmail, targetEmail} {
		app.Command("flint:admin:create "+email, laraveltest.Answer("Administrator password", recoveryPassword),
			laraveltest.Answer("Repeat the administrator password", recoveryPassword)).AssertSuccessful()
	}
	if err := panel.StartAccess(app.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.StopAccess)
	if err := panel.WaitAccessReady(app.Context()); err != nil {
		t.Fatal(err)
	}
	client := app.Client.WithoutRedirects()
	owner := signInForInvitation(t, client, recoveryEmail, recoveryPassword)
	index := sendAdminCookieRequest(t, client, http.MethodGet, path, nil, owner).AssertOK().
		AssertInertia("Flint/Access/AdministratorGrid").AssertProp("total", 2).
		AssertProp("rows.1.deleteUrl", path+"/2").AssertProp("rows.1.revision", "0")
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
	changes := []flint.AccessChange{
		{Operation: flint.AccessAddMember, Principal: manager},
		{Operation: flint.AccessCreateRole, Role: flint.AccessRole{
			ID: "manager", Name: "Manager", Permissions: []string{flint.AccessManage},
		}},
		{Operation: flint.AccessAssignRole, Assignment: flint.AccessAssignment{Principal: manager, RoleID: "manager"}},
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
			flint.AccessChange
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
		AssertPropMissing("rows.1.deleteUrl")
	managerToken := managerIndex.Request.Session().Token()
	send(managerCookie, http.MethodDelete, path+"/2", `{"revision":"0"}`, managerToken).AssertForbidden()
	send(managerCookie, http.MethodPatch, path+"/2/restore", `{"revision":"0"}`, managerToken).AssertForbidden()
	sendAdminCookieRequest(t, client, http.MethodGet, path+"?filter.deleted=true", nil, managerCookie).AssertForbidden()

	assertStatus(http.MethodDelete, path+"/1", `{"revision":"0"}`, token, http.StatusForbidden)
	assertStatus(http.MethodDelete, path+"/2", `{}`, token, http.StatusBadRequest)
	assertStatus(http.MethodDelete, path+"/2", `{"revision":"0"}`, "", 419)
	assertStatus(http.MethodDelete, path+"/2", `{"revision":"0"}`, token, http.StatusOK)
	sendAdminCookieRequest(t, client, http.MethodGet, path, nil, managerCookie).
		AssertRedirect(loginReturn)
	sendAdminCookieRequest(t, client, http.MethodGet, path, nil, owner).AssertOK().AssertInertia("Flint/Access/AdministratorGrid").
		AssertProp("total", 1)
	sendAdminCookieRequest(t, client, http.MethodGet, path+"?filter.deleted=true", nil, owner).AssertOK().
		AssertInertia("Flint/Access/AdministratorGrid").AssertProp("total", 1).
		AssertProp("rows.0.restoreUrl", path+"/2/restore").AssertProp("rows.0.revision", "1")
	assertStatus(http.MethodPatch, path+"/2/restore", `{"revision":"0"}`, token, http.StatusConflict)
	assertStatus(http.MethodPatch, path+"/2/restore", `{"revision":"1"}`, token, http.StatusOK)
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

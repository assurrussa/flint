package e2etest_test

import (
	"net/http"
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	flintadminauth "github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/internal/rbacsql"
)

func TestTrashedAdministratorPasswordSSOSessionsAndRealtime(t *testing.T) {
	t.Parallel()
	const prefix = "test_realtime_sso_"
	const ownerEmail = "owner@example.test"
	stub := &testSSOProvider{mfa: true}
	p := flint.New(flint.Config{},
		flintadminauth.Module(flintadminauth.Config{
			Security:  flintadminauth.SecurityConfig{MFA: flintadminauth.MFARequired},
			Providers: []flintadminauth.SSOProvider{{Key: "default", Label: "Single sign-on", Adapter: stub}},
		}),
		access.Module(access.Config{Headless: true}),
	)
	app := newRealtimeSSOBrowser(t, p, ownerEmail)
	app.Command("flint:admin:create "+recoveryEmail,
		laraveltest.Answer("Administrator password", recoveryPassword),
		laraveltest.Answer("Repeat the administrator password", recoveryPassword),
	).AssertSuccessful()
	ctx := panelstore.WithPrefix(app.Context(), prefix)
	actor, err := adminauth.FindEmail(ctx, ownerEmail)
	if err != nil {
		t.Fatal(err)
	}
	target, err := adminauth.FindEmail(ctx, recoveryEmail)
	if err != nil {
		t.Fatal(err)
	}
	store := rbacsql.NewWithIndependentOwners(prefix, db.From(ctx).Writer())
	catalog, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.Apply(ctx, catalog.Superusers[0], rbac.Change{
		Operation: rbac.AddMember, ExpectedGeneration: catalog.Generation,
		Principal: flint.Principal{Namespace: panel.AdminNamespace, Subject: strconv.FormatInt(target.ID, 10)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Access().Start(app.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Access().Stop)
	waitForAccess(t, p)
	client := app.Client.WithoutRedirects()
	local, codes := enrollSSOBrowserTOTP(t, client)
	linkPage, _ := startTestSSOLink(t, client, local, codes[0])
	submitTestSSOForm(t, client, local, linkPage).AssertRedirect(flintadminauth.SSOCallback)
	sendAdminCookieRequest(t, client, http.MethodGet, flintadminauth.SSOCallback, nil, local).AssertRedirect(ssotestAccountPath)
	begin := func() *http.Cookie {
		page := sendAdminCookieRequest(t, client, http.MethodGet, ssotestPath, nil).AssertOK()
		guest := flintWireCookie(t, page)
		sendTestSSOBegin(t, client, guest, false)
		return guest
	}
	signed := sendAdminCookieRequest(t, client, http.MethodGet, flintadminauth.SSOCallback, nil, begin()).AssertRedirect("/admin")
	ssoCookie := flintWireCookie(t, signed)
	form := url.Values{"_token": {signed.Request.Session().Token()}}
	sendAdminCookieRequest(t, client, http.MethodPost, realtimeAuthEndpoint, form, ssoCookie).AssertNoContent()
	target, err = adminauth.Find(ctx, target.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table(panelstore.Table(ctx, panelstore.AdminAccounts)).WhereEq("id", target.ID).
		Update(ctx, db.Values{"email_required": true, "verified_email": target.Email}); err != nil {
		t.Fatal(err)
	}
	if err := rbacsql.ChangeAdminTrash(ctx, actor.ID, target.ID, target.SecurityVersion, false); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := adminauth.Authenticate(ctx, recoveryEmail, recoveryPassword); err != nil || ok {
		t.Fatalf("trashed password admitted: %v %v", ok, err)
	}
	followSSOGuestFailure(t, client, begin(), flintadminauth.SSOCallback, http.StatusForbidden)
	sendAdminCookieRequest(t, client, http.MethodPost, realtimeAuthEndpoint, form, ssoCookie).AssertForbidden()
	if err := rbacsql.ChangeAdminTrash(ctx, actor.ID, target.ID, target.SecurityVersion+1, true); err != nil {
		t.Fatal(err)
	}
	// The previously valid local session has not been used since trash: restoration
	// must not revive it, even if its underlying row and roles are unchanged.
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, local).AssertRedirect(recoveryLogin)
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, ssoCookie).AssertRedirect(recoveryLogin)
	restored, ok, err := adminauth.Authenticate(ctx, recoveryEmail, recoveryPassword)
	if err != nil || !ok || !restored.EmailRequired || restored.VerifiedEmail != target.Email {
		t.Fatalf("restored credentials or email status changed: %v %v", ok, err)
	}
	fresh := sendAdminCookieRequest(t, client, http.MethodGet, flintadminauth.SSOCallback, nil, begin()).AssertRedirect("/admin")
	sendAdminCookieRequest(t, client, http.MethodGet, "/admin", nil, flintWireCookie(t, fresh)).AssertOK()
}

package e2etest_test

import (
	"net/http"
	"net/url"
	"path"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/workflow"

	"github.com/assurrussa/flint/authmail"
)

func checkInvitationResend(
	t *testing.T, app *laraveltest.Client, owner *http.Cookie, mailbox accountRecoveryMailbox, first authmail.Delivery,
) {
	t.Helper()
	const route = inviteSettings + "/resend"
	ctx := app.Context()
	client := app.Client.WithoutRedirects()
	original := capturedInvitationLink(t, first)
	id := path.Base(original.Path)
	formPage := sendAdminCookieRequest(t, client, http.MethodGet, inviteSettings, nil, owner).AssertOK()
	formPage.AssertHeader("Cache-Control", "private, no-store")
	formPage.AssertInertia(invitePage).AssertProp("invitationSettings.rowAction", route)
	for _, value := range []string{id, first.To} {
		if !strings.Contains(formPage.Body, value) {
			t.Fatalf("owner resend form is missing %q", value)
		}
	}
	if strings.Contains(formPage.Body, original.Fragment) || strings.Contains(formPage.Body, first.ID) {
		t.Fatal("resend form exposed its email proof or outbox ID")
	}
	form := url.Values{"id": {id}}
	sendAdminCookieRequest(t, client, http.MethodPost, route, form).AssertStatus(419)
	sendAdminCookieRequest(t, client, http.MethodPost, route, form, owner).AssertStatus(419)
	form.Set("_token", formPage.Request.Session().Token())

	// The mail runner claims the row before invoking the test transport.
	// Wait for it to scrub the payload; then advance just the fixture cooldown.
	outbox := db.Table("http_invite_admin_outbox").WhereEq("id", first.ID)
	limit := time.Now().Add(5 * time.Second)
	for {
		scrubbed, err := outbox.WhereNull("payload").Exists(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if scrubbed {
			break
		}
		if time.Now().After(limit) {
			t.Fatal("first mail did not settle")
		}
		time.Sleep(10 * time.Millisecond)
	}
	sendAdminCookieRequest(t, client, http.MethodPost, route, form, owner).AssertStatus(http.StatusConflict)
	sendAdminCookieRequest(t, client.WithHeader("X-Inertia", "true"), http.MethodPost, route, form, owner).
		AssertStatus(http.StatusSeeOther).AssertRedirect(inviteSettings)
	sendAdminCookieRequest(t, client, http.MethodGet, inviteSettings, nil, owner).AssertOK().
		AssertFlash("invitationFeedback", "The previous invitation email is still in progress or was sent recently.")
	if _, err := outbox.Update(ctx, db.Values{"due_at": time.Now().Unix() - 1}); err != nil {
		t.Fatal(err)
	}
	before, err := workflow.From(ctx).Store().List(ctx, workflow.Filter{Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	sendAdminCookieRequest(t, client, http.MethodPost, route, form, owner).AssertRedirect(inviteSettings)
	sendAdminCookieRequest(t, client, http.MethodPost, route, form, owner).AssertStatus(http.StatusConflict)
	resend := mailbox.requireEvent(t, "admin_invite")
	if resend.ID == first.ID || resend.To != first.To || !resend.Secret || !resend.ExpiresAt.Equal(first.ExpiresAt) ||
		capturedInvitationLink(t, resend).String() != original.String() {
		t.Fatal("resend did not preserve the original private link and expiry")
	}
	after, err := workflow.From(ctx).Store().List(ctx, workflow.Filter{Limit: 5})
	if err != nil || len(after) != len(before) {
		t.Fatalf("resend changed workflow count: %d -> %d (%v)", len(before), len(after), err)
	}
}

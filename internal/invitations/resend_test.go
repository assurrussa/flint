//go:build !flintfast

package invitations_test

import (
	"context"
	"crypto/rand"
	"errors"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"
	"go.laravel.com/workflow"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	flintadminauth "github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/invitations"
	"github.com/assurrussa/flint/workflows/admininvite"
)

const (
	resendTestPrefix = "resend_test_"
	firstOwnerEmail  = "first-owner@example.test"
	nextOwnerEmail   = "next-owner@example.test"
)

type resendMailbox struct{}

func (resendMailbox) Validate() error { return nil }

func (resendMailbox) Send(context.Context, adminauth.Delivery) error {
	return errors.New("the resend fixture must never call a real mail worker")
}

func TestResendChecksBothAuthoritativeOwners(t *testing.T) {
	ctx, service, actor, other := resendTestService(t)
	fromActor := seedResendTestInvitation(t, ctx, service, actor, "first-invite@example.test")
	fromOther := seedResendTestInvitation(t, ctx, service, other, "second-invite@example.test")
	if _, err := db.Table(resendTestPrefix+"admin_owners").WhereEq("account_id", actor).Delete(ctx); err != nil {
		t.Fatal(err)
	}
	// Losing the requester's owner status must deny even if the original owner
	// is still valid. Losing the original owner must deny a different owner.
	if err := service.Resend(ctx, actor, fromOther.ID); !errors.Is(err, invitations.ErrUnavailable) {
		t.Fatalf("former requester owner: %v", err)
	}
	if err := service.Resend(ctx, other, fromActor.ID); !errors.Is(err, invitations.ErrUnavailable) {
		t.Fatalf("former original owner: %v", err)
	}
	assertResendTestCount(t, ctx, resendTestPrefix+"admin_outbox", "event", adminauth.InvitationMailEvent, 2)
	assertResendTestCount(t, ctx, resendTestPrefix+"admin_audit", "action", "admin.invite.resend", 0)
}

func TestResendAuditFailureRollsBackQueuedMail(t *testing.T) {
	ctx, service, actor, _ := resendTestService(t)
	invite := seedResendTestInvitation(t, ctx, service, actor, "rollback-invite@example.test")
	original, err := db.Table(resendTestPrefix+"admin_invites").WhereEq("id", invite.ID).First[invitations.Record](ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "DROP TABLE "+resendTestPrefix+"admin_audit"); err != nil {
		t.Fatal(err)
	}
	if err := service.Resend(ctx, actor, invite.ID); err == nil || errors.Is(err, invitations.ErrUnavailable) ||
		errors.Is(err, invitations.ErrResendPending) {
		t.Fatalf("expected an audit SQL failure, got %v", err)
	}
	after, err := db.Table(resendTestPrefix+"admin_invites").WhereEq("id", invite.ID).First[invitations.Record](ctx)
	if err != nil || after.DeliveryID == "" || after.DeliveryID != original.DeliveryID || after.ExpiresAt != original.ExpiresAt {
		t.Fatalf("invitation changed despite audit rollback: %#v, err=%v", after, err)
	}
	assertResendTestCount(t, ctx, resendTestPrefix+"admin_outbox", "event", adminauth.InvitationMailEvent, 1)
	assertResendTestCount(t, ctx, "workflow_runs", "workflow", "flint.admin-invitation.v1", 0)
}

func TestAcceptCancelsPendingResendAndPreventsAnother(t *testing.T) {
	ctx, service, actor, _ := resendTestService(t)
	invite := seedResendTestInvitation(t, ctx, service, actor, "accept-resent@example.test")
	if err := service.Resend(ctx, actor, invite.ID); err != nil {
		t.Fatal(err)
	}
	if err := service.Resend(ctx, actor, invite.ID); !errors.Is(err, invitations.ErrResendPending) {
		t.Fatalf("duplicate click: %v", err)
	}
	row, err := db.Table(resendTestPrefix+"admin_invites").WhereEq("id", invite.ID).First[invitations.Record](ctx)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := adminauth.InvitationProof(ctx, resendTestPrefix, invite.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Accept(ctx, invite.ID, proof, "another lengthy lexical password"); err != nil {
		t.Fatalf("accepting the existing link: %v", err)
	}
	outbox := db.Table(resendTestPrefix+"admin_outbox").WhereEq("id", row.DeliveryID)
	cancelled, err := outbox.WhereEq("status", "superseded").WhereNull("payload").Exists(ctx)
	if err != nil || !cancelled {
		t.Fatalf("the pending resend was not cancelled: %v", err)
	}
	if err := service.Resend(ctx, actor, invite.ID); !errors.Is(err, invitations.ErrUnavailable) {
		t.Fatalf("accepted invitation can resend: %v", err)
	}
}

func resendTestService(t *testing.T) (ctx context.Context, service *invitations.Service, firstOwner, nextOwner int64) {
	t.Helper()
	mail := adminauth.Settings{Mail: resendMailbox{}}
	panel := flint.New(flint.Config{TablePrefix: resendTestPrefix},
		flintadminauth.Module(flintadminauth.Config{Invitations: true, Security: mail}),
		flint.Settings(), access.Module(access.Config{Administrators: true}),
	)
	app := laraveltest.New(t, laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV": "testing", "APP_URL": "https://example.test", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
			"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "resend.sqlite"), "BCRYPT_ROUNDS": "4",
			"QUEUE_CONNECTION": "database", "WORKFLOW_STORE": "database",
		}),
		Drivers: []db.Driver{sqlite.Driver}, Packages: []laravel.Package{panel},
		Migrations: []db.Migration{
			{Name: "2026_12_06_100001_create_queue_tables", Run: queue.CreateTables},
			{Name: "2026_12_06_100002_create_workflow_tables", Run: workflow.CreateTables},
		},
	})
	app.Command("migrate --force").AssertSuccessful()
	for _, email := range []string{firstOwnerEmail, nextOwnerEmail} {
		password := rand.Text()
		app.Command("flint:admin:create "+email, laraveltest.Answer("Administrator password", password),
			laraveltest.Answer("Repeat the administrator password", password)).AssertSuccessful()
	}
	app.Command("flint:admin:owner " + nextOwnerEmail).AssertSuccessful()
	ctx = app.Context()
	loadOwner := func(email string) int64 {
		t.Helper()
		id, err := db.Table(resendTestPrefix+"admin_accounts").WhereEq("email", email).First[struct{ ID int64 }](ctx)
		if err != nil || id.ID <= 0 {
			t.Fatalf("could not load test owner: %v", err)
		}
		return id.ID
	}
	return ctx, &invitations.Service{
			Prefix: resendTestPrefix, Mail: mail,
			AcceptURL: url.URL{Scheme: "https", Host: "example.test", Path: "/admin/auth/invitation"},
		},
		loadOwner(firstOwnerEmail), loadOwner(nextOwnerEmail)
}

func seedResendTestInvitation(
	t *testing.T, ctx context.Context, service *invitations.Service, owner int64, email string,
) admininvite.Invitation {
	t.Helper()
	invite, err := service.Issue(ctx, owner, email, "en", "Flint")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.QueueDelivery(ctx, admininvite.Delivery{ID: invite.ID}); err != nil {
		t.Fatal(err)
	}
	row, err := db.Table(resendTestPrefix+"admin_invites").WhereEq("id", invite.ID).First[invitations.Record](ctx)
	if err != nil || row.DeliveryID == "" {
		t.Fatalf("load queued delivery: %v", err)
	}
	updated, err := db.Table(resendTestPrefix+"admin_outbox").WhereEq("id", row.DeliveryID).
		Update(ctx, db.Values{"status": "accepted", "payload": nil, "due_at": time.Now().Unix() - 1})
	if err != nil || updated != 1 {
		t.Fatalf("settle test initial delivery: %v", err)
	}
	return invite
}

func assertResendTestCount(t *testing.T, ctx context.Context, table, field, value string, want int) {
	t.Helper()
	got, err := db.Table(table).WhereEq(field, value).Count(ctx)
	if err != nil || got != want {
		t.Fatalf("%s %s=%s: count=%d, want=%d, err=%v", table, field, value, got, want, err)
	}
}

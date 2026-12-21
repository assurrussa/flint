//nolint:testpackage // Exercise proof consumption and the transactional audit failure together.
package adminauth

import (
	"context"
	"net/url"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelstore"
)

type resetUser struct {
	ID              int64
	Email, Password string
}

func (u resetUser) AuthIdentifier() string  { return strconv.FormatInt(u.ID, 10) }
func (u resetUser) AuthPassword() string    { return u.Password }
func (resetUser) AuthRememberToken() string { return "" }

func TestIndependentResetIsolation(t *testing.T) {
	mailer := &securityTestMailer{}
	s := Settings{Mail: mailer}
	var siteToken string
	client, ctx, a := setupSecurityDB(t, s, "sqlite:"+filepath.Join(t.TempDir(), "shared.sqlite"), sqlite.Driver, func(o *laravel.Options) {
		o.Middleware = func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[resetUser]{}) }
		o.Routes.Web = func(r *routing.Router, _ *config.Config) {
			r.Get("/reset/{token}", func(*web.Request) *web.Response { return web.Text("") }).Name("password.reset")
			r.Post("/site", func(req *web.Request) *web.Response {
				err := auth.SendResetLinkWith(req, securityTestEmail, func(_ context.Context, _ *resetUser, link string) error {
					u, err := url.Parse(link)
					if err == nil {
						siteToken = path.Base(u.Path)
					}
					return err
				})
				if err != nil {
					return web.Fail(err)
				}
				return web.Text("ok")
			})
			r.Post("/finish", func(req *web.Request) *web.Response {
				if _, err := auth.ResetPassword[resetUser](req, securityTestEmail, siteToken, "site-only-password"); err != nil {
					return web.Fail(err)
				}
				return web.Text("ok")
			})
		}
	})
	for _, stmt := range []string{"CREATE TABLE reset_users (id INTEGER PRIMARY KEY, email text, password text, remember_token text, updated_at datetime)",
		"INSERT INTO reset_users VALUES (1,'owner@example.test','old',NULL,NULL)"} {
		if _, err := db.Exec(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	if a.ID != 1 {
		t.Fatal("fixture requires overlapping IDs")
	}
	client.Post("/site", url.Values{}).AssertOK()
	if siteToken == "" {
		t.Fatal("no site reset")
	}
	if err := BeginReset(ctx, s, a); err != nil {
		t.Fatal(err)
	}
	processSecurityDelivery(t, ctx, mailer)
	if CompleteReset(ctx, s, siteToken, "panel-only-password") == nil {
		t.Fatal("site token reset an administrator")
	}
	client.Post("/finish", url.Values{}).AssertOK()
	if _, ok, err := Authenticate(ctx, a.Email, securityTestPassword); !ok || err != nil {
		t.Fatal("site changed admin password", err)
	}
	line, _, _ := strings.Cut(mailer.delivered[0].Text, "\n")
	_, token, _ := strings.Cut(line, "#token=")
	if len(token) != 52 {
		t.Fatal("missing reset token")
	}
	audit := panelstore.Table(ctx, AdminAudit)
	if _, err := db.Exec(ctx, "CREATE TRIGGER reject_reset BEFORE INSERT ON "+audit+" BEGIN SELECT RAISE(ABORT, 'write failure'); END"); err != nil {
		t.Fatal(err)
	}
	const next = "panel-only-password"
	if err := CompleteReset(ctx, s, token, next); err == nil || IsDenied(err) {
		t.Fatal("expected audit write failure", err)
	}
	if _, ok, err := Authenticate(ctx, a.Email, securityTestPassword); !ok || err != nil {
		t.Fatal("failed reset changed credentials", err)
	}
	if _, err := db.Exec(ctx, "DROP TRIGGER reject_reset"); err != nil {
		t.Fatal(err)
	}
	// The manual code and fragment submit the same proof.
	done := make(chan error, 2)
	for range 2 {
		go func() { done <- CompleteReset(ctx, s, token, next) }()
	}
	if first, second := <-done, <-done; (first == nil) == (second == nil) {
		t.Fatalf("wanted one reset: %v, %v", first, second)
	}
	if current, ok, err := Authenticate(ctx, a.Email, next); !ok || err != nil || current.SecurityVersion != a.SecurityVersion+1 {
		t.Fatal("expected exactly one version change", err)
	}
}

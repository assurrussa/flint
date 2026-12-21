package main

import (
	"net/url"
	"path"
	"testing"

	"app/models"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
)

func siteClient(t *testing.T) (*laraveltest.Client, *mailtest.Fake) {
	t.Helper()
	app := laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Middleware: func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[models.User]{}) },
		Routes: laravel.Routes{Web: func(router *routing.Router, _ *config.Config) {
			signIn(router, "/admin", "")
			recovery(router)
			verification(router)
		}},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "SESSION_DRIVER": "memory", "BCRYPT_ROUNDS": "4"}))
	for _, stmt := range []string{
		"CREATE TABLE users (id integer primary key, name text, email text, password text, remember_token text, email_verified_at datetime, created_at datetime DEFAULT CURRENT_TIMESTAMP, updated_at datetime DEFAULT CURRENT_TIMESTAMP, is_staff boolean, can_manage_access boolean DEFAULT false, can_publish boolean DEFAULT false)",
		"INSERT INTO users (id,name,email,password,is_staff) VALUES (1,'Owner','owner@example.test','unused',true),(2,'Other','other@example.test','unused',false)",
	} {
		if _, err := db.Exec(app.Context(), stmt); err != nil {
			t.Fatal(err)
		}
	}
	return app, mailtest.New(app)
}

func TestSiteReset(t *testing.T) {
	app, mail := siteClient(t)
	form := url.Values{"email": {"owner@example.test"}}
	app.Post("/staff/forgot", form).AssertOK()
	app.Post("/staff/forgot", form).AssertOK()
	messages := mail.Queued[auth.ResetPasswordEmail]()
	if len(messages) != 1 {
		t.Fatal("expected one reset link")
	}
	link, err := url.Parse(messages[0].Mailable.URL)
	if err != nil {
		t.Fatal(err)
	}
	app.Get(link.RequestURI()).AssertOK()
	form.Set("token", path.Base(link.Path))
	form.Set("password", "new-site-password")
	app.Post("/staff/reset", form).AssertRedirect("/staff/sign-in")
	app.Post("/staff/reset", form).AssertInvalid("email")
	user, err := model.Query[models.User]().WhereEq("id", 1).First(app.Context())
	if err != nil || !hash.Check(form.Get("password"), user.Password) {
		t.Fatal("password unchanged", err)
	}
}

func TestSiteVerification(t *testing.T) {
	app, mail := siteClient(t)
	user, err := model.Query[models.User]().WhereEq("id", 1).First(app.Context())
	if err != nil {
		t.Fatal(err)
	}
	app.ActingAs(&user).Post("/staff/verification", url.Values{}).AssertOK()
	msg := mail.Queued[auth.VerificationEmail]()
	if len(msg) != 1 {
		t.Fatal("missing verification link")
	}
	link, err := url.Parse(msg[0].Mailable.URL)
	if err != nil {
		t.Fatal(err)
	}
	app.ActingAs(&models.User{ID: 2, Email: "other@example.test"}).Get(link.RequestURI()).AssertForbidden()
	changed := user
	changed.Email = "changed@example.test"
	app.ActingAs(&changed).Get(link.RequestURI()).AssertForbidden()
	app.ActingAs(&user).Get(link.RequestURI()).AssertOK()
	current, err := model.Query[models.User]().WhereEq("id", 1).First(app.Context())
	if err != nil || !current.HasVerifiedEmail() {
		t.Fatal("current address unverified", err)
	}
	app.ActingAs(&current).Get(link.RequestURI()).AssertOK()
}

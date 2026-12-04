package echo_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/assurrussa/flint/realtime"
	"github.com/assurrussa/flint/resource"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/routing"
	"go.laravel.com/session"
	"go.laravel.com/web"
)

const fixturePassword = "echo-fixture-password"

type fixtureSessions struct {
	key         string
	databaseURL string
}

type fixtureUser struct {
	ID            string
	Email         string
	Password      string
	RememberToken *string
}

func (fixtureUser) TableName() string { return "fixture_users" }

func newFixtureSessions(t *testing.T) fixtureSessions {
	t.Helper()
	return fixtureSessions{
		key:         crypt.GenerateKey(crypt.AES256CBC),
		databaseURL: "sqlite:" + filepath.Join(t.TempDir(), "echo.sqlite"),
	}
}

func initializeFixtureSessions(t *testing.T, ctx context.Context) {
	t.Helper()
	for _, schema := range []string{
		`create table if not exists fixture_users (
			id text primary key, email text not null unique, password text not null, remember_token text)`,
		`create table if not exists sessions (
			id text primary key, user_id text, ip_address text, user_agent text, payload text not null,
			last_activity timestamp not null)`,
		`create table if not exists fixture_session_refs (ref text primary key, session_id text not null)`,
	} {
		if _, err := db.Exec(ctx, schema); err != nil {
			t.Fatal(err)
		}
	}
	password, err := hash.From(ctx).Make(fixturePassword)
	if err != nil {
		t.Fatal(err)
	}
	for _, user := range []string{"anna", "boris"} {
		_, err := db.Exec(ctx, "insert into fixture_users (id, email, password) values (?, ?, ?) on conflict (id) do nothing",
			user, user+"@example.test", password)
		if err != nil {
			t.Fatal(err)
		}
	}
}

func fixtureSessionRef(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:])
}

func fixtureSessionStore(ctx context.Context) *session.DatabaseStore {
	cfg := config.From(ctx).Session
	return session.NewDatabaseStore(db.From(ctx), cfg.Table, cfg.Lifetime)
}

func readFixtureSession(ctx context.Context, ref string) (realtime.Session, error) {
	observedAt := time.Now()
	id, err := db.SelectOne[string](ctx, "select session_id from fixture_session_refs where ref = ?", ref)
	if db.IsNotFound(err) {
		return realtime.Session{}, resource.ErrForbidden
	}
	if err != nil {
		return realtime.Session{}, err
	}
	payload, err := fixtureSessionStore(ctx).Read(ctx, id)
	if err != nil {
		return realtime.Session{}, err
	}
	user, ok := session.New(id, payload).Value[string](session.UserIDKey)
	if !ok || user == "" {
		return realtime.Session{}, resource.ErrForbidden
	}
	return realtime.Session{Principal: who(user), ObservedAt: observedAt}, nil
}

func fixtureSessionRoutes(r *routing.Router, revoke func(context.Context, string) error, handleRevoke bool) {
	r.Get("/", func(r *web.Request) *web.Response {
		return web.HTML(`<meta name="csrf-token" content="` + r.Session().Token() + `">Echo compatibility fixture`)
	})
	r.Get("/whoami", func(r *web.Request) *web.Response {
		return web.JSON(auth.ID(r))
	})
	r.Post("/login", func(r *web.Request) *web.Response {
		var input struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if err := r.BindInto(&input); err != nil {
			return web.Fail(err)
		}
		if err := auth.Attempt(r, input.Email, input.Password, false); err != nil {
			return web.Fail(err)
		}
		id := r.Session().ID()
		if _, err := db.Exec(r, "insert into fixture_session_refs (ref, session_id) values (?, ?)", fixtureSessionRef(id), id); err != nil {
			return web.Fail(err)
		}
		return web.NoContent()
	})
	if handleRevoke {
		r.Post("/logout", func(r *web.Request) *web.Response {
			if auth.ID(r) == "" {
				return web.Abort(http.StatusUnauthorized)
			}
			id := r.Session().ID()
			if err := auth.Logout(r); err != nil {
				return web.Fail(err)
			}
			// StartSession also destroys this ID when it saves. End its database
			// row before sending the signal so the other replica sees the logout.
			if err := fixtureSessionStore(r).Destroy(r, id); err != nil {
				return web.Fail(err)
			}
			if err := revoke(r, fixtureSessionRef(id)); err != nil {
				return web.Fail(err)
			}
			return web.NoContent()
		})
	}
}

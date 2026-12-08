package echo_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/session"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/realtime"
	"github.com/assurrussa/flint/resource"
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

func (fixtureUser) TableName() string        { return "fixture_users" }
func (u fixtureUser) AuthIdentifier() string { return u.ID }
func (u fixtureUser) AuthPassword() string   { return u.Password }
func (u fixtureUser) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}
	return *u.RememberToken
}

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
	cfg := config.From(ctx).Session
	type sessionRow struct {
		ID           string
		Payload      string
		LastActivity time.Time
	}
	// Read the payload and idle deadline from the same row on the writer,
	// matching Laravel's database session store after a login or logout.
	row, err := db.Table(cfg.Table).On(db.From(ctx).Writer()).
		Select(cfg.Table+".id", cfg.Table+".payload", cfg.Table+".last_activity").
		Join("fixture_session_refs", cfg.Table+".id", "=", "fixture_session_refs.session_id").
		Where("fixture_session_refs.ref", "=", ref).First[sessionRow](ctx)
	if db.IsNotFound(err) {
		return realtime.Session{}, resource.ErrForbidden
	}
	if err != nil {
		return realtime.Session{}, err
	}
	expiresAt := row.LastActivity.Add(cfg.Lifetime)
	if expiresAt.Before(date.Now(ctx)) {
		return realtime.Session{}, resource.ErrForbidden
	}
	user, ok := session.New(row.ID, []byte(row.Payload)).Value[string](session.UserIDKey)
	if !ok || user == "" {
		return realtime.Session{}, resource.ErrForbidden
	}
	return realtime.Session{Principal: who(user), ObservedAt: observedAt, ExpiresAt: expiresAt}, nil
}

func TestFixtureSessionReportsIdleDeadline(t *testing.T) {
	t.Parallel()
	sessions := newFixtureSessions(t)
	client := laraveltest.New(t, laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV": "testing", "APP_KEY": sessions.key, "DATABASE_URL": sessions.databaseURL,
			"SESSION_DRIVER": "database", "BCRYPT_ROUNDS": "4",
		}),
		Drivers: []db.Driver{sqlite.Driver},
	})
	ctx := client.Context()
	initializeFixtureSessions(t, ctx)
	activity := client.FreezeSecond().Now()
	deadline := activity.Add(config.From(ctx).Session.Lifetime)
	id := session.NewID()
	ref := fixtureSessionRef(id)
	data := session.New(id, nil)
	data.Put(session.UserIDKey, "boris")
	if err := fixtureSessionStore(ctx).Write(ctx, id, data.Encode(), session.Write{}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "insert into fixture_session_refs (ref, session_id) values (?, ?)", ref, id); err != nil {
		t.Fatal(err)
	}

	client.TravelTo(deadline.Add(-time.Second))
	current, err := readFixtureSession(ctx, ref)
	if err != nil || current.Principal != who("boris") || !current.ExpiresAt.Equal(deadline) {
		t.Fatalf("read before idle expiry: got %+v, %v; want Boris until %v", current, err, deadline)
	}
	client.TravelTo(deadline.Add(time.Second))
	if _, err := readFixtureSession(ctx, ref); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("read after idle expiry: got %v, want forbidden", err)
	}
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

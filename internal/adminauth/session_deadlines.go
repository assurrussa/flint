package adminauth

import (
	"context"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/session"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	sessionAbsoluteLifetime = 24 * time.Hour
	defaultRememberDuration = 7 * 24 * time.Hour
	rememberUntilKey        = "flint.admin.remember_until"
	SSOSessionKey           = "flint.admin.sso_session"
	absoluteColumn          = "expires_at"
	idleColumn              = "idle_expires_at"
)

// RememberLocal sets a persistent cookie deadline on the newly authenticated,
// rotated session. A pending challenge never has a persistent cookie.
func RememberLocal(r *web.Request, duration time.Duration) {
	if duration == 0 {
		duration = defaultRememberDuration
	}
	r.Session().Put(rememberUntilKey, date.Now(r).Add(duration).UnixMilli())
}

func rememberedUntil(s *session.Session) time.Time {
	if ms, ok := s.Value[int64](rememberUntilKey); ok && ms > 0 {
		return time.UnixMilli(ms)
	}
	return time.Time{}
}

type sessionRow struct {
	ID                       string
	UserID                   *string
	Payload                  string
	ExpiresAt, IdleExpiresAt *int64
}

func (r sessionRow) deadline() time.Time {
	expiry := r.ExpiresAt
	if r.IdleExpiresAt != nil && (expiry == nil || *r.IdleExpiresAt < *expiry) {
		expiry = r.IdleExpiresAt
	}
	if expiry == nil {
		return time.Time{}
	}
	return time.UnixMilli(*expiry)
}

func sessionRows(ctx context.Context) *db.Query {
	return securityTableQuery(ctx, panelstore.AdminSessions)
}

func activeSessionRows(ctx context.Context) *db.Query {
	now := date.Now(ctx).UnixMilli()
	return sessionRows(ctx).WhereRaw("(expires_at IS NOT NULL OR idle_expires_at IS NOT NULL)").
		WhereRaw("(expires_at IS NULL OR expires_at > ?)", now).
		WhereRaw("(idle_expires_at IS NULL OR idle_expires_at > ?)", now)
}

func sessionByID(ctx context.Context, id string, lock bool) (sessionRow, error) {
	q := activeSessionRows(ctx).Select("id", "user_id", "payload", absoluteColumn, idleColumn).WhereEq("id", id)
	if lock {
		q = q.LockForUpdate()
	}
	return q.First[sessionRow](ctx)
}

func matchingSessionPayload(ctx context.Context, q *db.Query, ciphertext string) *db.Query {
	if db.From(ctx).Writer().Dialect() == db.MySQL {
		return q.WhereRaw("BINARY payload = ?", ciphertext)
	}
	return q.WhereEq("payload", ciphertext)
}

func collectSessions(ctx context.Context) error {
	now := date.Now(ctx).UnixMilli()
	_, err := sessionRows(ctx).WhereLe(absoluteColumn, now).OrWhereLe(idleColumn, now).
		OrWhereRaw("(expires_at IS NULL AND idle_expires_at IS NULL AND last_activity <= ?)", date.Now(ctx).Add(-sessionLifetime)).
		Delete(ctx)
	return err
}

func newSessionDeadlines(s *session.Session, now time.Time, row db.Values) {
	if expiry := rememberedUntil(s); !expiry.IsZero() {
		row[absoluteColumn] = expiry.UnixMilli()
		return
	}
	row[idleColumn] = now.Add(sessionLifetime).UnixMilli()
	if s.Exists(session.UserIDKey) && !s.Exists(SSOSessionKey) {
		row[absoluteColumn] = now.Add(sessionAbsoluteLifetime).UnixMilli()
	}
}

// ForegroundNavigation identifies document visits that count toward inactivity.
// Reconnects and programmatic polling can read a session without extending it.
func ForegroundNavigation(r *web.Request) bool {
	if r.Method != http.MethodGet || r.Header.Get("Purpose") == "prefetch" ||
		strings.Contains(r.Header.Get("Sec-Purpose"), "prefetch") || r.Header.Get("X-Inertia-Partial-Component") != "" {
		return false
	}
	switch r.Header.Get("Sec-Fetch-Mode") {
	case "navigate":
		return true
	case "":
		return !r.ExpectsJSON() || r.Header.Get("X-Inertia") != ""
	default:
		return r.Header.Get("X-Inertia") != ""
	}
}

func migrateSessionDeadlines(ctx context.Context) error {
	table := panelstore.Table(ctx, panelstore.AdminSessions)
	for _, field := range []struct{ column, index string }{{absoluteColumn, "admin_sess_exp"}, {idleColumn, "admin_sess_idle"}} {
		column := field.column
		exists, err := schema.HasColumn(ctx, table, column)
		if err != nil {
			return err
		}
		if !exists {
			if err := schema.Alter(ctx, table, func(b *schema.Blueprint) { b.BigInteger(column).Nullable() }); err != nil {
				return err
			}
		}
		index := panelstore.Table(ctx, field.index)
		exists, err = schema.HasIndex(ctx, table, index)
		if err != nil {
			return err
		}
		if !exists {
			if err := schema.Alter(ctx, table, func(b *schema.Blueprint) { b.Index(column).Name(index) }); err != nil {
				return err
			}
		}
	}
	// Existing sessions have no authenticated-at timestamp. Preserve exactly
	// their remaining two-hour window, with no sliding extension until login.
	for {
		type legacy struct {
			ID           string
			LastActivity time.Time
		}
		q := sessionRows(ctx).WhereNull(absoluteColumn).WhereNull(idleColumn)
		rows, err := q.Select("id", "last_activity").Limit(256).Get[legacy](ctx)
		if err != nil || len(rows) == 0 {
			return err
		}
		for _, row := range rows {
			if _, err := q.WhereEq("id", row.ID).Update(ctx, db.Values{
				absoluteColumn: row.LastActivity.Add(sessionLifetime).UnixMilli(),
			}); err != nil {
				return err
			}
		}
	}
}

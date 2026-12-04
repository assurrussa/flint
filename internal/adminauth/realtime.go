package adminauth

import (
	"context"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/session"

	"github.com/assurrussa/flint/internal/panelstore"
)

// ReadRealtimeSession observes the idle deadline without refreshing it.
func ReadRealtimeSession(ctx context.Context, id string) (*session.Session, time.Time, error) {
	snapshot, err := readAdminSession(ctx, id, false)
	return snapshot.current, snapshot.expires, err
}

// LockLinkSession locks the existing session during an account-link transaction.
// The caller already holds SQLite's writer lock or runs inside a row-locking
// transaction. Logout and session rotation must use the same writer database.
func LockLinkSession(ctx context.Context, id string) (*session.Session, error) {
	snapshot, err := readAdminSession(ctx, id, true)
	return snapshot.current, err
}

// RefreshRealtimeBinding replaces one value only if the encrypted session read
// before verification still matches the authoritative row. This write never
// revives a deleted session or advances its last activity time.
func RefreshRealtimeBinding[T any](
	ctx context.Context, id, key string, verify func(*session.Session) (T, error),
) (T, error) {
	var zero T
	snapshot, err := readAdminSession(ctx, id, false)
	if err != nil {
		return zero, err
	}
	verified, err := verify(snapshot.current)
	if err != nil {
		return zero, err
	}
	if !date.Now(ctx).Before(snapshot.expires) {
		return zero, ErrInvalid
	}
	snapshot.current.Put(key, verified)
	payload, err := crypt.EncryptString(ctx, string(snapshot.current.Encode()))
	if err != nil {
		return zero, err
	}
	writer := db.Writer(ctx)
	query := db.Table(panelstore.Table(ctx, panelstore.AdminSessions)).On(writer).WhereEq("id", id)
	if writer.Dialect() == db.MySQL {
		query = query.WhereRaw("BINARY payload = ?", snapshot.ciphertext)
	} else {
		query = query.WhereEq("payload", snapshot.ciphertext)
	}
	count, err := query.Update(ctx, db.Values{"payload": payload})
	if err != nil {
		return zero, err
	}
	if count != 1 {
		return zero, ErrInvalid
	}
	return verified, nil
}

type adminSessionSnapshot struct {
	current    *session.Session
	expires    time.Time
	ciphertext string
}

func readAdminSession(ctx context.Context, id string, lock bool) (adminSessionSnapshot, error) {
	if !session.ValidID(id) {
		return adminSessionSnapshot{}, ErrInvalid
	}
	type sessionRow struct {
		ID           string
		UserID       *string
		Payload      string
		LastActivity time.Time
	}
	query := db.Table(panelstore.Table(ctx, panelstore.AdminSessions)).On(db.Writer(ctx)).
		Select("id", "user_id", "payload", "last_activity").WhereEq("id", id)
	if lock {
		query = query.LockForUpdate()
	}
	row, err := query.First[sessionRow](ctx)
	if db.IsNotFound(err) {
		return adminSessionSnapshot{}, ErrInvalid
	}
	if err != nil {
		return adminSessionSnapshot{}, err
	}
	expires := row.LastActivity.Add(sessionLifetime)
	if row.ID != id || row.UserID == nil || !date.Now(ctx).Before(expires) {
		return adminSessionSnapshot{}, ErrInvalid
	}
	encrypter, err := crypt.From(ctx)
	if err != nil {
		return adminSessionSnapshot{}, err
	}
	raw, err := encrypter.DecryptString(row.Payload)
	if err != nil {
		// The old key or this payload is no longer accepted by HTTP either.
		return adminSessionSnapshot{}, ErrInvalid
	}
	current := session.New(id, []byte(raw))
	userID, ok := current.Value[string](session.UserIDKey)
	if !ok || userID != *row.UserID {
		return adminSessionSnapshot{}, ErrInvalid
	}
	return adminSessionSnapshot{current: current, expires: expires, ciphertext: row.Payload}, nil
}

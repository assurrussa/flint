package adminauth

import (
	"context"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/session"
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
	if err != nil {
		return nil, err
	}
	loaded, _ := ctx.Value(loadedSessionKey{}).(*loadedSession)
	if loaded != nil && loaded.social != nil {
		if id != loaded.id || snapshot.ciphertext != loaded.ciphertext {
			return nil, ErrInvalid
		}
		if err := loaded.social.lockProvider(ctx); err != nil {
			return nil, err
		}
	}
	return snapshot.current, nil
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
	query := matchingSessionPayload(ctx, activeSessionRows(ctx).WhereEq("id", id), snapshot.ciphertext)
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
	row, err := sessionByID(ctx, id, lock)
	if db.IsNotFound(err) {
		return adminSessionSnapshot{}, ErrInvalid
	}
	if err != nil {
		return adminSessionSnapshot{}, err
	}
	expires := row.deadline()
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

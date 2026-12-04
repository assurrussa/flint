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
	if !session.ValidID(id) {
		return nil, time.Time{}, ErrInvalid
	}
	type sessionRow struct {
		ID           string
		UserID       *string
		Payload      string
		LastActivity time.Time
	}
	row, err := db.Table(panelstore.Table(ctx, panelstore.AdminSessions)).On(db.Writer(ctx)).
		Select("id", "user_id", "payload", "last_activity").WhereEq("id", id).First[sessionRow](ctx)
	if db.IsNotFound(err) {
		return nil, time.Time{}, ErrInvalid
	}
	if err != nil {
		return nil, time.Time{}, err
	}
	expires := row.LastActivity.Add(sessionLifetime)
	if row.ID != id || row.UserID == nil || !date.Now(ctx).Before(expires) {
		return nil, time.Time{}, ErrInvalid
	}
	encrypter, err := crypt.From(ctx)
	if err != nil {
		return nil, time.Time{}, err
	}
	raw, err := encrypter.DecryptString(row.Payload)
	if err != nil {
		// The old key or this payload is no longer accepted by HTTP either.
		return nil, time.Time{}, ErrInvalid
	}
	current := session.New(id, []byte(raw))
	userID, ok := current.Value[string](session.UserIDKey)
	if !ok || userID != *row.UserID {
		return nil, time.Time{}, ErrInvalid
	}
	return current, expires, nil
}

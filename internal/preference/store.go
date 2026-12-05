// Package preference persists a versioned string preference for one account.
package preference

import (
	"context"
	"errors"
	"math"

	"go.laravel.com/db"
)

const (
	accountColumn   = "user_key"
	revisionColumn  = "revision"
	maxSaveAttempts = 16
)

// Value is a stored preference or the default at revision zero.
type Value struct {
	Value    string
	Revision int64
}

// Store identifies one account preference table owned by Flint.
type Store struct {
	Table       string
	ValueColumn string
	Default     string
}

func (s Store) read(ctx context.Context, key string) (Value, error) {
	return db.Table(s.Table).On(db.From(ctx).Writer()).Select(s.ValueColumn+" as value", revisionColumn).
		WhereEq(accountColumn, key).First[Value](ctx)
}

// Read returns the effective preference, including the default for an absent account row.
func (s Store) Read(ctx context.Context, key string) (Value, error) {
	current, err := s.read(ctx, key)
	if db.IsNotFound(err) {
		return Value{Value: s.Default}, nil
	}
	return current, err
}

// Save returns the effective preference and whether this call wrote a new revision.
func (s Store) Save(ctx context.Context, key, value string) (Value, bool, error) {
	for range maxSaveAttempts {
		if err := ctx.Err(); err != nil {
			return Value{}, false, err
		}
		current, err := s.read(ctx, key)
		absent := db.IsNotFound(err)
		if absent {
			current = Value{Value: s.Default}
		} else if err != nil {
			return Value{}, false, err
		}
		if current.Value == value {
			return current, false, nil
		}
		if current.Revision == math.MaxInt64 {
			return Value{}, false, errors.New("flint: account preference revision limit reached")
		}

		next := Value{Value: value, Revision: current.Revision + 1}
		query := db.Table(s.Table).On(db.From(ctx).Writer())
		values := db.Values{s.ValueColumn: value, revisionColumn: next.Revision}
		var affected int64
		if absent {
			values[accountColumn] = key
			affected, err = query.InsertOrIgnore(ctx, values)
		} else {
			affected, err = query.WhereEq(accountColumn, key).WhereEq(revisionColumn, current.Revision).Update(ctx, values)
		}
		if err != nil {
			return Value{}, false, err
		}
		if affected != 0 {
			return next, true, nil
		}
		// Another writer won the insert or revision comparison. Re-read its value.
	}
	return Value{}, false, errors.New("flint: account preference changed concurrently too many times")
}

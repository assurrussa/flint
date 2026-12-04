// Package adminauth owns Flint's independent administrator authentication.
package adminauth

import (
	"context"
	"fmt"
	"net/mail"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/hash"

	"github.com/assurrussa/flint/internal/panelstore"
)

const maxEmailBytes = 254

// Account is an administrator in Flint's own catalog.
type Account struct {
	ID              int64
	Email           string
	SecurityVersion int64
}

type credentials struct {
	ID              int64
	Email           string
	PasswordHash    string
	SecurityVersion int64
}

// Find loads a current administrator from the writer connection.
func Find(ctx context.Context, id int64) (Account, error) {
	return db.Table(panelstore.Table(ctx, panelstore.AdminAccounts)).On(db.Writer(ctx)).
		Select("id", "email", "security_version").WhereEq("id", id).First[Account](ctx)
}

// Authenticate verifies a valid email and password against Flint's own catalog.
func Authenticate(ctx context.Context, email, password string) (Account, bool, error) {
	email, valid := canonicalEmail(email)
	if !valid || password == "" || len(password) > hash.MaxBytes {
		return Account{}, false, nil
	}

	record, err := db.Table(panelstore.Table(ctx, panelstore.AdminAccounts)).On(db.Writer(ctx)).
		Select("id", "email", "password_hash", "security_version").WhereEq("email", email).First[credentials](ctx)
	if err != nil && !db.IsNotFound(err) {
		return Account{}, false, fmt.Errorf("flint: load administrator credentials: %w", err)
	}

	// Some database collations match different spellings. Authenticate only
	// against the exact canonical address and give other matches dummy hash work.
	if record.Email != email {
		record = credentials{}
	}
	if !hash.From(ctx).CheckLogin(password, record.PasswordHash) {
		return Account{}, false, nil
	}

	return Account{ID: record.ID, Email: record.Email, SecurityVersion: record.SecurityVersion}, true, nil
}

func canonicalEmail(raw string) (string, bool) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if len(email) > maxEmailBytes {
		return "", false
	}
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email {
		return "", false
	}

	return email, true
}

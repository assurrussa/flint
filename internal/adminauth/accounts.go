// Package adminauth owns Flint's independent administrator authentication.
package adminauth

import (
	"context"
	"fmt"
	"net/mail"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panelstore"
)

const maxEmailBytes = 254

// Account is an administrator in Flint's own catalog.
type Account struct {
	ID              int64
	Email           string
	DisplayName     string
	SecurityVersion int64
	EmailRequired   bool
	VerifiedEmail   string
}

func (a Account) sameSecurityState(other Account) bool {
	return a.ID == other.ID && a.Email == other.Email && a.SecurityVersion == other.SecurityVersion
}

type credentials struct {
	ID              int64
	Email           string
	PasswordHash    string
	DisplayName     string
	SecurityVersion int64
	EmailRequired   bool
	VerifiedEmail   string
}

// Find loads a current administrator from the writer connection.
func Find(ctx context.Context, id int64) (Account, error) {
	return db.Table(panelstore.Table(ctx, panelstore.AdminAccounts)).On(db.From(ctx).Writer()).
		Select("id", "email", "display_name", "security_version", emailRequiredField, verifiedEmailField).
		WhereNull("deleted_at").WhereEq("id", id).First[Account](ctx)
}

// Authenticate verifies a valid email and password against Flint's own catalog.
func Authenticate(ctx context.Context, email, password string) (Account, bool, error) {
	email, valid := canonicalEmail(email)
	if !valid || password == "" || len(password) > hash.MaxBytes {
		return Account{}, false, nil
	}

	record, err := db.Table(panelstore.Table(ctx, panelstore.AdminAccounts)).On(db.From(ctx).Writer()).
		Select("id", "email", "password_hash", "display_name", "security_version", emailRequiredField, verifiedEmailField).
		WhereNull("deleted_at").WhereEq("email", email).First[credentials](ctx)
	if err != nil && !db.IsNotFound(err) {
		return Account{}, false, fmt.Errorf("flint: load administrator credentials: %w", err)
	}

	// Some database collations match different spellings. Authenticate only
	// against the exact canonical address and give other matches dummy hash work.
	if record.Email != email {
		record = credentials{}
	}
	hasher := hash.From(ctx)
	if !hasher.CheckLogin(password, record.PasswordHash) {
		return Account{}, false, nil
	}

	if hasher.NeedsRehash(record.PasswordHash) {
		digest, err := hasher.Make(password)
		if err != nil {
			return Account{}, false, err
		}
		written, err := replacePasswordHash(ctx, record, digest)
		if err != nil || !written {
			return Account{}, false, err
		}
	}

	return Account{
		EmailRequired: record.EmailRequired, VerifiedEmail: record.VerifiedEmail,
		ID: record.ID, Email: record.Email, DisplayName: record.DisplayName, SecurityVersion: record.SecurityVersion,
	}, true, nil
}

// A cost upgrade never changes the security version or revives a deleted
// account. A concurrent credential write wins and requires a fresh attempt.
func replacePasswordHash(ctx context.Context, record credentials, digest string) (bool, error) {
	n, err := securityTableQuery(ctx, panelstore.AdminAccounts).
		WhereEq("id", record.ID).WhereNull("deleted_at").
		WhereEq("security_version", record.SecurityVersion).
		WhereEq(accountPasswordHashField, record.PasswordHash).
		Update(ctx, db.Values{accountPasswordHashField: digest})
	return n == 1, err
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

var ProfileMigration = db.Migration{Name: "2026_12_05_010030_flint_admin_display_name", Run: func(ctx context.Context) error {
	table := panelstore.Table(ctx, panelstore.AdminAccounts)
	if exists, err := schema.HasColumn(ctx, table, "display_name"); err != nil || exists {
		return err
	}
	return schema.Alter(ctx, table, func(b *schema.Blueprint) {
		b.String("display_name").Length(120).Default("")
	})
}}

func UpdateDisplayName(ctx context.Context, account Account, name string) error {
	if account.DisplayName == name {
		return nil
	}
	count, err := securityTableQuery(ctx, panelstore.AdminAccounts).
		WhereEq("id", account.ID).WhereEq("security_version", account.SecurityVersion).WhereEq("display_name", account.DisplayName).
		Update(ctx, db.Values{"display_name": name})
	if err == nil && count != 1 {
		return ErrInvalid
	}
	return err
}

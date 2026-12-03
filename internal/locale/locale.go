// Package locale stores the language selected by a Flint account.
package locale

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/preference"
)

const tableName = "flint_user_locale"

var accountLocale = preference.Store{Table: tableName, ValueColumn: "locale", Default: "en"}

type Preference struct {
	Locale   string `json:"locale"`
	Revision string `json:"localeRevision"`
}

// Migration creates the locale store for installations that enable the module.
var Migration = db.Migration{
	Name: "2026_12_03_120002_create_flint_user_locale_table",
	Run:  migrate,
}

func migrate(ctx context.Context) error {
	exists, err := schema.HasTable(ctx, tableName)
	if err != nil || exists {
		return err
	}
	return schema.Create(ctx, tableName, func(table *schema.Blueprint) {
		table.String("user_key").Length(2 * sha256.Size).Primary()
		table.String("locale").Length(2)
		table.BigInteger("revision")
	})
}

func Valid(language string) bool {
	return language == "en" || language == "ru"
}

func Read(ctx context.Context, userID string) (Preference, error) {
	if userID == "" {
		return Preference{Locale: accountLocale.Default, Revision: "0"}, nil
	}
	current, err := accountLocale.Read(ctx, accountKey(userID))
	if err != nil {
		return Preference{}, fmt.Errorf("read Flint user locale: %w", err)
	}

	return Preference{Locale: current.Value, Revision: strconv.FormatInt(current.Revision, 10)}, nil
}

// Save returns the effective language and whether it changed.
func Save(ctx context.Context, userID, language string) (Preference, bool, error) {
	if userID == "" || !Valid(language) {
		return Preference{}, false, errors.New("flint: saving a locale requires an account and a supported language")
	}
	saved, changed, err := accountLocale.Save(ctx, accountKey(userID), language)
	if err != nil {
		return Preference{}, false, fmt.Errorf("save Flint locale: %w", err)
	}

	return Preference{Locale: saved.Value, Revision: strconv.FormatInt(saved.Revision, 10)}, changed, nil
}

func accountKey(userID string) string {
	sum := sha256.Sum256([]byte(userID))
	return hex.EncodeToString(sum[:])
}

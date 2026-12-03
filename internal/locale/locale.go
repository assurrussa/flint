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
)

const tableName = "flint_user_locale"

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
		return defaultPreference(), nil
	}
	return readByKey(ctx, accountKey(userID))
}

func Save(ctx context.Context, userID, language string) (Preference, error) {
	if userID == "" || !Valid(language) {
		return Preference{}, errors.New("flint: saving a locale requires an account and a supported language")
	}
	key := accountKey(userID)
	return db.TransactionValue(ctx, func(ctx context.Context) (Preference, error) {
		_, err := db.Table(tableName).UpsertSet(ctx,
			[]db.Values{{"user_key": key, "locale": language, "revision": 1}},
			[]string{"user_key"},
			db.Values{"locale": language, "revision": db.Raw(tableName + ".revision + 1")},
		)
		if err != nil {
			return Preference{}, fmt.Errorf("save Flint locale: %w", err)
		}
		return readByKey(ctx, key)
	})
}

func defaultPreference() Preference {
	return Preference{Locale: "en", Revision: "0"}
}

func readByKey(ctx context.Context, key string) (Preference, error) {
	type row struct {
		Locale   string
		Revision int64
	}
	saved, err := db.Table(tableName).On(db.Writer(ctx)).Select("locale", "revision").
		WhereEq("user_key", key).First[row](ctx)
	if db.IsNotFound(err) {
		return defaultPreference(), nil
	}
	if err != nil {
		return Preference{}, fmt.Errorf("read Flint locale: %w", err)
	}

	return Preference{Locale: saved.Locale, Revision: strconv.FormatInt(saved.Revision, 10)}, nil
}

func accountKey(userID string) string {
	sum := sha256.Sum256([]byte(userID))
	return hex.EncodeToString(sum[:])
}

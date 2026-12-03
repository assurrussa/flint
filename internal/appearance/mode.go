package appearance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"

	"go.laravel.com/db"
)

const (
	modeTable  = "flint_user_appearance"
	userColumn = "user_key"
	modeColumn = "mode"
)

// Preference carries the personal mode and its decimal revision.
type Preference struct {
	Mode         string `json:"mode"`
	ModeRevision string `json:"modeRevision"`
}

// DefaultPreference follows the current device’s color scheme.
func DefaultPreference() Preference {
	return Preference{Mode: "system", ModeRevision: "0"}
}

type preferenceRow struct {
	Mode     string
	Revision int64
}

// ReadMode retrieves the preference for the authenticated user.
func ReadMode(ctx context.Context, userID string) (Preference, error) {
	if userID == "" {
		return DefaultPreference(), nil
	}

	return readModeByKey(ctx, userKey(userID))
}

func readModeByKey(ctx context.Context, key string) (Preference, error) {
	row, err := db.Table(modeTable).On(db.Writer(ctx)).Select(modeColumn, revisionColumn).
		WhereEq(userColumn, key).First[preferenceRow](ctx)
	if db.IsNotFound(err) {
		return DefaultPreference(), nil
	}
	if err != nil {
		return Preference{}, fmt.Errorf("read Flint user appearance: %w", err)
	}

	return Preference{Mode: row.Mode, ModeRevision: strconv.FormatInt(row.Revision, 10)}, nil
}

// SaveMode persists the user's mode and returns its newly committed revision.
func SaveMode(ctx context.Context, userID, mode string) (Preference, error) {
	if userID == "" {
		return Preference{}, errors.New("flint: user appearance requires an authenticated user")
	}

	switch mode {
	case "system", "light", "dark":
	default:
		return Preference{}, &ValidationError{Fields: map[string]string{modeColumn: "Choose system, light, or dark."}}
	}

	key := userKey(userID)

	return db.TransactionValue(ctx, func(ctx context.Context) (Preference, error) {
		_, err := db.Table(modeTable).UpsertSet(ctx,
			[]db.Values{{userColumn: key, modeColumn: mode, revisionColumn: firstRevision}},
			[]string{userColumn},
			db.Values{modeColumn: mode, revisionColumn: db.Raw(modeTable + "." + revisionColumn + " + 1")},
		)
		if err != nil {
			return Preference{}, fmt.Errorf("save Flint user appearance: %w", err)
		}

		return readModeByKey(ctx, key)
	})
}

// Hash the exact identifier so database collations cannot merge two account IDs
// that differ only in case or accent.
func userKey(userID string) string {
	sum := sha256.Sum256([]byte(userID))

	return hex.EncodeToString(sum[:])
}

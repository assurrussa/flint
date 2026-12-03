package appearance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"

	"github.com/assurrussa/flint/internal/preference"
)

const (
	modeTable  = "flint_user_appearance"
	userColumn = "user_key"
	modeColumn = "mode"
)

var accountMode = preference.Store{Table: modeTable, ValueColumn: modeColumn, Default: "system"}

// Preference carries the personal mode and its decimal revision.
type Preference struct {
	Mode         string `json:"mode"`
	ModeRevision string `json:"modeRevision"`
}

// DefaultPreference follows the current device’s color scheme.
func DefaultPreference() Preference {
	return Preference{Mode: accountMode.Default, ModeRevision: "0"}
}

// ReadMode retrieves the preference for the authenticated user.
func ReadMode(ctx context.Context, userID string) (Preference, error) {
	if userID == "" {
		return DefaultPreference(), nil
	}
	current, err := accountMode.Read(ctx, userKey(userID))
	if err != nil {
		return Preference{}, fmt.Errorf("read Flint user appearance: %w", err)
	}

	return Preference{Mode: current.Value, ModeRevision: strconv.FormatInt(current.Revision, 10)}, nil
}

// SaveMode returns the effective mode and whether it changed.
func SaveMode(ctx context.Context, userID, mode string) (Preference, bool, error) {
	if userID == "" {
		return Preference{}, false, errors.New("flint: user appearance requires an authenticated user")
	}

	switch mode {
	case "system", "light", "dark":
	default:
		return Preference{}, false, &ValidationError{Fields: map[string]string{modeColumn: "Choose system, light, or dark."}}
	}

	saved, changed, err := accountMode.Save(ctx, userKey(userID), mode)
	if err != nil {
		return Preference{}, false, fmt.Errorf("save Flint user appearance: %w", err)
	}

	return Preference{Mode: saved.Value, ModeRevision: strconv.FormatInt(saved.Revision, 10)}, changed, nil
}

// Hash the exact identifier so database collations cannot merge two account IDs
// that differ only in case or accent.
func userKey(userID string) string {
	sum := sha256.Sum256([]byte(userID))

	return hex.EncodeToString(sum[:])
}

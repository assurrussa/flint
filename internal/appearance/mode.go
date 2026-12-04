package appearance

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/preference"
)

const (
	userColumn = "user_key"
	modeColumn = "mode"
)

const defaultMode = "system"

func modeStore(ctx context.Context) preference.Store {
	return preference.Store{Table: panelstore.Table(ctx, panelstore.PersonalTheme), ValueColumn: modeColumn, Default: defaultMode}
}

// Preference carries the personal mode and its decimal revision.
type Preference struct {
	Mode         string `json:"mode"`
	ModeRevision string `json:"modeRevision"`
}

// DefaultPreference follows the current device’s color scheme.
func DefaultPreference() Preference {
	return Preference{Mode: defaultMode, ModeRevision: "0"}
}

// ReadMode retrieves the preference for the authenticated user.
func ReadMode(ctx context.Context, key string) (Preference, error) {
	if key == "" {
		return DefaultPreference(), nil
	}
	current, err := modeStore(ctx).Read(ctx, key)
	if err != nil {
		return Preference{}, fmt.Errorf("read Flint user appearance: %w", err)
	}

	return Preference{Mode: current.Value, ModeRevision: strconv.FormatInt(current.Revision, 10)}, nil
}

// SaveMode returns the effective mode and whether it changed.
func SaveMode(ctx context.Context, key, mode string) (Preference, bool, error) {
	if key == "" {
		return Preference{}, false, errors.New("flint: user appearance requires an authenticated user")
	}

	switch mode {
	case "system", lightMode, darkMode:
	default:
		return Preference{}, false, &ValidationError{Fields: map[string]string{modeColumn: "Choose system, light, or dark."}}
	}

	saved, changed, err := modeStore(ctx).Save(ctx, key, mode)
	if err != nil {
		return Preference{}, false, fmt.Errorf("save Flint user appearance: %w", err)
	}

	return Preference{Mode: saved.Value, ModeRevision: strconv.FormatInt(saved.Revision, 10)}, changed, nil
}

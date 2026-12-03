// Package appearance stores the Flint panel's project and user preferences.
package appearance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"

	"go.laravel.com/db"
)

const (
	projectTable   = "flint_appearance"
	projectID      = 1
	firstRevision  = 1
	defaultPalette = "ocean"

	idColumn        = "id"
	paletteColumn   = "palette"
	fillColumn      = "fill"
	startColumn     = "start_color"
	endColumn       = "end_color"
	revisionColumn  = "revision"
	overridesColumn = "theme_overrides"

	fillPalette  = "palette"
	fillSolid    = "solid"
	fillGradient = "gradient"
)

// Project is the shared appearance configuration and its decimal revision.
type Project struct {
	Palette  string     `json:"palette"`
	Fill     string     `json:"fill"`
	Start    string     `json:"start"`
	End      string     `json:"end"`
	Revision string     `json:"revision"`
	Light    *ModeTheme `json:"light,omitempty"`
	Dark     *ModeTheme `json:"dark,omitempty"`
}

// DefaultProject returns the initial appearance, independent of storage.
func DefaultProject() Project {
	return Project{
		Palette:  defaultPalette,
		Fill:     fillPalette,
		Revision: strconv.FormatInt(firstRevision, 10),
	}
}

type projectRow struct {
	Palette   string
	Fill      string
	Start     string `db:"start_color"`
	End       string `db:"end_color"`
	Revision  int64
	Overrides sql.NullString `db:"theme_overrides"`
}

// ValidationError contains field-indexed errors for an invalid preference.
type ValidationError struct {
	Fields map[string]string
}

func (*ValidationError) Error() string { return "invalid appearance settings" }

// ConflictError contains the current project when a revision is stale.
type ConflictError struct {
	Current Project
}

func (*ConflictError) Error() string { return "project appearance has changed" }

// ReadProject retrieves the project appearance from the writer connection.
func ReadProject(ctx context.Context) (Project, error) {
	row, err := db.Table(projectTable).On(db.Writer(ctx)).
		Select(paletteColumn, fillColumn, startColumn, endColumn, revisionColumn, overridesColumn).
		WhereEq(idColumn, projectID).First[projectRow](ctx)
	if err != nil {
		return Project{}, fmt.Errorf("read Flint project appearance: %w", err)
	}

	var overrides themeOverrides
	if row.Overrides.Valid {
		if err := json.Unmarshal([]byte(row.Overrides.String), &overrides); err != nil {
			return Project{}, fmt.Errorf("decode Flint theme overrides: %w", err)
		}
	}

	return Project{
		Palette:  row.Palette,
		Fill:     row.Fill,
		Start:    row.Start,
		End:      row.End,
		Revision: strconv.FormatInt(row.Revision, 10),
		Light:    overrides.Light,
		Dark:     overrides.Dark,
	}, nil
}

// SaveProject atomically replaces the project appearance if its revision is
// current. A stale revision returns the latest stored appearance.
func SaveProject(ctx context.Context, input Project) (Project, error) {
	input, revision, err := validateProject(input)
	if err != nil {
		return Project{}, err
	}

	if revision == math.MaxInt64 {
		return Project{}, errors.New("flint: appearance revision limit reached")
	}

	input, err = preserveModes(ctx, input)
	if err != nil {
		return Project{}, err
	}
	input.Light = normalizeMode(input.Light)
	input.Dark = normalizeMode(input.Dark)
	overrides, err := encodeOverrides(input)
	if err != nil {
		return Project{}, err
	}

	next := revision + 1
	changed, err := db.Table(projectTable).WhereEq(idColumn, projectID).WhereEq(revisionColumn, revision).
		Update(ctx, db.Values{
			paletteColumn:   input.Palette,
			fillColumn:      input.Fill,
			startColumn:     input.Start,
			endColumn:       input.End,
			revisionColumn:  next,
			overridesColumn: overrides,
		})
	if err != nil {
		return Project{}, fmt.Errorf("save Flint project appearance: %w", err)
	}

	if changed == 0 {
		current, err := ReadProject(ctx)
		if err != nil {
			return Project{}, err
		}

		return Project{}, &ConflictError{Current: current}
	}

	input.Revision = strconv.FormatInt(next, 10)

	return input, nil
}

// Old clients only send the palette and button fields. Preserve unspecified
// modes from the same revision that the update will compare and swap.
func preserveModes(ctx context.Context, input Project) (Project, error) {
	if input.Light != nil && input.Dark != nil {
		return input, nil
	}
	current, err := ReadProject(ctx)
	if err != nil {
		return Project{}, err
	}
	if current.Revision != input.Revision {
		return Project{}, &ConflictError{Current: current}
	}
	if input.Light == nil {
		input.Light = current.Light
	}
	if input.Dark == nil {
		input.Dark = current.Dark
	}

	return input, nil
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func validateProject(input Project) (Project, int64, error) {
	fields := make(map[string]string)
	switch input.Palette {
	case defaultPalette, "graphite", "emerald", "violet", "mono":
	default:
		fields[paletteColumn] = "Choose a supported palette."
	}

	switch input.Fill {
	case fillPalette, fillSolid, fillGradient:
	default:
		fields[fillColumn] = "Choose a supported button fill."
	}

	validateStops(fields, "", input.Fill, input.Start, input.End)
	validateMode(fields, "light.", input.Light)
	validateMode(fields, "dark.", input.Dark)

	revision, err := strconv.ParseInt(input.Revision, 10, 64)
	if err != nil || revision < 1 || strconv.FormatInt(revision, 10) != input.Revision {
		fields[revisionColumn] = "Provide a valid appearance revision."
	}
	if len(fields) > 0 {
		return Project{}, 0, &ValidationError{Fields: fields}
	}

	input.Start, input.End = normalizeStops(input.Fill, input.Start, input.End)

	return input, revision, nil
}

func validColor(value string, required bool) bool {
	return (value == "" && !required) || hexColor.MatchString(value)
}

// Package appearance stores the Flint panel's project and user preferences.
package appearance

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"

	"go.laravel.com/db"

	api "github.com/assurrussa/flint/appearance"
	"github.com/assurrussa/flint/internal/appearance/project"
	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	projectID = 1

	idColumn        = "id"
	paletteColumn   = "palette"
	fillColumn      = "fill"
	startColumn     = "start_color"
	endColumn       = "end_color"
	revisionColumn  = "revision"
	overridesColumn = "theme_overrides"
)

type (
	Project         = api.Project
	ModeTheme       = api.ModeTheme
	Background      = api.Background
	ValidationError = api.ValidationError
	ConflictError   = api.ConflictError
)

// DefaultProject returns the initial appearance, independent of storage.
func DefaultProject() Project {
	return project.Default()
}

type projectRow struct {
	Palette   string
	Fill      string
	Start     string `db:"start_color"`
	End       string `db:"end_color"`
	Revision  int64
	Overrides sql.NullString `db:"theme_overrides"`
}

// ProjectStore stores the project appearance on the Laravel database writer.
type ProjectStore struct{}

// Read retrieves the project appearance from the writer connection.
func (ProjectStore) Read(ctx context.Context) (Project, error) {
	row, err := db.Table(panelstore.Table(ctx, panelstore.ProjectAppearance)).On(db.Writer(ctx)).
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

// CompareAndSwap installs the new appearance only at the expected revision.
func (ProjectStore) CompareAndSwap(ctx context.Context, expectedRevision, nextRevision int64, next Project) (bool, error) {
	overrides, err := encodeOverrides(next)
	if err != nil {
		return false, err
	}

	changed, err := db.Table(panelstore.Table(ctx, panelstore.ProjectAppearance)).On(db.Writer(ctx)).
		WhereEq(idColumn, projectID).WhereEq(revisionColumn, expectedRevision).
		Update(ctx, db.Values{
			paletteColumn:   next.Palette,
			fillColumn:      next.Fill,
			startColumn:     next.Start,
			endColumn:       next.End,
			revisionColumn:  nextRevision,
			overridesColumn: overrides,
		})
	if err != nil {
		return false, fmt.Errorf("save Flint project appearance: %w", err)
	}

	return changed != 0, nil
}

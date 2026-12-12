package appearance

import (
	"database/sql"
	"encoding/json"
	"fmt"

	api "github.com/assurrussa/flint/appearance"
)

type themeOverrides struct {
	Design *api.Design `json:"design,omitempty"`
	Light  *ModeTheme  `json:"light,omitempty"`
	Dark   *ModeTheme  `json:"dark,omitempty"`
}

func encodeOverrides(project Project) (sql.NullString, error) {
	if project.Design == nil && project.Light == nil && project.Dark == nil {
		return sql.NullString{}, nil
	}
	data, err := json.Marshal(themeOverrides{Design: project.Design, Light: project.Light, Dark: project.Dark})
	if err != nil {
		return sql.NullString{}, fmt.Errorf("encode Flint theme overrides: %w", err)
	}

	return sql.NullString{String: string(data), Valid: true}, nil
}

package appearance

import (
	"database/sql"
	"encoding/json"
	"fmt"
)

type themeOverrides struct {
	Light *ModeTheme `json:"light,omitempty"`
	Dark  *ModeTheme `json:"dark,omitempty"`
}

func encodeOverrides(project Project) (sql.NullString, error) {
	if project.Light == nil && project.Dark == nil {
		return sql.NullString{}, nil
	}
	data, err := json.Marshal(themeOverrides{Light: project.Light, Dark: project.Dark})
	if err != nil {
		return sql.NullString{}, fmt.Errorf("encode Flint theme overrides: %w", err)
	}

	return sql.NullString{String: string(data), Valid: true}, nil
}

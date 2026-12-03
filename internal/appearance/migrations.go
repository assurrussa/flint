package appearance

import (
	"context"
	"crypto/sha256"

	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/appearance/project"
	"github.com/assurrussa/flint/internal/panelstore"
)

// ProjectMigration is registered by the project appearance module.
var ProjectMigration = db.Migration{Name: "2026_12_03_120000_create_flint_appearance_table", Run: migrateProject}

// ModeMigration is registered by the personal theme module.
var ModeMigration = db.Migration{Name: "2026_12_03_120001_create_flint_user_appearance_table", Run: migrateUser}

// ThemeOverridesMigration adds custom colors while preserving earlier project settings.
var ThemeOverridesMigration = db.Migration{Name: "2026_12_03_120003_add_flint_theme_overrides", Run: migrateThemeOverrides}

func migrateThemeOverrides(ctx context.Context) error {
	tableName := panelstore.Table(ctx, panelstore.ProjectAppearance)
	exists, err := schema.HasColumn(ctx, tableName, overridesColumn)
	if err != nil || exists {
		return err
	}

	return schema.Alter(ctx, tableName, func(table *schema.Blueprint) {
		table.Text(overridesColumn).Nullable()
	})
}

func migrateProject(ctx context.Context) error {
	tableName := panelstore.Table(ctx, panelstore.ProjectAppearance)
	// MySQL DDL can survive a failed migration. Reuse the created table when
	// retrying, then insert the default row without changing existing settings.
	exists, err := schema.HasTable(ctx, tableName)
	if err != nil {
		return err
	}

	if !exists {
		if err := schema.Create(ctx, tableName, func(table *schema.Blueprint) {
			table.Integer(idColumn).Primary()
			table.String(paletteColumn).Length(16)
			table.String(fillColumn).Length(16)
			table.String(startColumn).Length(7)
			table.String(endColumn).Length(7)
			table.BigInteger(revisionColumn)
		}); err != nil {
			return err
		}
	}

	initial := project.Default()
	_, err = db.Table(tableName).Upsert(ctx, []db.Values{{
		idColumn:       projectID,
		paletteColumn:  initial.Palette,
		fillColumn:     initial.Fill,
		startColumn:    initial.Start,
		endColumn:      initial.End,
		revisionColumn: project.FirstRevision,
	}}, []string{idColumn}, []string{})

	return err
}

func migrateUser(ctx context.Context) error {
	tableName := panelstore.Table(ctx, panelstore.PersonalTheme)
	exists, err := schema.HasTable(ctx, tableName)
	if err != nil || exists {
		return err
	}

	return schema.Create(ctx, tableName, func(table *schema.Blueprint) {
		table.String(userColumn).Length(2 * sha256.Size).Primary()
		table.String(modeColumn).Length(6)
		table.BigInteger(revisionColumn)
	})
}

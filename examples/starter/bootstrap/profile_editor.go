package bootstrap

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/adminauth"
	"github.com/assurrussa/flint/examples/starter/database/migrations"
	"github.com/assurrussa/flint/profile"
	"github.com/assurrussa/flint/resource"
)

const (
	profileEditorOption = "FLINT_DEMO_PROFILE_EDITOR"
	profileDetailsTable = "demo_profile_details"
	accountColumn       = "account_key"
	patronymicField     = "patronymic"
	jobTitleField       = "job_title"
)

func configureProfileEditor(env *config.Env, independent bool, independentCfg *adminauth.Config) []db.Migration {
	if !env.Bool(profileEditorOption, false) {
		return nil
	}
	if independent {
		independentCfg.Profile = demoProfileEditor(true)
	}
	return []db.Migration{migrations.ProfileDetails()}
}

func demoProfileEditor(independent bool) *profile.Editor {
	fields := []profile.Field{
		{Key: patronymicField, Label: "Patronymic", Labels: map[string]string{"ru": "Отчество"}},
		{Key: jobTitleField, Label: "Job title", Labels: map[string]string{"ru": "Должность"}},
	}
	// Independent accounts already have a display name managed by Flint.
	if !independent {
		fields = append([]profile.Field{
			{Key: demoCatalogNameKey, Label: "Display name", Labels: map[string]string{"ru": "Отображаемое имя"}},
		}, fields...)
	}
	return &profile.Editor{
		Fields: fields,
		Load: func(ctx context.Context, actor flint.Principal) (profile.Values, error) {
			values, err := profileValues(ctx, actor)
			if independent {
				delete(values, demoCatalogNameKey)
			}
			return values, err
		},
		Validate: validateProfileValues,
		Save:     saveProfileValues,
	}
}

// Both of the starter's account catalogues use numeric subjects.
func profileAccountKey(actor flint.Principal) string {
	return actor.Namespace + ":" + actor.Subject
}

func editableHostIdentity(r *web.Request) (profile.Identity, error) {
	identity, err := profileIdentity(r)
	if err != nil {
		return identity, err
	}
	actor, ok := flint.PrincipalFrom(r.Context())
	if !ok {
		return identity, resource.ErrForbidden
	}
	// Only the public display name belongs in the panel-wide account menu.
	row, err := db.Table(profileDetailsTable).Select(demoCatalogNameKey).WhereEq(accountColumn, profileAccountKey(actor)).
		First[struct{ Name string }](db.Writer(r.Context()))
	if db.IsNotFound(err) {
		return identity, nil
	}
	if row.Name != "" {
		identity.Name = row.Name
	}
	return identity, err
}

func profileValues(ctx context.Context, actor flint.Principal) (profile.Values, error) {
	type details struct{ Name, Patronymic, JobTitle string }
	row, err := db.Table(profileDetailsTable).Select(demoCatalogNameKey, patronymicField, jobTitleField).
		WhereEq(accountColumn, profileAccountKey(actor)).First[details](db.Writer(ctx))
	if err != nil && !db.IsNotFound(err) {
		return nil, err
	}
	return profile.Values{demoCatalogNameKey: row.Name, patronymicField: row.Patronymic, jobTitleField: row.JobTitle}, nil
}

func validateProfileValues(ctx context.Context, _ flint.Principal, values profile.Values) (map[string]string, error) {
	message := "Use up to 100 characters on a single line."
	if flint.ActionLocale(ctx) == "ru" {
		message = "Укажите до 100 символов без переноса строки."
	}
	problems := make(map[string]string)
	for field := range values {
		input, ok := values.String(field)
		if !ok {
			continue
		}
		trimmed := strings.TrimSpace(input)
		values[field] = trimmed
		if utf8.RuneCountInString(trimmed) > 100 || strings.IndexFunc(input, unicode.IsControl) >= 0 {
			problems[field] = message
		}
	}
	return problems, nil
}

func saveProfileValues(ctx context.Context, actor flint.Principal, values profile.Values) (bool, error) {
	save := func(tx context.Context) (bool, error) {
		current, err := profileValues(tx, actor)
		if err != nil {
			return false, err
		}
		// Preserve values omitted by the caller, including on concurrent partial updates.
		changes := db.Values{}
		for key, curVal := range current {
			if !values.Has(key) {
				continue
			}
			next, _ := values.String(key)
			if next != curVal {
				changes[key] = next
			}
		}
		if len(changes) == 0 {
			return false, nil
		}
		changes[accountColumn] = profileAccountKey(actor)
		_, err = db.Table(profileDetailsTable).Upsert(tx, []db.Values{changes}, []string{accountColumn}, nil)
		return err == nil, err
	}
	if db.InTransaction(ctx) {
		return save(ctx)
	}
	return db.TransactionValue(ctx, save)
}

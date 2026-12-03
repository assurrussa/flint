package main_test

import (
	"net/http"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/examples/starter/policies"
)

func TestIndependentPreferenceModules(t *testing.T) {
	const localeTable = "flint_user_locale"
	const modeTable = "flint_user_appearance"
	const projectTable = "flint_appearance"
	const localeURL = "/admin/locale"

	options := bootstrap.Options(config.NewEnv(map[string]string{
		"APP_KEY":        crypt.GenerateKey(crypt.AES256CBC),
		"APP_ENV":        "testing",
		"DATABASE_URL":   "sqlite:" + filepath.Join(t.TempDir(), "preferences.sqlite"),
		"SESSION_DRIVER": "memory",
	}))
	cfg := flint.Config{Authorize: policies.Panel}
	options.Packages[0] = flint.NewWithModules(cfg, flint.PersonalTheme())
	theme := laraveltest.New(t, options)
	theme.Command("migrate --force").AssertSuccessful()
	assertTable(t, theme, modeTable, true)
	assertTable(t, theme, localeTable, false)
	assertTable(t, theme, projectTable, false)

	account := &models.User{ID: 5, Admin: true}
	theme.ActingAs(account).PostJSON(modeURL, map[string]string{"mode": "dark"}).AssertOK()
	theme.ActingAs(account).PostJSON(localeURL, map[string]string{"locale": "ru"}).AssertStatus(http.StatusNotFound)

	options.Packages[0] = flint.NewWithModules(cfg, flint.Locale())
	language := laraveltest.New(t, options)
	language.Command("migrate --force").AssertSuccessful()
	assertTable(t, language, localeTable, true)
	language.ActingAs(account).PostJSON(localeURL, map[string]string{"locale": "ru"}).AssertOK().AssertSee(`"feedbackMessages"`)
	language.ActingAs(account).Get("/admin").AssertOK().AssertProp("locale", "ru").AssertSee("lang=\"ru\"")
	language.ActingAs(account).PostJSON(modeURL, map[string]string{"mode": "light"}).AssertStatus(http.StatusNotFound)

	options.Packages[0] = flint.NewWithModules(cfg, flint.PersonalTheme(), flint.Locale())
	upgraded := laraveltest.New(t, options)
	upgraded.Command("migrate --force").AssertSuccessful()
	upgraded.ActingAs(account).Get("/admin").AssertOK().
		AssertProp("appearance.mode", "dark").AssertProp("locale", "ru")
	upgraded.ActingAs(account).WithHeader("X-Flint-Feedback-Catalog", "inertia").
		PostJSON(localeURL, map[string]string{"locale": "en"}).AssertOK().
		AssertJSONPath("notification.type", "success").AssertJSONPath("syncWarning.type", "warning").
		AssertDontSee(`"feedbackMessages"`)
}

func assertTable(t *testing.T, client *laraveltest.Client, name string, want bool) {
	t.Helper()
	exists, err := schema.HasTable(client.Context(), name)
	if err != nil || exists != want {
		t.Fatalf("table %s exists=%t, err=%v, want exists=%t", name, exists, err, want)
	}
}

func TestPersonalSettingsDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres", "mysql"} {
		t.Run(dialect, func(t *testing.T) {
			client := databaseConsumer(t, dialect)
			account := models.User{ID: time.Now().UnixNano(), Admin: true}
			session := client.ActingAs(&account)
			const localeURL = "/admin/locale"
			session.PostJSON(localeURL, map[string]string{"locale": "de"}).AssertStatus(http.StatusUnprocessableEntity)
			session.PostJSON(localeURL, map[string]string{"locale": "en"}).AssertOK().
				AssertJSONPath("localeRevision", "0").AssertDontSee(`"notification"`)
			assertSamePreferenceRace(t, client, &account, localeURL, "locale", "ru", "localeRevision", "1")
			session.Get("/admin").AssertProp("locale", "ru").AssertProp("localeRevision", "1")
			session.WithHeader("X-Flint-Feedback-Catalog", "inertia").PostJSON(localeURL, map[string]string{"locale": "ru"}).
				AssertOK().AssertJSONPath("localeRevision", "1").AssertJSONPath("syncWarning.type", "warning").
				AssertDontSee(`"notification"`).AssertDontSee(`"feedbackMessages"`)
			assertSamePreferenceRace(t, client, &account, localeURL, "locale", "en", "localeRevision", "2")
			client.ActingAs(&models.User{ID: account.ID + 1, Admin: true}).Get("/admin").AssertProp("locale", "en")

			session.PostJSON(modeURL, map[string]string{"mode": "system"}).AssertOK().
				AssertJSONPath("modeRevision", "0").AssertDontSee(`"notification"`)
			assertSamePreferenceRace(t, client, &account, modeURL, "mode", "dark", "modeRevision", "1")
			session.Get("/admin").AssertProp("appearance.mode", "dark").AssertProp("appearance.modeRevision", "1")
			session.PostJSON(modeURL, map[string]string{"mode": "dark"}).AssertOK().
				AssertJSONPath("modeRevision", "1").AssertDontSee(`"notification"`)
			assertSamePreferenceRace(t, client, &account, modeURL, "mode", "system", "modeRevision", "2")
		})
	}
}

func assertSamePreferenceRace(
	t *testing.T, client *laraveltest.Client, account *models.User, url, field, value, revisionField, revision string,
) {
	t.Helper()

	var writes sync.WaitGroup
	notices := make(chan bool, 2)
	for range cap(notices) {
		writes.Go(func() {
			result := client.ActingAs(account).PostJSON(url, map[string]string{field: value}).AssertOK().
				AssertJSONPath(field, value).AssertJSONPath(revisionField, revision).JSON[struct {
				Notification *struct {
					Type string `json:"type"`
				} `json:"notification"`
			}]()
			notices <- result.Notification != nil && result.Notification.Type == "success"
		})
	}
	writes.Wait()
	close(notices)
	var successes int
	for notice := range notices {
		if notice {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("parallel writes to %s returned %d success notifications, want 1", field, successes)
	}
}

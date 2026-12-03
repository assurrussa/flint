package main_test

import (
	"net/http"
	"path/filepath"
	"strconv"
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

func TestLocaleDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres", "mysql"} {
		t.Run(dialect, func(t *testing.T) {
			client := databaseConsumer(t, dialect)
			account := models.User{ID: time.Now().UnixNano(), Admin: true}
			session := client.ActingAs(&account)
			session.Get("/admin").AssertProp("locale", "en").AssertProp("localeRevision", "0")
			session.PostJSON("/admin/locale", map[string]string{"locale": "de"}).
				AssertStatus(http.StatusUnprocessableEntity)

			type preference struct {
				Locale   string `json:"locale"`
				Revision string `json:"localeRevision"`
			}
			var writes sync.WaitGroup
			results := make(chan preference, 2)
			for _, language := range []string{"ru", "en"} {
				writes.Go(func() {
					results <- client.ActingAs(&account).PostJSON("/admin/locale", map[string]string{"locale": language}).
						AssertOK().JSON[preference]()
				})
			}
			writes.Wait()
			close(results)
			localesByRevision := make(map[string]string)
			for result := range results {
				localesByRevision[result.Revision] = result.Locale
			}
			for _, revision := range []int{1, 2} {
				if localesByRevision[strconv.Itoa(revision)] == "" {
					t.Fatalf("missing revision %d after parallel writes: %v", revision, localesByRevision)
				}
			}
			session.Get("/admin").AssertProp("locale", localesByRevision["2"]).AssertProp("localeRevision", "2")
			client.ActingAs(&models.User{ID: account.ID + 1, Admin: true}).Get("/admin").AssertProp("locale", "en")
		})
	}
}

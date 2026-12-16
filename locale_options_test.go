package flint_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/internal/panelweb"
)

func TestLocaleOptionsCustomLanguagesAndMessages(t *testing.T) {
	options := flint.LocaleOptions{
		Default: "en",
		Supported: []flint.LocaleSpec{
			{Code: "en", Label: "English", ShortLabel: "EN", Dir: "ltr"},
			{Code: "ru", Label: "Русский", ShortLabel: "RU", Dir: "ltr"},
			{Code: "de", Label: "Deutsch", ShortLabel: "DE", Dir: "ltr"},
			{Code: "pt-BR", Label: "Português (Brasil)", ShortLabel: "PT", Dir: "ltr"},
			{Code: "ar", Label: "العربية", ShortLabel: "AR", Dir: "rtl"},
		},
		Messages: map[string]map[string]string{
			"de": {
				"Save":                                  "Speichern",
				"Error":                                 "Fehler",
				"The operation could not be completed.": "Der Vorgang konnte nicht abgeschlossen werden.",
			},
			"pt": {
				"Save": "Guardar",
			},
			"pt-BR": {
				"Save": "Salvar",
			},
		},
	}
	client := newSettingsClient(t, flint.Dashboard(), flint.Settings(), flint.Locale(options))
	client.Command("migrate --force").AssertSuccessful()

	client.Get("/admin").AssertOK().AssertInertia("Flint/Dashboard").
		AssertProp("locale", "en").
		AssertProp("locales.0.code", "en").
		AssertProp("locales.2.code", "de").
		AssertProp("locales.3.code", "pt-BR").
		AssertProp("locales.4.dir", "rtl")

	// Save a regional BCP-47 locale (tests >2-char storage and custom validation).
	client.PostJSON("/admin/locale", map[string]string{"locale": "pt-BR"}).AssertOK().
		AssertJSONPath("locale", "pt-BR").
		AssertJSONPath("localeRevision", "1")

	client.Get("/admin").AssertOK().AssertInertia("Flint/Dashboard").
		AssertProp("locale", "pt-BR").
		AssertProp("localeMessages.Save", "Salvar")

	// Switch to German and verify server-translated feedback catalog.
	deResp := client.PostJSON("/admin/locale", map[string]string{"locale": "de"}).AssertOK().
		AssertJSONPath("locale", "de")
	var payload struct {
		FeedbackMessages map[string]panelweb.Notification `json:"feedbackMessages"`
	}
	if err := json.Unmarshal([]byte(deResp.Body), &payload); err != nil {
		t.Fatalf("decode locale response: %v", err)
	}
	notice := payload.FeedbackMessages["The operation could not be completed."]
	if notice.Title != "Fehler" || notice.Message != "Der Vorgang konnte nicht abgeschlossen werden." {
		t.Fatalf("unexpected German notice: %+v", notice)
	}

	// Unsupported locale fails with 422 and accurate error wording.
	client.PostJSON("/admin/locale", map[string]string{"locale": "fr"}).
		AssertStatus(http.StatusUnprocessableEntity).
		AssertJSONPath("message", "Choose a supported language.")
}

func TestLocaleOptionsFallbackWhenStoredLocaleRemoved(t *testing.T) {
	first := flint.LocaleOptions{
		Supported: []flint.LocaleSpec{
			{Code: "en", Label: "English"},
			{Code: "de", Label: "Deutsch"},
		},
	}
	client := newSettingsClient(t, flint.Dashboard(), flint.Locale(first))
	client.Command("migrate --force").AssertSuccessful()
	client.PostJSON("/admin/locale", map[string]string{"locale": "de"}).AssertOK()

	// Simulate an installation where a stored locale was later removed from Supported.
	if _, err := db.Table("flint_user_locale").Update(client.Context(), map[string]any{"locale": "es"}); err != nil {
		t.Fatalf("update stored locale: %v", err)
	}
	client.Get("/admin").AssertOK().AssertInertia("Flint/Dashboard").AssertProp("locale", "en")
}

func TestLocaleOptionsValidationErrors(t *testing.T) {
	cases := []struct {
		name    string
		wantErr string
		modules []flint.Module
	}{
		{
			name:    "too many options",
			wantErr: "at most one Options value",
			modules: []flint.Module{flint.Locale(flint.LocaleOptions{}, flint.LocaleOptions{})},
		},
		{
			name:    "invalid locale code",
			wantErr: "invalid locale code",
			modules: []flint.Module{flint.Locale(flint.LocaleOptions{
				Supported: []flint.LocaleSpec{{Code: "bad locale!", Label: "Bad"}},
			})},
		},
		{
			name:    "duplicate locale code ignoring case",
			wantErr: "duplicate locale code",
			modules: []flint.Module{flint.Locale(flint.LocaleOptions{
				Supported: []flint.LocaleSpec{
					{Code: "pt-BR", Label: "Portuguese"},
					{Code: "pt-br", Label: "Portuguese duplicate"},
				},
			})},
		},
		{
			name:    "missing label",
			wantErr: "requires a label",
			modules: []flint.Module{flint.Locale(flint.LocaleOptions{
				Supported: []flint.LocaleSpec{{Code: "de", Label: "   "}},
			})},
		},
		{
			name:    "invalid dir",
			wantErr: "invalid dir",
			modules: []flint.Module{flint.Locale(flint.LocaleOptions{
				Supported: []flint.LocaleSpec{{Code: "ar", Label: "Arabic", Dir: "vertical"}},
			})},
		},
		{
			name:    "default not in supported",
			wantErr: "not in supported locales",
			modules: []flint.Module{flint.Locale(flint.LocaleOptions{
				Default:   "fr",
				Supported: []flint.LocaleSpec{{Code: "de", Label: "Deutsch"}},
			})},
		},
		{
			name:    "invalid messages key",
			wantErr: "invalid locale messages key",
			modules: []flint.Module{flint.Locale(flint.LocaleOptions{
				Messages: map[string]map[string]string{"not valid": {"Save": "x"}},
			})},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertStartupError(t, flint.New(panelConfig(), tc.modules...), tc.wantErr)
		})
	}
}

func TestNoticeLocaleAcceptsBCP47Header(t *testing.T) {
	httpReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/admin", http.NoBody)
	httpReq.Header.Set("X-Flint-Locale", "pt-BR")
	req := web.NewRequest(httpReq)
	if got := panelweb.NoticeLocale(req); got != "pt-BR" {
		t.Fatalf("NoticeLocale = %q, want %q", got, "pt-BR")
	}

	badHTTP := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/admin", http.NoBody)
	badHTTP.Header.Set("X-Flint-Locale", "invalid locale!")
	badReq := web.NewRequest(badHTTP)
	if got := panelweb.NoticeLocale(badReq); got != "en" {
		t.Fatalf("NoticeLocale(invalid) = %q, want %q", got, "en")
	}
}

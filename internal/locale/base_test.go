package locale_test

import (
	"testing"

	"github.com/assurrussa/flint/internal/locale"
)

func TestRegionalPreferenceAndOverrides(t *testing.T) {
	for code, want := range map[string]string{
		"ru-RU": "ru", "RU-kz": "ru", "en-US": "en", "ru_foo": "", "ru-": "", "ru/../../en": "",
	} {
		if got := locale.Base(code); got != want {
			t.Errorf("Base(%q)=%q, want %q", code, got, want)
		}
	}
	options := locale.Options{Messages: map[string]map[string]string{
		"ru": {"Send": "Отправить", "Save": "Сохранить"}, "ru-kz": {"Save": "Записать"},
	}}
	first := options.MessagesFor("ru-KZ")
	if first["Save"] != "Записать" || first["Send"] != "Отправить" {
		t.Fatal(first)
	}
	first["Save"] = "private"
	if options.MessagesFor("ru")["Save"] != "Сохранить" || len(options.MessagesFor("en")) != 0 {
		t.Fatal("preferences were shared")
	}
}

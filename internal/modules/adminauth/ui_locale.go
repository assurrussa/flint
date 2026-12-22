package adminauth

import (
	_ "embed"
	"encoding/json"

	"github.com/assurrussa/flint/internal/locale"
)

//go:embed auth.ru.json
var authRussianJSON []byte

var authRussian = func() map[string]string {
	var messages map[string]string
	if err := json.Unmarshal(authRussianJSON, &messages); err != nil {
		panic("flint: invalid embedded Russian authentication catalog: " + err.Error())
	}
	return messages
}()

// Text translates embedded account forms using the resolved UI language.
func Text(lang, text string) string {
	if locale.Base(lang) == "ru" {
		if translated, ok := authRussian[text]; ok {
			return translated
		}
	}
	return text
}

package flint

import (
	_ "embed"
	"encoding/json"
)

//go:embed views/auth.ru.json
var authRussianJSON []byte

var authRussian = func() map[string]string {
	var messages map[string]string
	if err := json.Unmarshal(authRussianJSON, &messages); err != nil {
		panic("flint: invalid embedded Russian authentication catalog: " + err.Error())
	}
	return messages
}()

// authText translates embedded account forms using the resolved UI language.
func authText(lang, text string) string {
	if lang == "ru" {
		if translated, ok := authRussian[text]; ok {
			return translated
		}
	}
	return text
}

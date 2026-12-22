package resource

// TranslationColumns maps public field keys and locales to host-owned model
// columns. The first locale uses the field's original column.
type TranslationColumns struct {
	Locales []string
	Column  func(field, locale string) string
}

// Translation describes a single text field's content languages. It never
// changes the staff member's interface locale.
type Translation struct {
	Fallback string
	Required []string
}

// TranslationInput describes a second language input. Fallback is a public
// form key, never a SQL column or an instruction to persist a default.
type TranslationInput struct {
	Source         string `json:"source"`
	SourceLocale   string `json:"sourceLocale"`
	FallbackLocale string `json:"fallbackLocale,omitempty"`
	Locale         string `json:"locale"`
	Fallback       string `json:"fallback,omitempty"`
}

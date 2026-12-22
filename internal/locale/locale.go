// Package locale stores the language selected by a Flint account.
package locale

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/preference"
)

const (
	defaultLocale   = "en"
	maxLocaleLength = 32
)

// Spec describes one selectable panel language.
type Spec struct {
	Code       string `json:"code"`
	Label      string `json:"label"`
	ShortLabel string `json:"shortLabel,omitempty"`
	Dir        string `json:"dir,omitempty"`
}

// Options configures supported panel languages and optional server-shared translations.
type Options struct {
	Default   string
	Supported []Spec
	Messages  map[string]map[string]string
}

// Preference is a persisted per-account language selection and its monotonic revision.
type Preference struct {
	Locale   string `json:"locale"`
	Revision string `json:"localeRevision"`
}

// DefaultSupported returns Flint's built-in English and Russian locale definitions.
func DefaultSupported() []Spec {
	return []Spec{
		{Code: "en", Label: "English", ShortLabel: "EN"},
		{Code: "ru", Label: "Русский", ShortLabel: "RU"},
	}
}

func localeStore(ctx context.Context, fallback string) preference.Store {
	if fallback == "" {
		fallback = defaultLocale
	}
	return preference.Store{
		Table:       panelstore.Table(ctx, panelstore.Locale),
		ValueColumn: "locale",
		Default:     fallback,
	}
}

// Migration creates the locale store for installations that enable the module.
var Migration = db.Migration{
	Name: "2026_12_03_120002_create_flint_user_locale_table",
	Run:  migrate,
}

// WidenMigration widens the locale column to accept BCP-47 language tags on existing non-SQLite tables.
var WidenMigration = db.Migration{
	Name: "2026_12_16_120000_widen_flint_user_locale_column",
	Run:  widenMigrate,
}

func migrate(ctx context.Context) error {
	tableName := panelstore.Table(ctx, panelstore.Locale)
	exists, err := schema.HasTable(ctx, tableName)
	if err != nil || exists {
		return err
	}
	return schema.Create(ctx, tableName, func(table *schema.Blueprint) {
		table.String("user_key").Length(2 * sha256.Size).Primary()
		table.String("locale").Length(maxLocaleLength)
		table.BigInteger("revision")
	})
}

func widenMigrate(ctx context.Context) error {
	if db.From(ctx).Dialect() == db.SQLite {
		return nil
	}
	tableName := panelstore.Table(ctx, panelstore.Locale)
	exists, err := schema.HasTable(ctx, tableName)
	if err != nil || !exists {
		return err
	}
	return schema.Alter(ctx, tableName, func(table *schema.Blueprint) {
		table.String("locale").Length(maxLocaleLength).Change()
	})
}

// Valid reports whether language is one of Flint's built-in languages.
func Valid(language string) bool {
	return language == "en" || language == "ru"
}

// ValidCode reports whether code is a syntactically valid BCP-47-like language tag.
func ValidCode(code string) bool {
	if code == "" || len(code) > maxLocaleLength {
		return false
	}
	parts := strings.Split(code, "-")
	if len(parts) > 4 {
		return false
	}
	if !isASCIILetters(parts[0], 2, 8) {
		return false
	}
	for _, sub := range parts[1:] {
		if !isASCIIAlnum(sub, 1, 8) {
			return false
		}
	}
	return true
}

func isASCIILetters(s string, minLen, maxLen int) bool {
	if len(s) < minLen || len(s) > maxLen {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
			return false
		}
	}
	return true
}

func isASCIIAlnum(s string, minLen, maxLen int) bool {
	if len(s) < minLen || len(s) > maxLen {
		return false
	}
	for i := range len(s) {
		c := s[i]
		isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		if !isLetter && !isDigit {
			return false
		}
	}
	return true
}

// NormalizeOptions validates and copies locale options, applying defaults where omitted.
func NormalizeOptions(options Options) (Options, error) {
	supported := options.Supported
	if len(supported) == 0 {
		supported = DefaultSupported()
	}
	normalized := make([]Spec, 0, len(supported))
	seen := make(map[string]struct{}, len(supported))
	for _, raw := range supported {
		spec, err := normalizeSpec(raw, seen)
		if err != nil {
			return Options{}, err
		}
		normalized = append(normalized, spec)
	}
	def, err := resolveDefault(options.Default, normalized)
	if err != nil {
		return Options{}, err
	}
	messages, err := normalizeMessages(options.Messages)
	if err != nil {
		return Options{}, err
	}
	return Options{Default: def, Supported: normalized, Messages: messages}, nil
}

func normalizeSpec(raw Spec, seen map[string]struct{}) (Spec, error) {
	code := strings.TrimSpace(raw.Code)
	if !ValidCode(code) {
		return Spec{}, fmt.Errorf("flint: invalid locale code %q", raw.Code)
	}
	lower := strings.ToLower(code)
	if _, duplicate := seen[lower]; duplicate {
		return Spec{}, fmt.Errorf("flint: duplicate locale code %q", code)
	}
	seen[lower] = struct{}{}
	label := strings.TrimSpace(raw.Label)
	if label == "" {
		return Spec{}, fmt.Errorf("flint: locale %q requires a label", code)
	}
	dir := strings.TrimSpace(raw.Dir)
	if dir != "" && dir != "ltr" && dir != "rtl" {
		return Spec{}, fmt.Errorf("flint: locale %q has invalid dir %q", code, raw.Dir)
	}
	return Spec{
		Code:       code,
		Label:      label,
		ShortLabel: strings.TrimSpace(raw.ShortLabel),
		Dir:        dir,
	}, nil
}

func resolveDefault(requested string, supported []Spec) (string, error) {
	def := strings.TrimSpace(requested)
	if def == "" {
		for _, spec := range supported {
			if spec.Code == defaultLocale {
				return defaultLocale, nil
			}
		}
		return supported[0].Code, nil
	}
	for _, spec := range supported {
		if spec.Code == def {
			return spec.Code, nil
		}
	}
	return "", fmt.Errorf("flint: default locale %q is not in supported locales", def)
}

func normalizeMessages(input map[string]map[string]string) (map[string]map[string]string, error) {
	out := make(map[string]map[string]string, len(input))
	if len(input) == 0 {
		return out, nil
	}
	for rawCode, dict := range input {
		code := strings.TrimSpace(rawCode)
		if !ValidCode(code) {
			return nil, fmt.Errorf("flint: invalid locale messages key %q", rawCode)
		}
		key := strings.ToLower(code)
		if out[key] == nil {
			out[key] = make(map[string]string, len(dict))
		}
		maps.Copy(out[key], dict)
	}
	return out, nil
}

// Contains reports whether language is declared in o.Supported.
func (o Options) Contains(language string) bool {
	return slices.ContainsFunc(o.Supported, func(spec Spec) bool {
		return spec.Code == language
	})
}

// IsDefaultOnly reports whether only Flint's built-in en/ru locales are configured.
func (o Options) IsDefaultOnly() bool {
	if len(o.Supported) != 2 {
		return false
	}
	return o.Contains("en") && o.Contains("ru")
}

// Base resolves a valid regional tag without changing the saved preference.
// Guest callers must separately restrict the result to a supported language.
func Base(code string) string {
	if !ValidCode(code) {
		return ""
	}
	base, _, _ := strings.Cut(code, "-")
	return strings.ToLower(base)
}

// MessagesFor returns a merged translation dictionary for language (base tag + exact tag).
func (o Options) MessagesFor(language string) map[string]string {
	merged := make(map[string]string)
	if len(o.Messages) == 0 {
		return merged
	}
	key := strings.ToLower(strings.TrimSpace(language))
	if base, _, ok := strings.Cut(key, "-"); ok {
		maps.Copy(merged, o.Messages[base])
	}
	maps.Copy(merged, o.Messages[key])
	return merged
}

// Read loads the account's locale preference using Flint's default en/ru options.
func Read(ctx context.Context, key string) (Preference, error) {
	defaults, _ := NormalizeOptions(Options{})
	return ReadWithOptions(ctx, key, defaults)
}

// ReadWithOptions loads the account's locale preference and falls back to options.Default
// if the stored language is no longer supported.
func ReadWithOptions(ctx context.Context, key string, options Options) (Preference, error) {
	fallback := options.Default
	if fallback == "" {
		fallback = defaultLocale
	}
	if key == "" {
		return Preference{Locale: fallback, Revision: "0"}, nil
	}
	current, err := localeStore(ctx, fallback).Read(ctx, key)
	if err != nil {
		return Preference{}, fmt.Errorf("read Flint user locale: %w", err)
	}
	effective := current.Value
	if len(options.Supported) > 0 && !options.Contains(effective) {
		effective = fallback
	}
	return Preference{Locale: effective, Revision: strconv.FormatInt(current.Revision, 10)}, nil
}

// Save stores a built-in language (en or ru) and returns whether it changed.
func Save(ctx context.Context, key, language string) (Preference, bool, error) {
	defaults, _ := NormalizeOptions(Options{})
	return SaveWithOptions(ctx, key, language, defaults)
}

// SaveWithOptions stores a configured language and returns the effective preference and whether it changed.
func SaveWithOptions(ctx context.Context, key, language string, options Options) (Preference, bool, error) {
	if key == "" || !options.Contains(language) {
		return Preference{}, false, errors.New("flint: saving a locale requires an account and a supported language")
	}
	saved, changed, err := localeStore(ctx, options.Default).Save(ctx, key, language)
	if err != nil {
		return Preference{}, false, fmt.Errorf("save Flint locale: %w", err)
	}
	return Preference{Locale: saved.Value, Revision: strconv.FormatInt(saved.Revision, 10)}, changed, nil
}

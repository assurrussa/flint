// Package commands implements Flint's Artisan CLI code generators and diagnostics.
package commands

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

type entityName struct {
	Pascal        string
	Snake         string
	Kebab         string
	PluralKebab   string
	PluralSnake   string
	Title         string
	PluralTitle   string
	ComponentPath string
	RoutePath     string
	ModuleID      string
}

const (
	// ClientReact identifies the React client stack.
	ClientReact = "react"
	// ClientVue identifies the Vue client stack.
	ClientVue = "vue"

	argName = "NAME"
)

var goKeywords = map[string]struct{}{
	"break": {}, "case": {}, "chan": {}, "const": {}, "continue": {},
	"default": {}, "defer": {}, "else": {}, "fallthrough": {}, "for": {},
	"func": {}, "go": {}, "goto": {}, "if": {}, "import": {},
	"interface": {}, "map": {}, "package": {}, "range": {}, "return": {},
	"select": {}, "struct": {}, "switch": {}, "type": {}, "var": {},
}

func parseEntityName(raw string) (entityName, error) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return entityName{}, errors.New("flint: name is required")
	}
	segments := strings.Split(cleaned, "/")
	pathParts := make([]string, 0, len(segments))
	kebabParts := make([]string, 0, len(segments))
	var leafWords []string

	for _, rawSegment := range segments {
		seg := strings.TrimSpace(rawSegment)
		if seg == "" || seg == "." || seg == ".." {
			return entityName{}, fmt.Errorf("flint: invalid name %q", raw)
		}
		words, err := splitWords(seg)
		if err != nil || len(words) == 0 {
			return entityName{}, fmt.Errorf("flint: invalid name %q", raw)
		}
		pathParts = append(pathParts, joinPascal(words))
		kebabParts = append(kebabParts, strings.Join(words, "-"))
		leafWords = words
	}

	pascal := joinPascal(leafWords)
	if !isGoIdentifier(pascal) || isGoKeyword(strings.ToLower(pascal)) {
		return entityName{}, fmt.Errorf("flint: %q does not produce a valid Go identifier", raw)
	}

	pluralWords := append([]string(nil), leafWords...)
	pluralWords[len(pluralWords)-1] = pluralize(pluralWords[len(pluralWords)-1])

	return entityName{
		Pascal:        pascal,
		Snake:         strings.Join(leafWords, "_"),
		Kebab:         strings.Join(leafWords, "-"),
		PluralKebab:   strings.Join(pluralWords, "-"),
		PluralSnake:   strings.Join(pluralWords, "_"),
		Title:         joinTitle(leafWords),
		PluralTitle:   joinTitle(pluralWords),
		ComponentPath: strings.Join(pathParts, "/"),
		RoutePath:     "/" + strings.Join(kebabParts, "/"),
		ModuleID:      "app." + strings.Join(kebabParts, "-"),
	}, nil
}

func splitWords(segment string) ([]string, error) {
	runes := []rune(segment)
	var words []string
	var current []rune

	flush := func() {
		if len(current) > 0 {
			words = append(words, strings.ToLower(string(current)))
			current = current[:0]
		}
	}

	for i, r := range runes {
		switch {
		case r == '_' || r == '-' || r == ' ':
			flush()
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if len(current) > 0 && isWordBoundary(runes, i) {
				flush()
			}
			current = append(current, r)
		default:
			return nil, fmt.Errorf("unsupported character %q", r)
		}
	}
	flush()

	if len(words) == 0 || !unicode.IsLetter(rune(words[0][0])) {
		return nil, errors.New("must begin with a letter")
	}
	return words, nil
}

func isWordBoundary(runes []rune, index int) bool {
	curr := runes[index]
	prev := runes[index-1]
	if !unicode.IsUpper(curr) {
		return false
	}
	if unicode.IsLower(prev) || unicode.IsDigit(prev) {
		return true
	}
	return index+1 < len(runes) && unicode.IsLower(runes[index+1])
}

func joinPascal(words []string) string {
	parts := make([]string, 0, len(words))
	for _, w := range words {
		if w == "" {
			continue
		}
		parts = append(parts, string(unicode.ToUpper(rune(w[0])))+w[1:])
	}
	return strings.Join(parts, "")
}

func joinTitle(words []string) string {
	parts := make([]string, 0, len(words))
	for i, w := range words {
		if i == 0 && w != "" {
			parts = append(parts, string(unicode.ToUpper(rune(w[0])))+w[1:])
			continue
		}
		parts = append(parts, w)
	}
	return strings.Join(parts, " ")
}

func pluralize(word string) string {
	if word == "" {
		return word
	}
	if strings.HasSuffix(word, "s") || strings.HasSuffix(word, "x") ||
		strings.HasSuffix(word, "z") || strings.HasSuffix(word, "ch") || strings.HasSuffix(word, "sh") {
		return word + "es"
	}
	if strings.HasSuffix(word, "y") && len(word) > 1 {
		prev := word[len(word)-2]
		if !strings.ContainsRune("aeiou", rune(prev)) {
			return word[:len(word)-1] + "ies"
		}
	}
	return word + "s"
}

func resolveClient(flagValue, fallback string) (string, error) {
	chosen := strings.TrimSpace(flagValue)
	if chosen == "" {
		chosen = strings.TrimSpace(fallback)
	}
	if chosen == "" {
		chosen = ClientReact
	}
	if chosen != ClientReact && chosen != ClientVue {
		return "", fmt.Errorf("flint: unsupported client %q (expected %q or %q)", chosen, ClientReact, ClientVue)
	}
	return chosen, nil
}

func resolvePackageName(dir, flagPkg string) (string, error) {
	pkg := strings.TrimSpace(flagPkg)
	if pkg == "" {
		base := filepath.Base(filepath.Clean(dir))
		pkg = strings.ToLower(strings.ReplaceAll(base, "-", "_"))
		if pkg == "" || pkg == "." || pkg == string(filepath.Separator) || !isValidGoPackage(pkg) {
			pkg = "panel"
		}
	}
	if !isValidGoPackage(pkg) {
		return "", fmt.Errorf("flint: invalid Go package name %q", pkg)
	}
	return pkg, nil
}

func isValidGoPackage(name string) bool {
	return name != "_" && isGoIdentifier(name) && !isGoKeyword(name)
}

func isGoIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 && !unicode.IsLetter(r) && r != '_' {
			return false
		}
		if i > 0 && !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return false
		}
	}
	return true
}

func isGoKeyword(s string) bool {
	_, ok := goKeywords[s]
	return ok
}

func writeGeneratedFile(dir, relPath string, data []byte, force bool) (string, error) {
	cleanDir := filepath.Clean(dir)
	if cleanDir == "" {
		cleanDir = "."
	}
	if err := os.MkdirAll(cleanDir, 0o750); err != nil {
		return "", fmt.Errorf("flint: create directory %s: %w", cleanDir, err)
	}

	root, err := os.OpenRoot(cleanDir)
	if err != nil {
		return "", fmt.Errorf("flint: open target directory %s: %w", cleanDir, err)
	}
	defer root.Close()

	cleanRel := filepath.ToSlash(filepath.Clean(relPath))
	if sub := filepath.Dir(cleanRel); sub != "." && sub != "" {
		if err := root.MkdirAll(sub, 0o750); err != nil {
			return "", fmt.Errorf("flint: create subdirectory %s: %w", sub, err)
		}
	}

	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if force {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	fullPath := filepath.Join(cleanDir, filepath.FromSlash(cleanRel))
	file, err := root.OpenFile(cleanRel, flags, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return "", fmt.Errorf("flint: %s already exists (pass --force to overwrite)", fullPath)
	}
	if err != nil {
		return "", fmt.Errorf("flint: open %s: %w", fullPath, err)
	}

	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return "", fmt.Errorf("flint: write %s: %w", fullPath, err)
	}
	return fullPath, nil
}

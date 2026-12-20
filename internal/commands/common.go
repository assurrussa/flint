// Package commands implements Flint's Artisan CLI code generators and diagnostics.
package commands

import (
	"crypto/rand"
	"errors"
	"fmt"
	"go/build"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

var sqlIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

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

// Use Go's own filename rules with no target selected. A name like AbTest or
// ReportWindows must produce ordinary source on every platform.
func goSourceName(stem string) string {
	ctx := build.Context{OpenFile: func(string) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader("package generated")), nil
	}}
	if ok, err := ctx.MatchFile("", stem+".go"); err != nil || !ok || strings.HasSuffix(stem, "_test") {
		// Snake joins words with single underscores, so AbTestFlint stays distinct.
		return stem + "__flint.go"
	}
	return stem + ".go"
}

type generatedFile struct {
	dir, name string
	data      []byte
}

func (f generatedFile) path() string { return filepath.Join(f.dir, f.name) }

func (f generatedFile) openRoot() (*os.Root, error) {
	cleanDir := filepath.Clean(f.dir)
	if err := os.MkdirAll(cleanDir, 0o750); err != nil {
		return nil, fmt.Errorf("flint: create directory %s: %w", cleanDir, err)
	}
	root, err := os.OpenRoot(cleanDir)
	if err != nil {
		return nil, fmt.Errorf("flint: open target directory %s: %w", cleanDir, err)
	}
	if sub := filepath.Dir(f.name); sub != "." {
		if err := root.MkdirAll(sub, 0o750); err != nil {
			_ = root.Close()
			return nil, fmt.Errorf("flint: create subdirectory %s: %w", sub, err)
		}
	}
	return root, nil
}

func (f generatedFile) backup(root *os.Root, force bool) (string, error) {
	if !force {
		return "", nil
	}
	info, err := root.Lstat(f.name)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("flint: inspect %s: %w", f.path(), err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("flint: refusing to replace non-regular file %s", f.path())
	}
	name := filepath.Join(filepath.Dir(f.name), ".flint-backup-"+rand.Text())
	if err := root.Rename(f.name, name); err != nil {
		return "", fmt.Errorf("flint: back up %s: %w", f.path(), err)
	}
	return name, nil
}

// Check all destinations before creating any files. The actual writes still
// use O_EXCL and verify backup candidates in case the filesystem changed.
func writeGeneratedFiles(force bool, files ...generatedFile) error {
	for _, target := range files {
		if err := target.check(force); err != nil {
			return err
		}
	}
	return commitGeneratedFiles(force, files)
}

func (f generatedFile) check(force bool) error {
	root, err := os.OpenRoot(f.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("flint: inspect directory %s: %w", f.dir, err)
	}
	defer root.Close()
	info, err := root.Lstat(f.name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("flint: inspect %s: %w", f.path(), err)
	}
	if !force {
		return fmt.Errorf("flint: %s already exists (pass --force to overwrite)", f.path())
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("flint: refusing to replace non-regular file %s", f.path())
	}
	return nil
}

// Keep previous files until all components have been written. On failure
// remove only files created by this call, then restore originals.
func commitGeneratedFiles(force bool, files []generatedFile) (failure error) {
	if len(files) == 0 {
		return nil
	}
	target := files[0]
	root, err := target.openRoot()
	if err != nil {
		return err
	}
	defer root.Close()
	backup, err := target.backup(root, force)
	if err != nil {
		return err
	}
	if backup != "" {
		defer func() {
			if failure != nil {
				failure = errors.Join(failure, root.Rename(backup, target.name))
			} else {
				_ = root.Remove(backup)
			}
		}()
	}
	file, err := root.OpenFile(target.name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("flint: %s already exists (pass --force to overwrite)", target.path())
	}
	if err != nil {
		return fmt.Errorf("flint: open %s: %w", target.path(), err)
	}
	defer func() {
		if failure != nil {
			failure = errors.Join(failure, root.Remove(target.name))
		}
	}()
	_, writeErr := file.Write(target.data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return fmt.Errorf("flint: write %s: %w", target.path(), err)
	}
	return commitGeneratedFiles(force, files[1:])
}

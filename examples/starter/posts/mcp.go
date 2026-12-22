package posts

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"
)

// AuthorKey isolates posts even when a site and panel use the same subject.
func AuthorKey(namespace, subject string) string {
	if namespace == "" || subject == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(namespace + "\x00" + subject))
	return hex.EncodeToString(sum[:])
}

func ValidTitle(title string) bool {
	return strings.TrimSpace(title) != "" && utf8.ValidString(title) && utf8.RuneCountInString(title) <= 255 &&
		!strings.ContainsRune(title, 0)
}

// Rename leaves the body, attached tags and every other field untouched.
func Rename(ctx context.Context, target Target, title string) error {
	if !ValidTitle(title) {
		return errConflict
	}
	return change(ctx, target, false, db.Values{titleColumn: title})
}

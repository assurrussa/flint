package panelweb

import (
	"context"
	"regexp"
	"strings"

	"github.com/assurrussa/flint/internal/accesscheck"
)

type basePathKey struct{}

var basePathPattern = regexp.MustCompile(`^(/[A-Za-z0-9_-]+)+$`)

func ValidBasePath(base string) bool {
	return base == "/" || basePathPattern.MatchString(base)
}

func WithBasePath(ctx context.Context, base string) context.Context {
	return context.WithValue(ctx, basePathKey{}, base)
}

func BasePath(ctx context.Context) string {
	base, _ := ctx.Value(basePathKey{}).(string)
	if base == "" {
		return PanelPath
	}
	return base
}

// URL joins a panel-relative path without creating a scheme-relative URL.
func URL(base, path string) string {
	if path == "" || path == "/" {
		return base
	}
	return strings.TrimSuffix(base, "/") + path
}

// MutationURL publishes an already-authorized action only when this request
// may mutate. The handler must still enforce authorization on submission.
func MutationURL(ctx context.Context, url string) string {
	if !accesscheck.AllowsMutation(ctx) {
		return ""
	}
	return url
}

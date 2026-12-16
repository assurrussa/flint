package flint

import (
	"github.com/assurrussa/flint/internal/panelweb"
)

// ResourcePatch extends an existing model-backed resource registration before compilation.
// Create one with [ExtendResource] and contribute it through [Module].ResourcePatches.
type ResourcePatch = panelweb.ResourcePatch

// ResourceExtension describes a type-safe, fail-closed extension to a registered resource.
type ResourceExtension[T any] = panelweb.ResourceExtension[T]

// ExtendResource creates a patch for the registered resource key.
// By default startup fails if key is not registered; call Optional on the returned patch to allow absence.
func ExtendResource[T any](key string, configure func(*ResourceExtension[T])) ResourcePatch {
	return panelweb.ExtendResource(key, configure)
}

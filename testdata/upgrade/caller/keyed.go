// Package caller compiles unchanged against the API baseline and the candidate.
package caller

import (
	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

// Existing consumers can use IndependentAuthConfig as a map key.
var _ map[flint.IndependentAuthConfig]struct{}

// Settings keeps the existing host policies when constructing the example options.
func Settings[T any](old flint.ModelOptions[T], snapshot string) (flint.Config, flint.ModelOptions[T], resource.Mutation) {
	return flint.Config{BasePath: "/office", Client: flint.React},
		flint.ModelOptions[T]{Scope: old.Scope, Authorize: old.Authorize},
		resource.Mutation{Snapshot: snapshot}
}

// Package caller compiles unchanged against the API baseline and the candidate.
package caller

import (
	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

// Settings keeps the existing host policies when constructing the example resource.
func Settings[T any](old flint.Resource[T], snapshot string) (flint.Config, flint.Resource[T], resource.Mutation) {
	return flint.Config{BasePath: "/office", Client: flint.React},
		flint.Resource[T]{Scope: old.Scope, Authorize: old.Authorize},
		resource.Mutation{Snapshot: snapshot}
}

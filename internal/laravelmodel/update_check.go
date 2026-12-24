package laravelmodel

import "maps"

// UpdateCheck describes a prospective update for ValidateUpdateWith.
// When IsPatch is true (independent sections, batch edits, inline edits, or
// partial updates), Changed contains only the keys touched by the caller while
// Candidate retains untouched values for cross-field rules.
type UpdateCheck[T any] struct {
	Original  T
	Candidate T
	Changed   map[string]bool
	IsPatch   bool
}

// Touched reports whether any of the named resource field keys were modified in this update.
func (u UpdateCheck[T]) Touched(keys ...string) bool {
	if len(u.Changed) == 0 {
		return false
	}
	for _, key := range keys {
		if u.Changed[key] {
			return true
		}
	}
	return false
}

func cloneChangedKeys(changed map[string]bool) map[string]bool {
	return maps.Clone(changed)
}

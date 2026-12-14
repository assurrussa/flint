// Package identifier shares the syntax of registered names with their consumers.
package identifier

import "regexp"

var (
	// Module matches module and navigation IDs.
	Module = regexp.MustCompile(`^[a-z][a-z0-9_.-]*$`)
	// Resource matches route-safe resource keys.
	Resource = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)
)

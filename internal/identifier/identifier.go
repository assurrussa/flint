// Package identifier shares the syntax of registered names with their consumers.
package identifier

import "regexp"

var (
	// Module matches module and navigation IDs.
	Module = regexp.MustCompile(`^[a-z][a-z0-9_.-]*$`)
	// Resource matches route-safe resource keys.
	Resource = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)
	// Field matches public keys for ordinary model fields.
	Field = regexp.MustCompile(`^[a-z][A-Za-z0-9_-]{0,63}$`)
)

const maxNotificationID = 64

// Notification reports whether id can name a notification kind.
func Notification(id string) bool { return len(id) <= maxNotificationID && Module.MatchString(id) }

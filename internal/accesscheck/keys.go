package accesscheck

// AppearanceUpdate is the global permission for project appearance changes.
const AppearanceUpdate = "appearance.update"

// ResourcePermission returns the stable key of an operation on a resource.
func ResourcePermission(key, operation string) string {
	return "resource." + key + "." + operation
}

package flint

import "github.com/assurrussa/flint/internal/modules/rolepreview"

// AccessPreview grants entry to the read-only role preview.
const AccessPreview = rolepreview.AccessPreview

// RolePreview installs read-only views of the ordinary panel without changing
// the viewer's identity. It requires AccessConfig and a Profile module for
// the account-menu entry.
func RolePreview() Module { return rolepreview.New() }

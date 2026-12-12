package flint

import "github.com/assurrussa/flint/internal/modules/workspace"

// Workspace installs per-account grid views, navigation, dashboard and display preferences.
func Workspace() Module { return workspace.New() }

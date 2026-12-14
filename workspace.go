package flint

import "github.com/assurrussa/flint/internal/modules/workspace"

// WorkspaceOptions configures optional features of the personal workspace.
type WorkspaceOptions = workspace.Options

// Workspace installs per-account grid views, navigation, dashboard and display preferences.
func Workspace() Module { return WorkspaceWithOptions(WorkspaceOptions{}) }

// WorkspaceWithOptions installs Workspace with the selected features.
// Register it in place of Workspace.
func WorkspaceWithOptions(options WorkspaceOptions) Module { return workspace.New(options) }

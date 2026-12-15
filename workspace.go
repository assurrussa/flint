package flint

import (
	"errors"

	"github.com/assurrussa/flint/internal/modules/workspace"
)

// WorkspaceOptions configures optional features of the personal workspace.
type WorkspaceOptions = workspace.Options

// Workspace installs per-account grid views, navigation, dashboard and display preferences.
func Workspace(options ...WorkspaceOptions) Module {
	var cfg WorkspaceOptions
	if len(options) > 0 {
		cfg = options[0]
	}
	module := workspace.New(cfg)
	if len(options) > 1 {
		validate := module.Validate
		module.Validate = func() error {
			if validate != nil {
				if err := validate(); err != nil {
					return err
				}
			}
			return errors.New("flint: expected at most one WorkspaceOptions")
		}
	}
	return module
}

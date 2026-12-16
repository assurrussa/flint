package flint

import (
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/assurrussa/flint/internal/modules/workspace"
	"github.com/assurrussa/flint/internal/panelweb"
	store "github.com/assurrussa/flint/internal/workspace"
)

// WorkspaceOptions configures optional features of the personal workspace.
type WorkspaceOptions = workspace.Options

// Workspace installs per-account grid views, navigation, dashboard and display preferences.
func Workspace(options ...WorkspaceOptions) Module {
	var cfg WorkspaceOptions
	if len(options) > 0 {
		cfg = options[0]
	}
	cfg.Grids = maps.Clone(cfg.Grids)
	module := workspace.New(cfg)
	if len(cfg.Grids) != 0 {
		panelweb.SetCompileHooks(&module, nil, func(raw any) error {
			ctx, ok := raw.(*compileContext)
			if !ok {
				return errors.New("flint: invalid workspace compile context")
			}
			for key, id := range cfg.Grids {
				_, reserved := ctx.operations.resources[key]
				dest, exists := ctx.registry.NavByID[id]
				_, collision := ctx.registry.NavByID[key]
				if !store.ValidKey(key) || len(key) > 255 || strings.TrimSpace(key) != key || reserved || key == accessAdministratorsID ||
					(collision && id != key) || !exists || dest.Path == "" || dest.Hidden || id == panelweb.HomeDestination ||
					strings.HasPrefix(id, panelweb.ResourceIDPrefix) || id == accessAdministratorsID {
					return fmt.Errorf("flint: invalid workspace grid %q for destination %q", key, id)
				}
			}
			ctx.operations.workspaceGrids = cfg.Grids
			return nil
		})
	}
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

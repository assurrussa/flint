package flint

import (
	"context"
	"html/template"

	"go.laravel.com/config"
)

// viteDevTags renders Vite HMR script/style tags strictly when Config.Vite is set,
// the application environment is config.Local, and the dev server hot file is active.
// Outside APP_ENV=local it always returns empty HTML (fail-closed).
func (h *panelHandler) viteDevTags(ctx context.Context) (template.HTML, error) {
	if h.config.Vite == nil {
		return "", nil
	}
	cfg, ok := safeAppConfig(ctx)
	if !ok || cfg.App.Env != config.Local {
		return "", nil
	}
	if _, running := h.config.Vite.HotURL(); !running {
		return "", nil
	}
	entries := h.config.ViteEntries
	if len(entries) == 0 {
		entries = []string{"app.ts"}
	}
	tags, err := h.config.Vite.Tags(ctx, entries...)
	if err != nil {
		return "", err
	}
	if h.config.Client == React {
		if refresh := h.config.Vite.ReactRefresh(ctx); refresh != "" {
			tags = refresh + "\n" + tags
		}
	}
	return tags, nil
}

func safeAppConfig(ctx context.Context) (cfg *config.Config, ok bool) {
	defer func() {
		if recover() != nil {
			cfg, ok = nil, false
		}
	}()
	return config.From(ctx), true
}

package flint

import (
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelstore"
)

func (h *panelHandler) withTablePrefix(r *web.Request, next web.Next) *web.Response {
	return next(r.WithContext(panelstore.WithPrefix(r.Context(), h.config.TablePrefix)))
}

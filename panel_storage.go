package flint

import (
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelstore"
)

func (h *panelHandler) withTablePrefix(r *web.Request, next web.Next) *web.Response {
	ctx := panelstore.WithPrefix(r.Context(), h.config.TablePrefix)
	return next(r.WithContext(adminauth.WithSessionCookie(ctx, h.operations.adminSessionCookie)))
}

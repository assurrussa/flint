package flint

import (
	"go.laravel.com/view"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
)

func (h *panelHandler) withTablePrefix(r *web.Request, next web.Next) *web.Response {
	ctx := panelstore.WithPrefix(r.Context(), h.config.TablePrefix)
	ctx = panelweb.WithBasePath(ctx, h.config.BasePath)
	r = r.WithContext(adminauth.WithSessionCookie(ctx, h.operations.adminSessionCookie))
	return next(view.Share(r, "flintBasePath", h.config.BasePath))
}

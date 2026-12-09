package panelweb

import (
	"context"

	"go.laravel.com/web"
)

type navigationBackKey struct{}

func WithNavigationBack(r *web.Request, back NavigationItem) *web.Request {
	return r.WithContext(context.WithValue(r.Context(), navigationBackKey{}, back))
}

func NavigationBack(r *web.Request) NavigationItem {
	back, _ := r.Context().Value(navigationBackKey{}).(NavigationItem)
	return back
}

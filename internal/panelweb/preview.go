package panelweb

import (
	"context"

	"go.laravel.com/web"
)

type readOnlyKey struct{}

// WithReadOnly marks a panel request whose routes cannot perform writes.
func WithReadOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, readOnlyKey{}, true)
}

// ReadOnly reports when handlers should omit mutation controls and capabilities.
func ReadOnly(ctx context.Context) bool {
	readonly, _ := ctx.Value(readOnlyKey{}).(bool)
	return readonly
}

// ReadView declares an optional, isolated read-only mounting of existing
// panel routes. Bind runs after admission and permission snapshot resolution.
type ReadView struct {
	Namespace string
	Pattern   string
	Bind      func(*web.Request, func(string) string) (*web.Request, error)
}

func SetReadView(module *Module, view ReadView) { module.readView = &view }

func ModuleReadView(module Module) *ReadView { return module.readView }

type layoutNoticeKey struct{}

type LayoutNotice struct {
	Text        string `json:"text"`
	LinkURL     string `json:"linkUrl"`
	LinkLabel   string `json:"linkLabel"`
	ActionLabel string `json:"actionLabel,omitempty"`
}

func WithLayoutNotice(ctx context.Context, notice func(string) LayoutNotice) context.Context {
	return context.WithValue(ctx, layoutNoticeKey{}, notice)
}

func NoticeForLayout(ctx context.Context, language string) (LayoutNotice, bool) {
	notice, ok := ctx.Value(layoutNoticeKey{}).(func(string) LayoutNotice)
	if !ok {
		return LayoutNotice{}, false
	}
	return notice(language), true
}

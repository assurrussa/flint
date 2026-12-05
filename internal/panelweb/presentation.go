package panelweb

import (
	"context"

	"go.laravel.com/inertia"
)

// Presentation filters contributions to a request's page. It does not grant
// access to routes or suppress the ordinary permission and scope checks.
type Presentation struct {
	Module   func(Module) bool
	Slot     func(Slot) bool
	Setting  func(Setting) bool
	Document func(string) bool
	Props    func(language string, customClient bool, props inertia.Props)
}

type presentationKey struct{}

func WithPresentation(ctx context.Context, presentation Presentation) context.Context {
	return context.WithValue(ctx, presentationKey{}, presentation)
}

func CurrentPresentation(ctx context.Context) Presentation {
	presentation, _ := ctx.Value(presentationKey{}).(Presentation)
	return presentation
}

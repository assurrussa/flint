package flint

import (
	"context"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
)

// ActionLocale reports the presentation language for action validation
// messages. Direct callers without a panel locale get "en".
func ActionLocale(ctx context.Context) string {
	return panelweb.ContextLocale(ctx)
}

// RecordAction is a typed, server-defined record mutation in ModelOptions.RecordActions.
type RecordAction[T any] = laravelmodel.RecordAction[T]

// ActionSpec configures an action without a form.
type ActionSpec[T any] = laravelmodel.ActionSpec[T]

// FormActionSpec configures an action with a typed input form.
type FormActionSpec[T, Input any] = laravelmodel.FormActionSpec[T, Input]

// Action declares a versioned update. Authorize, Writes and Handle are required.
func Action[T any](key, label string) ActionSpec[T] {
	return laravelmodel.Action[T](key, label)
}

// FormAction declares a versioned update with a separate parameter struct.
// Fields describes its writable inputs and Writes restricts the handler result.
func FormAction[T, Input any](key, label string) FormActionSpec[T, Input] {
	return laravelmodel.FormAction[T, Input](key, label)
}

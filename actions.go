package flint

import (
	"context"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

// ActionLocale reports the presentation language for action validation
// messages. Direct callers without a panel locale get "en".
func ActionLocale(ctx context.Context) string {
	return panelweb.ContextLocale(ctx)
}

// ActionEffect describes a non-mutating effect returned by an Effect action
// (toast notice, local redirect, file download, or background operation ID).
type ActionEffect = resource.ActionEffect

// ActionDownload describes a file download returned by an Effect action.
type ActionDownload = resource.ActionDownload

// ActionFileValue carries a validated inline file submitted in a FormAction modal.
type ActionFileValue = resource.ActionFileValue

// RecordAction is a typed, server-defined record mutation or effect in Resource.Actions.
type RecordAction[T any] = laravelmodel.RecordAction[T]

// ActionSpec configures an action without a form.
type ActionSpec[T any] = laravelmodel.ActionSpec[T]

// FormActionSpec configures an action with a typed input form.
type FormActionSpec[T, Input any] = laravelmodel.FormActionSpec[T, Input]

// EffectActionSpec configures a side-effect action without a form.
type EffectActionSpec[T any] = laravelmodel.EffectActionSpec[T]

// FormEffectActionSpec configures a side-effect action with a typed input form.
type FormEffectActionSpec[T, Input any] = laravelmodel.FormEffectActionSpec[T, Input]

// Action declares a versioned update. Authorize, Writes and Handle are required,
// or call Effect for a non-mutating side-effect action.
func Action[T any](key, label string) ActionSpec[T] {
	return laravelmodel.Action[T](key, label)
}

// FormAction declares a versioned update with a separate parameter struct.
// Fields describes its writable inputs and Writes restricts the handler result,
// or call Effect for a non-mutating side-effect action.
func FormAction[T, Input any](key, label string) FormActionSpec[T, Input] {
	return laravelmodel.FormAction[T, Input](key, label)
}

// EffectAction declares a record action that performs an explicit side effect
// (sending mail, generating a download, redirecting, or queueing work) without
// mutating scalar columns of the record.
func EffectAction[T any](key, label string) EffectActionSpec[T] {
	return laravelmodel.EffectAction[T](key, label)
}

// FormEffectAction declares a record side-effect action with a typed input modal.
func FormEffectAction[T, Input any](key, label string) FormEffectActionSpec[T, Input] {
	return laravelmodel.FormEffectAction[T, Input](key, label)
}

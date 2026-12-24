package flint

import (
	"context"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	admincrud "github.com/assurrussa/flint/internal/modules/crud"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

type (
	// ActionEffect describes a non-mutating effect returned by an Effect action
	// (toast notice, local redirect, file download, or background operation ID).
	ActionEffect = resource.ActionEffect
	// ActionDownload describes a file download returned by an Effect action.
	ActionDownload = resource.ActionDownload
	// ActionFileValue carries a validated inline file submitted in a FormAction modal.
	ActionFileValue = resource.ActionFileValue

	// RecordAction is a typed, server-defined record mutation or effect in Resource.Actions.
	RecordAction[T any] = laravelmodel.RecordAction[T]
	// ActionSpec configures an action without a form.
	ActionSpec[T any] = laravelmodel.ActionSpec[T]
	// FormActionSpec configures an action with a typed input form.
	FormActionSpec[T, Input any] = laravelmodel.FormActionSpec[T, Input]
	// EffectActionSpec configures a side-effect action without a form.
	EffectActionSpec[T any] = laravelmodel.EffectActionSpec[T]
	// FormEffectActionSpec configures a side-effect action with a typed input form.
	FormEffectActionSpec[T, Input any] = laravelmodel.FormEffectActionSpec[T, Input]
)

// ActionLocale reports the presentation language for action validation
// messages. Direct callers without a panel locale get "en".
func ActionLocale(ctx context.Context) string {
	return panelweb.ContextLocale(ctx)
}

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

// DescribeAction loads one registered action for the current page of a custom
// table. Pass the IDs and revisions displayed by the host in their original
// order. A nil descriptor with no error means the action should be hidden.
func DescribeAction(
	r *web.Request, resourceKey, actionKey string, rows []resource.RevisionedID,
) (*resource.ActionDescriptor, error) {
	ops, err := verifiedPageOperations(r)
	if err != nil {
		return nil, err
	}
	return admincrud.DescribeAction(r, ops.resources[resourceKey], actionKey, rows)
}

// RunAction applies an authorized action to a single saved record.
func (s RecordService) RunAction(
	ctx context.Context, key, id, action string, cmd resource.ActionCommand,
) (resource.ActionOutcome, error) {
	return s.panel.executeAction(ctx, key, laravelmodel.ActionRequest{
		Key: action, Records: []resource.RevisionedID{{ID: id, Revision: cmd.Revision}},
		Values: cmd.Values, Confirmed: cmd.Confirmed,
	})
}

// RunBulkAction applies the action to the whole selection atomically.
func (s RecordService) RunBulkAction(
	ctx context.Context, key, action string, cmd resource.BulkActionCommand,
) (resource.ActionOutcome, error) {
	return s.panel.executeAction(ctx, key, laravelmodel.ActionRequest{
		Key: action, Bulk: true, Records: cmd.Records, Values: cmd.Values, Confirmed: cmd.Confirmed,
	})
}

func (p *Panel) executeAction(
	ctx context.Context, key string, request laravelmodel.ActionRequest,
) (resource.ActionOutcome, error) {
	ctx, model, err := p.resourceOperation(ctx, key, p.operationContext)
	if err != nil {
		return resource.ActionOutcome{}, err
	}
	actions, ok := model.(laravelmodel.ActionExecutable)
	if !ok {
		return resource.ActionOutcome{}, ErrOperationUnavailable
	}
	return actions.ExecuteAction(ctx, request)
}

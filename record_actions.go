package flint

import (
	"context"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	admincrud "github.com/assurrussa/flint/internal/modules/crud"
	"github.com/assurrussa/flint/resource"
)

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

// ExecuteRecordAction applies an authorized action to a single saved record.
func (p *Panel) ExecuteRecordAction(
	ctx context.Context, key, id, action string, cmd resource.ActionCommand,
) (resource.ActionOutcome, error) {
	return p.executeAction(ctx, key, laravelmodel.ActionRequest{
		Key: action, Records: []resource.RevisionedID{{ID: id, Revision: cmd.Revision}},
		Values: cmd.Values, Confirmed: cmd.Confirmed,
	})
}

// ExecuteBulkRecordAction applies the action to the whole selection atomically.
func (p *Panel) ExecuteBulkRecordAction(
	ctx context.Context, key, action string, cmd resource.BulkActionCommand,
) (resource.ActionOutcome, error) {
	return p.executeAction(ctx, key, laravelmodel.ActionRequest{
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

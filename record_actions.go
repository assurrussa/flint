package flint

import (
	"context"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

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
	return model.ExecuteAction(ctx, request)
}

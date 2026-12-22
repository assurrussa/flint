package datagrid_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/assurrussa/flint/datagrid"
)

type account struct{ owner bool }

func ExampleResolveActions() {
	ctx := context.Background()
	edit := datagrid.Action[account]{
		RowAction: datagrid.RowAction{Key: "edit", Label: "Edit"},
		Visible:   func(_ context.Context, row account) (bool, error) { return !row.owner, nil },
	}
	for _, row := range []account{{owner: true}, {owner: false}} {
		actions, err := datagrid.ResolveActions(ctx, row, edit)
		fmt.Println(len(actions), err)
		for _, action := range actions {
			fmt.Println(action.Key, action.Label)
		}
	}
	// Output:
	// 0 <nil>
	// 1 <nil>
	// edit Edit
}

func TestResolveActionsDoesNotPublishPartialResults(t *testing.T) {
	first := datagrid.Action[account]{
		RowAction: datagrid.RowAction{Key: "edit", Label: "Edit"},
		Visible:   func(context.Context, account) (bool, error) { return true, nil },
	}
	denial := errors.New("policy unavailable")
	second := datagrid.Action[account]{
		RowAction: datagrid.RowAction{Key: "delete", Label: "Delete"},
		Visible:   func(context.Context, account) (bool, error) { return false, denial },
	}
	if result, err := datagrid.ResolveActions(t.Context(), account{}, first, second); result != nil || !errors.Is(err, denial) {
		t.Fatalf("policy error was not propagated without partial results: %v, %v", result, err)
	}
	if result, err := datagrid.ResolveActions(t.Context(), account{}, first, first); result != nil || err == nil {
		t.Fatalf("duplicate action was accepted: %v, %v", result, err)
	}
	hidden, err := datagrid.ResolveActions(t.Context(), account{}, datagrid.Action[account]{RowAction: second.RowAction})
	if err != nil || len(hidden) != 0 {
		t.Fatalf("action without a visibility callback must remain hidden: %v, %v", hidden, err)
	}
}

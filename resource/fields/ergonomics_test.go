package fields_test

import (
	"testing"

	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestEditableFieldsMergeColSpanAndSummarize(t *testing.T) {
	t.Parallel()

	readOnly := fields.Integer("id", "ID")
	if readOnly.Create || readOnly.Update {
		t.Fatal("single field constructor must stay read-only by default")
	}

	editable := fields.EditableFields(
		fields.Text("title", "Title", fields.ColSpanFull()),
		fields.Integer("amount", "Amount", fields.ColSpan(2), fields.Summarize(resource.SummarySum, resource.SummaryAvg)),
	)
	if len(editable) != 2 || !editable[0].Create || !editable[0].Update || !editable[1].Create || !editable[1].Update {
		t.Fatalf("EditableFields did not enable Create/Update: %+v", editable)
	}
	if editable[0].ColSpan != -1 || editable[1].ColSpan != 2 {
		t.Fatalf("unexpected ColSpan values: %d, %d", editable[0].ColSpan, editable[1].ColSpan)
	}
	if len(editable[1].Summaries) != 2 || editable[1].Summaries[0] != resource.SummarySum {
		t.Fatalf("unexpected Summaries: %+v", editable[1].Summaries)
	}

	merged := fields.Merge([]resource.Field{readOnly}, editable)
	if len(merged) != 3 || merged[0].Create || !merged[1].Create {
		t.Fatalf("Merge failed to preserve read-only and editable split: %+v", merged)
	}
}

//nolint:testpackage // Exercise private wire validation and fail-closed batch disclosure.
package ai

import (
	"context"
	"errors"
	"testing"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/mcp"
	"github.com/assurrussa/flint/resource"
)

type batchOperations struct{ sampleOperations }

func (s *batchOperations) Prepare(_ context.Context, key string, changes []mcp.Change) (mcp.AgentCommand, error) {
	s.prepared++
	if key != "posts" || len(changes) != 2 || changes[0].ID != "one" || changes[1].ID != "two" {
		return mcp.AgentCommand{}, resource.ErrForbidden
	}
	return mcp.AgentCommand{}, nil
}

func TestBatchAuthorizationAndDisclosure(t *testing.T) {
	tool := Action("posts", "title", "rewrite").ReviewBatch()
	req := request{Records: []record{{ID: "one"}, {ID: "two"}}}
	ordinary := Action("posts", "title", "rewrite").Review()
	if !validSelection(tool, req, false) || validSelection(ordinary, req, false) || validSelection(tool, req, true) {
		t.Fatal("batch required explicit opt-in and separate confirmation")
	}
	for _, q := range []request{
		{ID: "one", Records: req.Records},
		{Confirmed: true, Records: req.Records},
		{Records: []record{{ID: "one"}, {ID: "one"}}},
		{Records: []record{{ID: "one"}, {ID: "two", Text: "override"}}},
		{Records: make([]record, 11)},
	} {
		if validSelection(tool, q, false) {
			t.Fatal("invalid selection accepted")
		}
	}
	var calls int
	denied := "two"
	cfg := Config{
		Authorize: func(_ context.Context, _ Tool, id string) error {
			if denied == id {
				return resource.ErrForbidden
			}
			return nil
		},
		Providers: []ProviderConfig{Provider("private", func(_ context.Context, in Input) (string, error) {
			if in != (Input{Task: "rewrite", Text: "original"}) {
				t.Fatalf("disclosed extra input %+v", in)
			}
			calls++
			return "suggestion", nil
		}).Allow("posts", "title").When(func(_ context.Context, _ Tool, id string) bool {
			return id != "one" || calls < 2
		})},
	}
	ops := &batchOperations{}
	draft := func() {
		t.Helper()
		out, err := cfg.run(t.Context(), ops, tool, req, false)
		if !errors.Is(err, resource.ErrForbidden) || len(out.Records)+len(out.Changes) != 0 || ops.applied != 0 {
			t.Fatal("partial draft or unauthorized write", out, err)
		}
	}
	draft()
	if calls != 0 {
		t.Fatal("model called for a forbidden selection")
	}
	denied = ""
	draft()
	if calls != 2 || ops.prepared != 1 {
		t.Fatal("expected revocation of the first disclosure during the second call")
	}
}

func TestBoundFormDraftIsAnAvailableReadOnlyTool(t *testing.T) {
	tool := Action("posts", "text", "summarize")
	state := &flint.PanelState{}
	link := FormDraft{Tool: tool, Target: "summary", Record: "42"}
	ShareFormDrafts(state, link)
	if state.Props != nil {
		t.Fatal("shared a draft when AI is off")
	}
	state.Props = make(map[string]any)
	state.Props["assistant"] = map[string]any{"tools": []Tool{tool, Action("posts", "title", "rewrite").Review()}}
	ShareFormDrafts(state, link, FormDraft{Tool: Action("posts", "text", "unavailable"), Target: "text", Record: "42"},
		FormDraft{Tool: Action("posts", "title", "rewrite"), Target: "text", Record: "42"})
	got, ok := state.Props["assistantDrafts"].([]FormDraft)
	if !ok || len(got) != 1 || got[0].Tool.Task != "summarize" {
		t.Fatal("unavailable tools reached the form", got)
	}
}

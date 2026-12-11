package recordupdate_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/assurrussa/flint/internal/recordupdate"
	"github.com/assurrussa/flint/resource"
)

func TestScopedUpdateSequence(t *testing.T) {
	for _, scenario := range []struct {
		name      string
		expected  string
		lock      error
		authorize error
		values    map[string]any
		calls     []string
		changed   bool
		conflict  bool
	}{
		{
			name: "outside scope", lock: resource.ErrNotFound, calls: []string{"lock"},
		},
		{
			name: "denied", authorize: resource.ErrForbidden, expected: "old", calls: []string{"lock", "authorize"},
		},
		{
			name: "stale, same value", expected: "1", values: map[string]any{"enabled": true}, conflict: true,
			calls: []string{"lock", "authorize", "project"},
		},
		{
			name: "unchanged", expected: "2", values: map[string]any{"enabled": true},
			calls: []string{"lock", "authorize", "validate", "project"},
		},
		{
			name: "changed", expected: "2", values: map[string]any{"enabled": false}, changed: true,
			calls: []string{"lock", "authorize", "validate", "write", "after"},
		},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			var calls []string
			port := testStore(&calls, scenario.lock, scenario.authorize)
			outcome, err := recordupdate.Run(t.Context(), port, "id", scenario.expected, func(bool) (map[string]any, error) {
				calls = append(calls, "validate")
				return maps.Clone(scenario.values), nil
			})
			want := scenario.lock
			if want == nil {
				want = scenario.authorize
			}
			if conflict, ok := errors.AsType[*resource.ConflictError](err); scenario.conflict {
				if !ok || conflict.Current.Revision != "2" {
					t.Fatalf("expected latest projected record, got %v", err)
				}
			} else if !errors.Is(err, want) {
				t.Fatalf("expected %v, got %v", want, err)
			}
			if outcome.Changed != scenario.changed || !slices.Equal(calls, scenario.calls) {
				t.Fatalf("outcome %+v, calls %v, want changed=%t calls=%v", outcome, calls, scenario.changed, scenario.calls)
			}
		})
	}
}

func testStore(calls *[]string, lockErr, authorizeErr error) recordupdate.Store[bool] {
	return recordupdate.Store[bool]{
		Lock: func(context.Context, string) (bool, error) {
			*calls = append(*calls, "lock")
			return true, lockErr
		},
		Authorize: func(context.Context, *bool) error {
			*calls = append(*calls, "authorize")
			return authorizeErr
		},
		Revision: func(bool) (int64, bool) { return 2, true },
		DiscardUnchanged: func(row bool, changes map[string]any) {
			if changes["enabled"] == row {
				delete(changes, "enabled")
			}
		},
		Project: func(context.Context, bool) (resource.Record, error) {
			*calls = append(*calls, "project")
			return resource.Record{ID: "id", Revision: "2"}, nil
		},
		Write: func(_ context.Context, row *bool, changes map[string]any, revision int64) error {
			*calls = append(*calls, "write")
			_, valid := changes["enabled"].(bool)
			if revision != 3 || !valid {
				return errors.New("unexpected revision or changed fields")
			}
			*row = false

			return nil
		},
		AfterWrite: func(context.Context, bool) (resource.Record, error) {
			*calls = append(*calls, "after")
			return resource.Record{ID: "id", Revision: "3"}, nil
		},
	}
}

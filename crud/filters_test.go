package crud_test

import (
	"testing"

	"go.laravel.com/model"

	"github.com/assurrussa/flint/crud"
)

func TestScopePreservesZeroValues(t *testing.T) {
	t.Parallel()

	testZeroInput(t, "false", true, false)
	testZeroInput(t, "0", int64(1), int64(0))
}

func testZeroInput[V crud.Value](t *testing.T, raw string, initial, want V) {
	t.Helper()

	type row struct{ ID int64 }
	actual := initial
	filter := crud.Scope("example", "Example", func(query *model.Builder[row], input V) *model.Builder[row] {
		actual = input
		return query
	})
	predicate, err := filter.Prepare(raw)
	if err != nil || actual != initial {
		t.Fatalf("Prepare(%q) returned %v or ran the callback early", raw, err)
	}
	predicate(nil)
	if actual != want {
		t.Fatalf("callback got %v, want %v", actual, want)
	}
	if _, err := filter.Prepare("invalid"); err == nil {
		t.Fatalf("Prepare accepted invalid %T input", initial)
	}
}

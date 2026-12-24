package operations_test

import (
	"testing"

	"github.com/assurrussa/flint/operations"
)

type sampleRow struct{ ID int64 }

func TestConstructorsAndConstants(t *testing.T) {
	t.Parallel()
	if operations.Import[sampleRow]() == nil || operations.Export[sampleRow]() == nil {
		t.Fatal("expected non-nil import/export option builders")
	}
	if migrations := operations.ImportMigrations(""); len(migrations) == 0 {
		t.Fatal("expected non-empty import migrations")
	}
	if operations.Queued == operations.Ready || operations.Failed == operations.Expired {
		t.Fatal("expected distinct operation status constants")
	}
}

package history_test

import (
	"testing"

	"github.com/assurrussa/flint/history"
)

type sampleRecord struct{ ID int64 }

func TestModuleAndBuilders(t *testing.T) {
	t.Parallel()
	if history.For[sampleRecord]() == nil {
		t.Fatal("expected non-nil history options")
	}
	mod := history.AuditModule()
	if mod.ID == "" || history.AuditView == "" {
		t.Fatal("expected non-empty audit module ID and permission")
	}
}

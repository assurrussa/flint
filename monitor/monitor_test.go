package monitor_test

import (
	"testing"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/monitor"
)

func TestModulesAndPermissions(t *testing.T) {
	t.Parallel()
	if monitor.Queues(monitor.QueueOptions{}).ID == "" {
		t.Fatal("expected non-empty queues module ID")
	}
	if monitor.Workflows(monitor.WorkflowConfig{}).ID == "" {
		t.Fatal("expected non-empty workflows module ID")
	}
	if monitor.ModelFields(func(*web.Request, string) bool { return false }).ID == "" {
		t.Fatal("expected non-empty model fields module ID")
	}
	if monitor.QueuesView == "" || monitor.WorkflowsView == "" ||
		monitor.WorkflowsErrorsView == "" || monitor.ModelFieldsView == "" {
		t.Fatal("expected non-empty monitor permission constants")
	}
}

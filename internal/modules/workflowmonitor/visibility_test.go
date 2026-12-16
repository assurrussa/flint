package workflowmonitor_test

import (
	"testing"

	"github.com/assurrussa/flint/internal/modules/workflowmonitor"
)

func TestCloneVisibilityKeepsConfiguredScenariosAndLabels(t *testing.T) {
	cfg := workflowmonitor.Config{Scenarios: map[string]workflowmonitor.Scenario{
		"send": {Title: "Send", Steps: map[string]string{"mail": "Mail"}, SafeErrors: map[string]string{"timeout": "Retry later"}},
	}}
	frozen := workflowmonitor.CloneVisibility(cfg)
	cfg.Scenarios["send"].Steps["mail"] = "edited"
	cfg.Scenarios["send"].SafeErrors["timeout"] = "edited"
	delete(cfg.Scenarios, "send")
	cfg.Scenarios["other"] = workflowmonitor.Scenario{Title: "Other"}
	entry := frozen.Scenarios["send"]
	if len(frozen.Scenarios) != 1 || entry.Title != "Send" ||
		entry.Steps["mail"] != "Mail" || entry.SafeErrors["timeout"] != "Retry later" {
		t.Fatalf("visibility changed after registration: %+v", frozen.Scenarios)
	}
}

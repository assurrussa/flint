package flint

import (
	"github.com/assurrussa/flint/internal/modules/monitor"
	"github.com/assurrussa/flint/internal/modules/workflowmonitor"
)

const (
	WorkflowsView       = workflowmonitor.View
	WorkflowsErrorsView = workflowmonitor.ErrorsView
)

type (
	// WorkflowMonitorScenario describes an explicitly visible workflow type.
	WorkflowMonitorScenario = workflowmonitor.Scenario
	// WorkflowMonitorConfig controls which native runs a panel may show.
	WorkflowMonitorConfig = workflowmonitor.Config
)

// WorkflowMonitor adds optional read-only views of the native Laravel journal.
// It requires AccessConfig and does not register workflows or queue jobs.
func WorkflowMonitor(cfg WorkflowMonitorConfig) Module { return monitor.WorkflowModule(cfg) }

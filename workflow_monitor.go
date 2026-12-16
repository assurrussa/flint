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
	WorkflowMonitorScenario = workflowmonitor.Scenario
	WorkflowMonitorConfig   = workflowmonitor.Config
)

// WorkflowMonitor adds optional read-only views of the native Laravel journal.
// It requires AccessConfig and does not register workflows or queue jobs.
func WorkflowMonitor(cfg WorkflowMonitorConfig) Module { return monitor.WorkflowModule(cfg) }

// Package monitor exposes optional read-only queue, workflow, and model-field
// diagnostic modules for Flint panels.
package monitor

import (
	"go.laravel.com/web"

	modadminauth "github.com/assurrussa/flint/internal/modules/adminauth"
	"github.com/assurrussa/flint/internal/modules/modelfields"
	monitormod "github.com/assurrussa/flint/internal/modules/monitor"
	"github.com/assurrussa/flint/internal/modules/workflowmonitor"
	"github.com/assurrussa/flint/internal/panelweb"
)

const (
	// QueuesView permits reading the configured queue snapshots.
	QueuesView = monitormod.QueuesView
	// WorkflowsView permits reading configured workflow runs.
	WorkflowsView = workflowmonitor.View
	// WorkflowsErrorsView permits reading workflow failure diagnostics.
	WorkflowsErrorsView = workflowmonitor.ErrorsView
	// ModelFieldsView is the permission registered for the model field map with Access.
	ModelFieldsView = modelfields.View
)

type (
	// QueueOptions configures read-only queue monitoring targets and optional snapshots.
	QueueOptions = monitormod.QueueMonitorOptions
	// QueueTarget names one queue the host exposes to operators.
	QueueTarget = monitormod.QueueMonitorTarget
	// QueueSnapshot reports queue depth and optional timing from a host source.
	QueueSnapshot = monitormod.QueueSnapshot
	// QueueSnapshotSource reads one queue from a host-owned backend.
	QueueSnapshotSource = monitormod.QueueSnapshotSource
	// WorkflowConfig controls which native runs a panel may show.
	WorkflowConfig = workflowmonitor.Config
	// WorkflowScenario describes an explicitly visible workflow type.
	WorkflowScenario = workflowmonitor.Scenario
)

// Queues exposes read-only depths from Laravel's configured queue drivers
// and optional host-owned queue snapshots.
func Queues(options QueueOptions) panelweb.Module {
	return monitormod.QueueModule(options, modadminauth.Text)
}

// Workflows adds optional read-only views of the native Laravel journal.
func Workflows(cfg WorkflowConfig) panelweb.Module {
	return monitormod.WorkflowModule(cfg)
}

// ModelFields installs an optional read-only diagnostic page. Authorize must
// explicitly permit disclosure of a resource's storage metadata.
func ModelFields(authorize func(r *web.Request, resource string) bool) panelweb.Module {
	module := modelfields.New(authorize, nil)
	panelweb.SetModuleFeature(&module, modelfields.Feature{Authorize: authorize})
	return module
}

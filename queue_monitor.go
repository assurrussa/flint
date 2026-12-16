package flint

import (
	modadminauth "github.com/assurrussa/flint/internal/modules/adminauth"
	"github.com/assurrussa/flint/internal/modules/monitor"
)

// QueuesView permits reading the configured queue snapshots.
const QueuesView = monitor.QueuesView

type (
	QueueMonitorTarget  = monitor.QueueMonitorTarget
	QueueMonitorOptions = monitor.QueueMonitorOptions
	QueueSnapshot       = monitor.QueueSnapshot
	QueueSnapshotSource = monitor.QueueSnapshotSource
)

// QueueMonitor exposes read-only depths from Laravel's configured queue drivers
// and optional host-owned queue snapshots. It requires Flint Access and never
// registers queues, jobs, or migrations.
func QueueMonitor(options QueueMonitorOptions) Module {
	return monitor.QueueModule(options, modadminauth.Text)
}

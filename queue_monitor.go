package flint

import (
	modadminauth "github.com/assurrussa/flint/internal/modules/adminauth"
	"github.com/assurrussa/flint/internal/modules/monitor"
)

// QueuesView permits reading the configured queue snapshots.
const QueuesView = monitor.QueuesView

type (
	// QueueMonitorTarget names one queue the host is willing to expose to
	// operators. An empty connection or queue uses the native Laravel default.
	QueueMonitorTarget = monitor.QueueMonitorTarget
	// QueueMonitorOptions configures read-only queue monitoring targets and
	// optional host-owned queue snapshots.
	QueueMonitorOptions = monitor.QueueMonitorOptions
	// QueueSnapshot reports queue depth and optional timing from a host source.
	// A nil count or zero timestamp is unknown; a pointer to zero is a known count.
	QueueSnapshot = monitor.QueueSnapshot
	// QueueSnapshotSource reads one queue from a host-owned backend. Flint calls
	// Read on the authorized queue page only. Read must respect the supplied
	// context deadline and must not enqueue, claim or mutate work.
	QueueSnapshotSource = monitor.QueueSnapshotSource
)

// QueueMonitor exposes read-only depths from Laravel's configured queue drivers
// and optional host-owned queue snapshots. It requires Flint Access and never
// registers queues, jobs, or migrations.
func QueueMonitor(options QueueMonitorOptions) Module {
	return monitor.QueueModule(options, modadminauth.Text)
}

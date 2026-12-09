package flint

import (
	"context"
	"errors"
	"strings"
	"time"
)

const queueSnapshotUnavailable = "Unavailable"

// QueueSnapshot reports queue depth and optional timing from a host source.
// A nil count or zero timestamp is unknown; a pointer to zero is a known count.
type QueueSnapshot struct {
	Ready  *int64
	Active *int64
	// OldestEligibleAt is the earliest eligibility instant among ready jobs.
	OldestEligibleAt time.Time
}

// QueueSnapshotSource reads one queue from a host-owned backend. Flint calls
// Read on the authorized queue page only. Read must respect the supplied
// context deadline and must not enqueue, claim or mutate work.
type QueueSnapshotSource struct {
	Backend string
	Title   string
	Read    func(context.Context) (QueueSnapshot, error)
}

func validateQueueSnapshotSources(sources []QueueSnapshotSource) error {
	if len(sources) > queueMonitorLimit {
		return errors.New("queue monitoring accepts at most twelve host snapshots")
	}
	seen := map[[2]string]bool{}
	for _, source := range sources {
		key := [2]string{strings.TrimSpace(source.Backend), strings.TrimSpace(source.Title)}
		if key[0] == "" || key[1] == "" || source.Read == nil || seen[key] {
			return errors.New("host queue snapshots require a distinct backend/title and a read callback")
		}
		seen[key] = true
	}
	return nil
}

func commonQueueSnapshotTable(
	ctx context.Context, native []queueMonitorRow, sources []QueueSnapshotSource,
) *monitorTable {
	table := &monitorTable{
		Description: "Queue snapshots",
		Columns:     []string{"Backend", "Queue", "Ready", "Active / reserved", "Oldest ready job"},
		Rows:        make([][]monitorCell, 0, len(native)+len(sources)),
	}
	for _, row := range native {
		metrics := QueueSnapshot{}
		if row.Status == queueMonitorAvailable {
			metrics.Ready, metrics.Active = &row.Pending, &row.Reserved
		}
		oldest := monitorCell{Key: "Dispatched at", Time: row.Oldest}
		table.Rows = append(table.Rows, queueSnapshotCells("Laravel Queue", row.Title, metrics, oldest))
	}
	for _, source := range sources {
		var metrics QueueSnapshot
		if ctx.Err() == nil {
			snapshot, err := source.Read(ctx)
			if err == nil && ctx.Err() == nil {
				metrics = snapshot
			}
		}
		var oldest monitorCell
		if !metrics.OldestEligibleAt.IsZero() {
			oldest = monitorCell{Key: "Eligible since", Time: metrics.OldestEligibleAt.UTC().Format(time.RFC3339)}
		}
		table.Rows = append(table.Rows, queueSnapshotCells(source.Backend, source.Title, metrics, oldest))
	}
	return table
}

func queueSnapshotCells(backend, title string, snapshot QueueSnapshot, oldest monitorCell) []monitorCell {
	if snapshot.Ready != nil && *snapshot.Ready == 0 {
		oldest = monitorCell{Key: "No ready jobs"}
	} else if oldest.Time == "" || (snapshot.Ready != nil && *snapshot.Ready < 0) {
		oldest = monitorCell{Key: queueSnapshotUnavailable}
	}
	return []monitorCell{
		{Text: backend},
		{Text: title},
		queueSnapshotCount(snapshot.Ready), queueSnapshotCount(snapshot.Active), oldest,
	}
}

func queueSnapshotCount(count *int64) monitorCell {
	if count == nil || *count < 0 {
		return monitorCell{Key: queueSnapshotUnavailable}
	}
	return monitorNumber(*count)
}

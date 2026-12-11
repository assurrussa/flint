package flint

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/assurrussa/flint/internal/modules/monitor"
)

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

func readQueueSnapshots(ctx context.Context, sources []QueueSnapshotSource) []monitor.Snapshot {
	snapshots := make([]monitor.Snapshot, 0, len(sources))
	for _, source := range sources {
		var metrics QueueSnapshot
		if ctx.Err() == nil {
			snapshot, err := source.Read(ctx)
			if err == nil && ctx.Err() == nil {
				metrics = snapshot
			}
		}
		snapshots = append(snapshots, monitor.Snapshot{
			Backend: source.Backend, Title: source.Title,
			Ready: snapshotCount(metrics.Ready), Active: snapshotCount(metrics.Active), OldestEligibleAt: metrics.OldestEligibleAt,
		})
	}
	return snapshots
}

// A host may reuse a counter on its next read. Preserve the value at this read.
func snapshotCount(count *int64) *int64 {
	if count == nil {
		return nil
	}
	return new(*count)
}

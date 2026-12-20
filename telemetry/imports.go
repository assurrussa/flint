package telemetry

import (
	"context"
	"sync/atomic"
	"time"

	"go.laravel.com/db"
)

// ImportStats separates reading the file, validating batches and writing
// records. Rows counts actual committed creates and updates only.
type ImportStats struct {
	Read, Validate, Write Timing
	Rows                  uint64
}

type importCounters struct {
	read, validate, write timer
	rows                  atomic.Uint64
}

func (i *importCounters) snapshot() ImportStats {
	return ImportStats{Read: i.read.snapshot(), Validate: i.validate.snapshot(), Write: i.write.snapshot(), Rows: i.rows.Load()}
}

// ImportObserver is a narrow import adapter. Its zero value starts no clock.
type ImportObserver struct{ counters *importCounters }

// Imports returns the observer to give to selected import declarations.
func (m *Monitor) Imports() ImportObserver {
	if m.cfg.Mode == Extended && m.cfg.Imports {
		return ImportObserver{counters: &m.imports}
	}
	return ImportObserver{}
}

// Phase is one measurement. Finish it once on success or failure.
type Phase struct {
	start time.Time
	timer *timer
}

// Read begins the outer file read, which may include nested batch checks.
func (o ImportObserver) Read() Phase {
	if o.counters == nil {
		return Phase{}
	}
	return Phase{start: time.Now(), timer: &o.counters.read}
}

// Validate begins validation of one batch.
func (o ImportObserver) Validate() Phase {
	if o.counters == nil {
		return Phase{}
	}
	return Phase{start: time.Now(), timer: &o.counters.validate}
}

// Write begins one write operation.
func (o ImportObserver) Write() Phase {
	if o.counters == nil {
		return Phase{}
	}
	return Phase{start: time.Now(), timer: &o.counters.write}
}

// Finish records elapsed time less the supplied nested work. Use the returned
// duration to exclude validation time from the surrounding read.
func (p Phase) Finish(nested time.Duration) time.Duration {
	if p.timer == nil {
		return 0
	}
	elapsed := max(0, time.Since(p.start)-nested)
	p.timer.record(elapsed)
	return elapsed
}

// Committed registers a count on the actual Laravel transaction boundary.
func (o ImportObserver) Committed(ctx context.Context, rows int) error {
	if o.counters == nil || rows <= 0 {
		return nil
	}
	return db.AfterCommit(ctx, func(context.Context) error {
		o.counters.rows.Add(uint64(rows))
		return nil
	})
}

package telemetry

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
)

// WritePrometheus emits one snapshot in Prometheus text format for a web server
// or a queue worker. Labels come from fixed sets only; the host supplies no
// free-form label values.
func WritePrometheus(w io.Writer, monitor *Monitor, worker bool) error {
	snapshot := monitor.Snapshot()
	role := "web"
	if worker {
		role = "worker"
	}
	var body strings.Builder
	metric := func(name, extra string, value any) {
		fmt.Fprintf(&body, "flint_%s{process=%q%s} %v\n", name, role, extra, value)
	}
	timing := func(name, label, key string, t Timing) {
		extra := fmt.Sprintf(",%s=%q", label, key)
		metric(name+"_total", extra, t.Count)
		metric(name+"_seconds_total", extra, t.Duration.Seconds())
	}
	for _, status := range slices.Sorted(maps.Keys(snapshot.HTTP)) {
		timing("http_requests", "status", status, snapshot.HTTP[status])
	}
	for _, outcome := range slices.Sorted(maps.Keys(snapshot.Jobs)) {
		timing("queue_attempts", "outcome", outcome, snapshot.Jobs[outcome])
	}
	if pool := snapshot.Pool; pool != nil {
		metric("db_open_connections", "", pool.OpenConnections)
		metric("db_in_use_connections", "", pool.InUse)
		metric("db_idle_connections", "", pool.Idle)
		metric("db_max_connections", "", pool.MaxOpenConnections)
		metric("db_waits_total", "", pool.WaitCount)
		metric("db_wait_seconds_total", "", pool.WaitDuration.Seconds())
	}
	if stats := snapshot.Imports; stats != nil {
		timing("import_batches", "phase", "validate", stats.Validate)
		timing("import_files", "phase", "read", stats.Read)
		timing("import_files", "phase", "write", stats.Write)
		metric("import_rows_total", "", stats.Rows)
	}
	cache := func(key string, stats *CacheStats) {
		if stats == nil {
			return
		}
		label := fmt.Sprintf(",cache=%q", key)
		metric("cache_hits_total", label, stats.Hits)
		metric("cache_misses_total", label, stats.Misses)
		metric("cache_evictions_total", label, stats.Evictions)
	}
	cache("l2", snapshot.L2)
	cache("arc", snapshot.ARC)
	_, err := io.WriteString(w, body.String())
	return err
}

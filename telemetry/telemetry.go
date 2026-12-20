// Package telemetry measures Laravel HTTP, queue and pool activity. A monitor
// belongs to one application process. It neither listens on a socket nor
// registers a metrics route.
package telemetry

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"sync/atomic"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/queue"
	"go.laravel.com/web"
)

// Mode selects which observers the host installs.
type Mode uint8

const (
	Off Mode = iota
	Basic
	Extended
)

// Config selects one named database pool and optional module counters.
// L2 and ARC read existing cumulative counters only, when available.
type Config struct {
	Mode       Mode
	Connection string
	Imports    bool
	L2, ARC    func() CacheStats
}

// CacheStats is a snapshot from a native cache implementation.
type CacheStats struct{ Hits, Misses, Evictions uint64 }

// Timing aggregates elapsed wall time without retaining individual requests.
type Timing struct {
	Count    uint64
	Duration time.Duration
}

// Snapshot contains bounded, process-local measurements. An unavailable
// pool or cache is absent, even if other observations are present.
type Snapshot struct {
	HTTP    map[string]Timing
	Jobs    map[string]Timing
	Pool    *sql.DBStats
	Imports *ImportStats
	L2, ARC *CacheStats
}

type timer struct {
	count atomic.Uint64
	nanos atomic.Int64
}

func (t *timer) record(d time.Duration) {
	t.nanos.Add(int64(d))
	t.count.Add(1)
}

func (t *timer) snapshot() Timing {
	return Timing{Count: t.count.Load(), Duration: time.Duration(t.nanos.Load())}
}

var statusClasses = [...]string{"other", "1xx", "2xx", "3xx", "4xx", "5xx"}

// Monitor contains only local counters and a reference to the selected pool.
// The zero value is off.
type Monitor struct {
	cfg     Config
	http    [len(statusClasses)]timer
	jobs    [queue.Failed + 1]timer
	pool    atomic.Pointer[sql.DB]
	imports importCounters
}

// New creates a monitor. Call Install once before Laravel boots.
func New(cfg Config) *Monitor { return &Monitor{cfg: cfg} }

// Install preserves host listeners and middleware. Off leaves the options
// untouched. The single JobProcessed event includes final failures as well
// as intermediate attempts, so no JobFailed listener is needed.
func (m *Monitor) Install(options *laravel.Options) {
	if m.cfg.Mode != Basic && m.cfg.Mode != Extended {
		return
	}
	prior := options.Middleware
	options.Middleware = func(stack *laravel.Middleware, cfg *config.Config) {
		if prior != nil {
			prior(stack, cfg)
		}
		stack.Global.Prepend(web.MiddlewareFunc(m.request))
	}
	options.Listeners = append(slices.Clone(options.Listeners), laravel.Listen(m.job))
	if name := m.cfg.Connection; name != "" {
		register := options.Register
		options.Register = func(r *laravel.Registrar) error {
			if register != nil {
				if err := register(r); err != nil {
					return err
				}
			}
			cfg := r.Config().Database
			if _, ok := cfg.Connections[name]; !ok && name != cfg.Default {
				return errors.New("telemetry: unknown database connection")
			}
			return nil
		}
	}
}

func (m *Monitor) observePool(ctx context.Context) {
	if m.pool.Load() != nil {
		return
	}
	if name := m.cfg.Connection; name != "" {
		ctx = db.Connection(ctx, name)
	}
	if pool := db.From(ctx).Pool(); pool != nil {
		m.pool.CompareAndSwap(nil, pool)
	}
}

func (m *Monitor) request(r *web.Request, next web.Next) (result *web.Response) {
	start := time.Now()
	defer func() {
		status := http.StatusInternalServerError
		if result != nil {
			status = result.Status
		}
		class := status / 100
		if class < 1 || class >= len(m.http) {
			class = 0
		}
		m.http[class].record(time.Since(start))
	}()
	m.observePool(r.Context())
	return next(r)
}

func (m *Monitor) job(ctx context.Context, processed queue.JobProcessed) error {
	if processed.Outcome >= 0 && int(processed.Outcome) < len(m.jobs) {
		m.jobs[processed.Outcome].record(processed.Duration)
	}
	m.observePool(ctx)
	return nil
}

// Snapshot reads the pool's native wait counts and duration at scrape time.
// It issues no queries and exposes no URLs, job names, IDs or SQL.
func (m *Monitor) Snapshot() Snapshot {
	var result Snapshot
	if m.cfg.Mode != Basic && m.cfg.Mode != Extended {
		return result
	}
	result.HTTP = make(map[string]Timing, len(m.http))
	for i, key := range statusClasses {
		result.HTTP[key] = m.http[i].snapshot()
	}
	result.Jobs = make(map[string]Timing, len(m.jobs))
	for i := range m.jobs {
		result.Jobs[queue.Outcome(i).String()] = m.jobs[i].snapshot()
	}
	if pool := m.pool.Load(); pool != nil {
		stats := pool.Stats()
		result.Pool = &stats
	}
	if m.cfg.Mode == Extended {
		if m.cfg.Imports {
			observed := m.imports.snapshot()
			result.Imports = &observed
		}
		result.L2 = cacheStats(m.cfg.L2)
		result.ARC = cacheStats(m.cfg.ARC)
	}
	return result
}

func cacheStats(read func() CacheStats) *CacheStats {
	if read == nil {
		return nil
	}
	stats := read()
	return &stats
}

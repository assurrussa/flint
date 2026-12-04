package flint

import (
	"context"
	"fmt"
	"time"

	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/internal/rbaccache"
)

// AccessInvalidation describes a published generation and the participants
// conservatively known to have changed. An empty slice means every participant.
type AccessInvalidation struct {
	Generation uint64
	Principals []Principal
}

// WatchAccessChanges observes locally published generations. The first,
// missed, or ambiguous change reconciles the whole installation. Cancel ctx to stop.
func (p *Panel) WatchAccessChanges(ctx context.Context) <-chan AccessInvalidation {
	result := make(chan AccessInvalidation)
	runtime := p.accessRuntime()
	if runtime == nil {
		close(result)
		return result
	}
	feed := runtime.cache.Watch(ctx)
	go func() {
		defer close(result)
		// A restarted watcher cannot know which generation its downstream
		// consumer has seen. Reconcile the latest publication first.
		var previous *rbac.Index
		for range feed {
			current := runtime.cache.Latest()
			if current == nil || (previous != nil && current.Generation() <= previous.Generation()) {
				continue
			}
			change := AccessInvalidation{Generation: current.Generation(), Principals: current.ChangedPrincipals(previous)}
			select {
			case <-ctx.Done():
				return
			case <-runtime.cache.Done():
				return
			case result <- change:
				previous = current
			}
		}
	}()
	return result
}

// ValidateAccessRevocationDelay checks the maximum window between successful
// RCU observations, plus the reserve required by a transport to renew a lease.
func (p *Panel) ValidateAccessRevocationDelay(delay, reserve time.Duration) error {
	cfg := p.config.Access
	if cfg == nil || delay <= 0 || reserve < 0 {
		return ErrAccessInvalid
	}
	interval, read := rbaccache.RefreshBudget(cfg.RefreshInterval)
	window := delay
	if cfg.MaxAge > 0 {
		window = min(window, cfg.MaxAge)
	}
	// A scheduled read may wait for the previous read to finish when the
	// source timeout exceeds the configured refresh interval.
	startGap := max(interval, read)
	if interval < 0 || window <= startGap || window-startGap <= read || window-startGap-read <= reserve {
		return fmt.Errorf("%w: access freshness %s must exceed start gap %s + read timeout %s + renewal reserve %s",
			ErrAccessInvalid, window, startGap, read, reserve)
	}
	return nil
}

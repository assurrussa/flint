// Package rbaccache publishes immutable access snapshots and coordinates refreshes.
package rbaccache

import (
	"context"
	"errors"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"

	"github.com/assurrussa/gocache/rcu"

	"github.com/assurrussa/flint/internal/rbac"
)

const (
	snapshotKey      = "access"
	defaultRefresh   = 30 * time.Second
	initialBusWait   = time.Second
	busRetryInterval = 250 * time.Millisecond
	refreshTimeout   = 15 * time.Second
	publishTimeout   = time.Second
	minRefreshDelay  = 20 * time.Millisecond
	maxRefreshDelay  = 100 * time.Millisecond
)

var (
	errInvalidOptions = errors.New("flint: invalid access cache options")
	errLoadSnapshot   = errors.New("could not load permissions from the source")
	errBadSnapshot    = errors.New("the source returned an invalid permissions snapshot")
	errOldSnapshot    = errors.New("the source returned a previous permissions generation")
)

// Bus broadcasts changes to every running panel instance for an installation.
type Bus interface {
	// Publish sends the committed generation. Zero requests an unconditional refresh.
	Publish(ctx context.Context, generation uint64) error
	// Run calls subscribed after each acknowledged subscription and changed upon invalidation.
	// Both callbacks are nonblocking. Run must return on cancellation and stop invoking the callbacks.
	Run(ctx context.Context, subscribed func(), changed func(uint64)) error
}

// Options controls refresh scheduling and the allowed age of a snapshot.
type Options struct {
	RefreshInterval time.Duration
	MaxAge          time.Duration `json:"age"`
	Bus             Bus
}

// Status describes access snapshot health independently of panel admission.
type Status struct {
	Available    bool          `json:"available"`
	Generation   uint64        `json:"generation"`
	LoadedAt     time.Time     `json:"loadedAt"`
	ObservedAt   time.Time     `json:"observedAt"`
	Age          time.Duration `json:"age"`
	LastError    string        `json:"lastError"`
	BusEnabled   bool          `json:"busEnabled"`
	BusConnected bool          `json:"busConnected"`
	BusLastError string        `json:"busLastError"`
	PublishError string        `json:"publishError"`
}

type snapshotEntry struct {
	index      *rbac.Index
	observedAt time.Time
	loadedAt   time.Time
}

// Cache owns the RCU index, the local update feed and a bus subscription.
type Cache struct {
	options  Options
	values   *rcu.Cache[string, snapshotEntry]
	cancel   context.CancelFunc
	stopping <-chan struct{}
	done     chan struct{}

	busConnected atomic.Bool
	busError     atomic.Pointer[string]
	publishError atomic.Pointer[string]
	lastError    atomic.Pointer[string]

	requestsMu      sync.Mutex
	awaitingInitial bool
	firstAck        chan struct{}
	pending         uint64
	announced       atomic.Uint64
	force           bool
	immediate       bool
	wake            chan struct{}
	immediateWake   chan struct{}

	watchMu  sync.Mutex
	watchers map[chan struct{}]func() bool
	stopped  bool
}

// Start schedules initial loading and binds all workers to the supplied context.
func Start(ctx context.Context, source rbac.Source, opts Options) (*Cache, error) {
	if ctx == nil || source == nil || opts.RefreshInterval < 0 || opts.MaxAge < 0 {
		return nil, errInvalidOptions
	}
	if opts.RefreshInterval == 0 {
		opts.RefreshInterval = defaultRefresh
	}

	ctx, cancel := context.WithCancel(ctx)
	cache := &Cache{
		options: opts, cancel: cancel, stopping: ctx.Done(), done: make(chan struct{}),
		awaitingInitial: opts.Bus != nil,
		firstAck:        make(chan struct{}, 1), wake: make(chan struct{}, 1),
		immediateWake: make(chan struct{}, 1), watchers: make(map[chan struct{}]func() bool),
	}
	// The library starts its first load immediately. Gate that load until the
	// Redis subscription is acknowledged or the startup wait has elapsed.
	gate := make(chan struct{})
	values, err := rcu.New(ctx, cache.loader(source, gate), rcu.WithoutPeriodicRefresh())
	if err != nil {
		cancel()
		return nil, err
	}
	cache.values = values
	var busDone <-chan struct{}
	if opts.Bus != nil {
		exited := make(chan struct{})
		busDone = exited
		go cache.runBus(ctx, exited)
	}
	go cache.run(ctx, gate, busDone)

	return cache, nil
}

func (c *Cache) loader(source rbac.Source, gate <-chan struct{}) rcu.Loader[string, snapshotEntry] {
	return func(ctx context.Context) (map[string]snapshotEntry, error) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-gate:
		}

		ctx, cancel := context.WithTimeout(ctx, refreshTimeout)
		defer cancel()
		observedAt := time.Now()
		snapshot, err := source.Load(ctx)
		if err != nil {
			return nil, errLoadSnapshot
		}
		if err := ctx.Err(); err != nil {
			return nil, errLoadSnapshot
		}
		prior, present := c.values.Get(snapshotKey)
		if present && snapshot.Generation < prior.index.Generation() {
			return nil, errOldSnapshot
		}
		index, err := rbac.NewIndex(snapshot)
		if err != nil {
			return nil, errBadSnapshot
		}
		return map[string]snapshotEntry{snapshotKey: {index: index, observedAt: observedAt, loadedAt: time.Now()}}, nil
	}
}

func (c *Cache) run(ctx context.Context, gate chan<- struct{}, busDone <-chan struct{}) {
	defer c.finish(busDone)
	c.waitForBus(ctx)
	// Freshness begins when reading the source. Starting the ticker after
	// publication would add the entire initial read to the first interval.
	timer := time.NewTicker(c.options.RefreshInterval)
	defer timer.Stop()

	close(gate)
	c.reportRefresh(ctx, c.values.WaitInitial(ctx))
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			c.takeRequests()
			c.reportRefresh(ctx, c.values.Refresh(ctx))
		case <-c.wake:
			c.refreshNotified(ctx)
		}
	}
}

func (c *Cache) finish(busDone <-chan struct{}) {
	<-c.values.Done()
	if busDone != nil {
		<-busDone
	}
	c.watchMu.Lock()
	defer c.watchMu.Unlock()
	c.stopped = true
	for watcher, stop := range c.watchers {
		stop()
		close(watcher)
		delete(c.watchers, watcher)
	}
	close(c.done)
}

func (c *Cache) waitForBus(ctx context.Context) {
	if c.options.Bus == nil {
		return
	}
	timer := time.NewTimer(initialBusWait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	case <-c.firstAck:
	}

	c.requestsMu.Lock()
	c.awaitingInitial = false
	c.requestsMu.Unlock()
}

func (c *Cache) runBus(ctx context.Context, done chan<- struct{}) {
	defer close(done)
	for ctx.Err() == nil {
		err := c.options.Bus.Run(ctx, c.subscribed, c.Notify)
		c.busConnected.Store(false)
		if ctx.Err() != nil {
			return
		}
		message := "subscription stopped"
		if err != nil {
			message = "subscription failed"
		}
		c.busError.Store(&message)
		timer := time.NewTimer(busRetryInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (c *Cache) subscribed() {
	c.busConnected.Store(true)
	c.busError.Store(nil)

	c.requestsMu.Lock()
	defer c.requestsMu.Unlock()
	if c.awaitingInitial {
		signal(c.firstAck)
		return
	}
	// Resynchronize after a successful reconnect even if no notification came in.
	c.force = true
	signal(c.wake)
}

func (c *Cache) refreshNotified(ctx context.Context) {
	c.requestsMu.Lock()
	skipWait := c.force || c.immediate
	c.requestsMu.Unlock()
	if !skipWait {
		// Coalesce changes for a bounded period starting with the first signal.
		// Randomization avoids refreshes from all subscribed instances at once.
		wait := minRefreshDelay + rand.N(maxRefreshDelay-minRefreshDelay) // #nosec G404 -- Refresh jitter only changes scheduling.
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-c.immediateWake:
		case <-timer.C:
		}
	}
	generation, force := c.takeRequests()
	current, found := c.values.Get(snapshotKey)
	if force || !found || current.index.Generation() < generation {
		c.reportRefresh(ctx, c.values.Refresh(ctx))
	}
}

func (c *Cache) takeRequests() (uint64, bool) {
	c.requestsMu.Lock()
	defer c.requestsMu.Unlock()
	select {
	case <-c.wake:
	default:
	}
	select {
	case <-c.immediateWake:
	default:
	}
	value, force := c.pending, c.force
	c.pending, c.force, c.immediate = 0, false, false

	return value, force
}

func (c *Cache) reportRefresh(ctx context.Context, err error) {
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		message := errLoadSnapshot.Error()
		switch {
		case errors.Is(err, errBadSnapshot):
			message = errBadSnapshot.Error()
		case errors.Is(err, errOldSnapshot):
			message = errOldSnapshot.Error()
		}
		c.lastError.Store(&message)
		return
	}

	c.lastError.Store(nil)
	c.watchMu.Lock()
	defer c.watchMu.Unlock()
	for watcher := range c.watchers {
		signal(watcher)
	}
}

func (c *Cache) isAvailable(entry snapshotEntry, found bool) bool {
	select {
	case <-c.stopping:
		return false
	default:
	}
	return found && (c.options.MaxAge == 0 || time.Since(entry.observedAt) < c.options.MaxAge)
}

// Current returns one published generation for a complete authorization decision.
func (c *Cache) Current() (*rbac.Index, error) {
	index, _, _, err := c.CurrentObserved()
	if err != nil {
		return nil, err
	}
	return index, nil
}

// CurrentObserved returns one published generation and its authoritative read window.
// The expired generation is returned as metadata for consumers fencing older results.
func (c *Cache) CurrentObserved() (index *rbac.Index, observedAt, validUntil time.Time, err error) {
	entry, found := c.values.Get(snapshotKey)
	if found && c.options.MaxAge > 0 {
		validUntil = entry.observedAt.Add(c.options.MaxAge)
	}
	if !c.isAvailable(entry, found) {
		return entry.index, entry.observedAt, validUntil, rbac.ErrUnavailable
	}
	return entry.index, entry.observedAt, validUntil, nil
}

// Latest returns the last published generation, including expired snapshots.
// It is for comparing generations, never for making authorization decisions.
func (c *Cache) Latest() *rbac.Index {
	entry, _ := c.values.Get(snapshotKey)
	return entry.index
}

// RefreshBudget is the maximum scheduled interval plus the reader deadline.
func RefreshBudget(configured time.Duration) (interval, readTimeout time.Duration) {
	if configured == 0 {
		configured = defaultRefresh
	}
	return configured, refreshTimeout
}

// Initialized reports whether this runtime has ever published a validated snapshot.
func (c *Cache) Initialized() bool {
	_, found := c.values.Get(snapshotKey)
	return found
}

// WaitReady waits for a currently usable snapshot, including across failed loads.
func (c *Cache) WaitReady(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := c.Current(); err == nil {
		return nil
	}

	watchCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	updates := c.Watch(watchCtx)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-c.stopping:
			return rbac.ErrUnavailable
		case _, open := <-updates:
			if !open {
				if err := ctx.Err(); err != nil {
					return err
				}
				return rbac.ErrUnavailable
			}
			if _, err := c.Current(); err == nil {
				return ctx.Err()
			}
		}
	}
}

// Status reports the last installed snapshot, even if access checks have expired.
func (c *Cache) Status() Status {
	entry, found := c.values.Get(snapshotKey)
	status := Status{
		Available: c.isAvailable(entry, found), LoadedAt: entry.loadedAt, ObservedAt: entry.observedAt,
		BusEnabled: c.options.Bus != nil, BusConnected: c.busConnected.Load(),
	}
	if found {
		status.Generation, status.Age = entry.index.Generation(), time.Since(entry.observedAt)
	}
	if message := c.lastError.Load(); message != nil {
		status.LastError = *message
	}
	if message := c.busError.Load(); message != nil {
		status.BusLastError = *message
	}

	if message := c.publishError.Load(); message != nil {
		status.PublishError = *message
	}

	return status
}

// Watch returns coalesced indications that a snapshot has been published. Read
// Current after each indication. The watcher closes on cancellation or shutdown.
func (c *Cache) Watch(ctx context.Context) <-chan struct{} {
	ch := make(chan struct{}, 1)
	c.watchMu.Lock()
	defer c.watchMu.Unlock()
	if c.stopped || ctx.Err() != nil {
		close(ch)
		return ch
	}
	c.watchers[ch] = context.AfterFunc(ctx, func() {
		c.watchMu.Lock()
		defer c.watchMu.Unlock()
		if _, ok := c.watchers[ch]; ok {
			delete(c.watchers, ch)
			close(ch)
		}
	})
	if _, ok := c.values.Get(snapshotKey); ok {
		signal(ch)
	}
	return ch
}

// Superseded reports whether a newer generation has been announced or
// installed. The normal RCU decision remains valid for in-flight work.
func (c *Cache) Superseded(generation uint64) bool {
	if generation < c.announced.Load() {
		return true
	}
	current, ok := c.values.Get(snapshotKey)
	return ok && generation < current.index.Generation()
}

// Notify schedules a local refresh if generation is newer. Zero forces a refresh.
func (c *Cache) Notify(generation uint64) {
	c.notify(generation, false)
}

func (c *Cache) notify(generation uint64, immediate bool) {
	if prior, ok := c.values.Get(snapshotKey); ok && generation != 0 && generation <= prior.index.Generation() {
		return
	}
	c.requestsMu.Lock()
	defer c.requestsMu.Unlock()
	c.pending = max(c.pending, generation)
	// Preserve the highest known version while requests are coalesced,
	// during the load itself and if a refresh fails.
	c.announced.Store(max(c.announced.Load(), generation))
	c.force = c.force || generation == 0
	c.immediate = c.immediate || immediate
	signal(c.wake)
	if immediate {
		signal(c.immediateWake)
	}
}

// WaitGeneration triggers an immediate local refresh when needed and waits
// until the cache publishes at least generation, ctx ends, or the cache stops.
func (c *Cache) WaitGeneration(ctx context.Context, generation uint64) error {
	if generation == 0 {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if c.hasGeneration(generation) {
		return nil
	}

	watchCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	updates := c.Watch(watchCtx)
	c.notify(generation, true)
	if c.hasGeneration(generation) {
		return nil
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-c.stopping:
			return rbac.ErrUnavailable
		case _, open := <-updates:
			if !open {
				if err := ctx.Err(); err != nil {
					return err
				}
				return rbac.ErrUnavailable
			}
			if c.hasGeneration(generation) {
				return nil
			}
		}
	}
}

func (c *Cache) hasGeneration(generation uint64) bool {
	entry, found := c.values.Get(snapshotKey)
	return found && entry.index.Generation() >= generation
}

// PublishChange schedules local refresh and sends the invalidation to other
// instances. Call it only after a successful commit. A bus failure leaves the
// local wake and the periodic refresh of other instances in place.
func (c *Cache) PublishChange(ctx context.Context, generation uint64) error {
	c.Notify(generation)
	if c.options.Bus == nil {
		return nil
	}
	err := Publish(ctx, c.options.Bus, generation)
	if err != nil {
		message := "invalidation publication failed"
		c.publishError.Store(&message)
	} else {
		c.publishError.Store(nil)
	}

	return err
}

// Publish sends a committed generation from a caller without a local cache.
func Publish(ctx context.Context, bus Bus, generation uint64) error {
	if bus == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, publishTimeout)
	defer cancel()
	return bus.Publish(ctx, generation)
}

// Done closes once the cache and its subscription and notification workers have stopped.
func (c *Cache) Done() <-chan struct{} { return c.done }

// Close cancels the workers and waits for shutdown.
func (c *Cache) Close() {
	c.cancel()
	<-c.done
}

func signal(ch chan<- struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

package rbaccache_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/internal/rbaccache"
)

var errSource = errors.New("fixture source failed")

func TestSupersededWhileReloadIsPending(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		data := &catalog{}
		data.generation.Store(3)
		cache := start(t, &source{catalog: data}, rbaccache.Options{RefreshInterval: time.Hour})
		if err := cache.WaitReady(t.Context()); err != nil {
			t.Fatal(err)
		}
		if cache.Superseded(3) || !cache.Superseded(2) {
			t.Fatal("unexpected initial snapshot")
		}
		data.generation.Store(5)
		cache.Notify(5)
		cache.Notify(4)
		if !cache.Superseded(3) || !cache.Superseded(4) {
			t.Fatal("stale generation accepted before reload")
		}
		if index, err := cache.Current(); err != nil || index.Generation() != 3 {
			t.Fatal("ordinary snapshot changed before reload")
		}
		time.Sleep(time.Second)
		if index, err := cache.Current(); err != nil || index.Generation() != 5 || cache.Superseded(5) {
			t.Fatal("refresh did not converge")
		}
	})
}

func TestFreshnessStartsBeforeReadingSnapshot(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		catalog := &catalog{}
		catalog.generation.Store(1)
		started := make(chan time.Time, 1)
		cache := start(t, &source{catalog: catalog, beforeLoad: func(context.Context) {
			started <- time.Now()
			time.Sleep(4 * time.Second)
		}}, rbaccache.Options{RefreshInterval: time.Hour, MaxAge: 5 * time.Second})
		before := <-started
		if err := cache.WaitReady(t.Context()); err != nil {
			t.Fatal(err)
		}
		index, observedAt, deadline, err := cache.CurrentObserved()
		if err != nil || index.Generation() != 1 || !observedAt.Equal(before) || deadline.Sub(before) != 5*time.Second {
			t.Fatalf("incorrect authorization observation: %v, %v, %v, %v", index, observedAt, deadline, err)
		}
		time.Sleep(time.Second)
		if _, err := cache.Current(); !errors.Is(err, rbac.ErrUnavailable) {
			t.Fatalf("slow publication extended the old snapshot: %v", err)
		}
	})
}

func TestPeriodicRefreshStartsFromInitialObservation(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		catalog := &catalog{}
		catalog.generation.Store(1)
		cache := start(t, &source{catalog: catalog, beforeLoad: func(context.Context) {
			time.Sleep(12 * time.Second)
		}}, rbaccache.Options{RefreshInterval: 30 * time.Second, MaxAge: 50 * time.Second})
		if err := cache.WaitReady(t.Context()); err != nil {
			t.Fatal(err)
		}
		initial := cache.Status()
		catalog.generation.Store(2)
		// By the initial observation's expiry, the periodic refresh should
		// have read and published generation 2 even without a notification.
		time.Sleep(time.Until(initial.ObservedAt.Add(50 * time.Second)))
		index, err := cache.Current()
		if err != nil || index.Generation() != 2 {
			t.Fatalf("periodic refresh left a freshness gap: index %v, error %v", index, err)
		}
	})
}

var member = panel.Principal{Namespace: "laravel", Subject: "operator"}

type catalog struct {
	generation  atomic.Uint64
	unavailable atomic.Bool
}

type source struct {
	catalog    *catalog
	calls      atomic.Int64
	beforeLoad func(context.Context)
}

func (s *source) Load(ctx context.Context) (rbac.Snapshot, error) {
	s.calls.Add(1)
	generation := s.catalog.generation.Load()
	if s.beforeLoad != nil {
		s.beforeLoad(ctx)
	}
	if s.catalog.unavailable.Load() {
		return rbac.Snapshot{}, errSource
	}
	snapshot := rbac.Snapshot{Generation: generation}
	if generation == 1 {
		snapshot.Members = []panel.Principal{member}
	}
	return snapshot, nil
}

type fanout struct {
	mu   sync.Mutex
	subs map[chan uint64]struct{}
}

type subscriber struct {
	bus     *fanout
	enabled atomic.Bool
	drop    chan struct{}
	started chan struct{}
	ack     <-chan struct{}
}

func newSubscriber(bus *fanout) *subscriber {
	instance := &subscriber{bus: bus, drop: make(chan struct{}, 1), started: make(chan struct{}, 1)}
	instance.enabled.Store(true)
	return instance
}

func (s *subscriber) Publish(_ context.Context, generation uint64) error {
	s.bus.mu.Lock()
	defer s.bus.mu.Unlock()
	for events := range s.bus.subs {
		select {
		case events <- generation:
		default:
		}
	}
	return nil
}

func (s *subscriber) Run(ctx context.Context, subscribed func(), changed func(uint64)) error {
	if !s.enabled.Load() {
		return errSource
	}
	select {
	case s.started <- struct{}{}:
	default:
	}
	if s.ack != nil {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-s.ack:
		}
	}
	events := make(chan uint64, 32)
	s.bus.mu.Lock()
	s.bus.subs[events] = struct{}{}
	s.bus.mu.Unlock()
	defer func() {
		s.bus.mu.Lock()
		defer s.bus.mu.Unlock()
		delete(s.bus.subs, events)
	}()
	subscribed()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-s.drop:
			return errSource
		case event := <-events:
			changed(event)
		}
	}
}

func TestFanoutResyncAndIgnoreAppliedGenerations(t *testing.T) {
	t.Parallel()
	catalog := &catalog{}
	catalog.generation.Store(1)
	hub := &fanout{subs: make(map[chan uint64]struct{})}
	firstSub, secondSub := newSubscriber(hub), newSubscriber(hub)
	firstSource, secondSource := &source{catalog: catalog}, &source{catalog: catalog}
	first := start(t, firstSource, rbaccache.Options{Bus: firstSub, RefreshInterval: time.Hour})
	second := start(t, secondSource, rbaccache.Options{Bus: secondSub, RefreshInterval: time.Hour})

	index1 := waitGeneration(t, first, 1)
	_ = waitGeneration(t, second, 1)
	catalog.generation.Store(2)
	if err := first.PublishChange(t.Context(), 2); err != nil {
		t.Fatal(err)
	}
	for _, index := range []*rbac.Index{waitGeneration(t, first, 2), waitGeneration(t, second, 2)} {
		if index.Member(member) {
			t.Fatal("revocation did not apply")
		}
	}
	if !index1.Member(member) {
		t.Fatal("refresh mutated a previously published generation")
	}

	firstCalls, secondCalls := firstSource.calls.Load(), secondSource.calls.Load()
	if err := firstSub.Publish(t.Context(), 2); err != nil {
		t.Fatal(err)
	}
	time.Sleep(130 * time.Millisecond)
	if firstSource.calls.Load() != firstCalls || secondSource.calls.Load() != secondCalls {
		t.Fatal("duplicate invalidation read the source again")
	}

	secondSub.enabled.Store(false)
	secondSub.drop <- struct{}{}
	waitFor(t, func() bool { return !second.Status().BusConnected })
	catalog.generation.Store(3)
	if err := first.PublishChange(t.Context(), 3); err != nil {
		t.Fatal(err)
	}
	_ = waitGeneration(t, first, 3)
	if second.Status().Generation != 2 {
		t.Fatal("disconnected subscriber unexpectedly received the event")
	}
	secondSub.enabled.Store(true)
	_ = waitGeneration(t, second, 3)
}

func TestInvalidationWhileInitialSnapshotIsLoading(t *testing.T) {
	t.Parallel()
	catalog := &catalog{}
	catalog.generation.Store(1)
	hub := &fanout{subs: make(map[chan uint64]struct{})}
	sub := newSubscriber(hub)
	ack := make(chan struct{})
	sub.ack = ack

	readStarted := make(chan struct{})
	releaseInitial := make(chan struct{})
	initial := sync.Once{}
	load := &source{catalog: catalog, beforeLoad: func(ctx context.Context) {
		initial.Do(func() {
			close(readStarted)
			select {
			case <-ctx.Done():
			case <-releaseInitial:
			}
		})
	}}
	cache := start(t, load, rbaccache.Options{Bus: sub, RefreshInterval: time.Hour})
	waitSignal(t, sub.started)
	if load.calls.Load() != 0 {
		t.Fatal("initial source read ran before subscription ACK")
	}
	close(ack)
	waitSignal(t, readStarted)
	if _, err := cache.Current(); !errors.Is(err, rbac.ErrUnavailable) {
		t.Fatalf("initial snapshot still loading, Current returned %v", err)
	}
	catalog.generation.Store(2)
	if err := sub.Publish(t.Context(), 2); err != nil {
		t.Fatal(err)
	}
	close(releaseInitial)
	if index := waitGeneration(t, cache, 2); index.Member(member) {
		t.Fatal("revocation arriving during startup was lost")
	}
}

func TestStartsFromSourceWithoutRedisAndResyncsAfterAck(t *testing.T) {
	t.Parallel()
	catalog := &catalog{}
	catalog.generation.Store(1)
	sub := newSubscriber(&fanout{subs: make(map[chan uint64]struct{})})
	sub.enabled.Store(false)
	cache := start(t, &source{catalog: catalog}, rbaccache.Options{Bus: sub, RefreshInterval: time.Hour})
	_ = waitGeneration(t, cache, 1)
	if status := cache.Status(); !status.BusEnabled || status.BusConnected || status.BusLastError == "" {
		t.Fatalf("want unavailable bus status, got %+v", status)
	}
	catalog.generation.Store(2)
	sub.enabled.Store(true)
	_ = waitGeneration(t, cache, 2)
}

func TestSnapshotExpiryAndRecovery(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name   string
		maxAge time.Duration
	}{
		{name: "bounded", maxAge: 80 * time.Millisecond},
		{name: "unbounded"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			catalog := &catalog{}
			catalog.generation.Store(1)
			catalog.unavailable.Store(true)
			cache := start(t, &source{catalog: catalog}, rbaccache.Options{
				RefreshInterval: 20 * time.Millisecond, MaxAge: test.maxAge,
			})
			waitFor(t, func() bool { return cache.Status().LastError != "" })
			if _, err := cache.Current(); !errors.Is(err, rbac.ErrUnavailable) {
				t.Fatalf("missing snapshot: Current returned %v", err)
			}
			catalog.unavailable.Store(false)
			_ = waitGeneration(t, cache, 1)
			catalog.unavailable.Store(true)
			waitFor(t, func() bool { return cache.Status().Age > 100*time.Millisecond && cache.Status().LastError != "" })
			status := cache.Status()
			if status.Generation != 1 || status.LoadedAt.IsZero() || status.LastError == errSource.Error() {
				t.Fatalf("failure discarded prior metadata or disclosed details: %+v", status)
			}
			_, err := cache.Current()
			if test.maxAge > 0 && !errors.Is(err, rbac.ErrUnavailable) {
				t.Fatalf("expired snapshot: Current returned %v", err)
			}
			if test.maxAge == 0 && err != nil {
				t.Fatal(err)
			}
			catalog.generation.Store(2)
			catalog.unavailable.Store(false)
			_ = waitGeneration(t, cache, 2)
		})
	}
}

func TestWaitReadyWaitsPastFailedInitialLoad(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		catalog := &catalog{}
		catalog.unavailable.Store(true)
		load := &source{catalog: catalog}
		cache := start(t, load, rbaccache.Options{RefreshInterval: time.Hour})
		synctest.Wait()
		if cache.Initialized() || cache.Status().LastError == "" {
			t.Fatal("failed load unexpectedly initialized cache or did not report its failure")
		}

		first := waitingForReady(t, t.Context(), cache)
		second := waitingForReady(t, t.Context(), cache)
		if calls := load.calls.Load(); calls != 1 {
			t.Fatalf("readiness waiters caused source reads: %d calls", calls)
		}

		catalog.unavailable.Store(false)
		cache.Notify(0)
		for _, pending := range []<-chan error{first, second} {
			if err := <-pending; err != nil {
				t.Fatal(err)
			}
		}
		if status := cache.Status(); !cache.Initialized() || !status.Available || status.Generation != 0 {
			t.Fatalf("empty generation is ready after a successful load: %+v", status)
		}
	})
}

func TestWaitReadyRespectsExpiryCancellationAndShutdown(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		runCtx, stop := context.WithCancel(t.Context())
		defer stop()
		cache, err := rbaccache.Start(runCtx, &source{catalog: &catalog{}}, rbaccache.Options{
			RefreshInterval: time.Hour, MaxAge: time.Second,
		})
		if err != nil {
			t.Fatal(err)
		}
		defer cache.Close()
		if err := cache.WaitReady(t.Context()); err != nil {
			t.Fatal(err)
		}

		time.Sleep(2 * time.Second)
		if !cache.Initialized() || cache.Status().Available {
			t.Fatal("expiration must keep initialization history and clear readiness")
		}

		waitCtx, cancel := context.WithCancel(t.Context())
		defer cancel()
		caller := waitingForReady(t, waitCtx, cache)
		runtime := waitingForReady(t, t.Context(), cache)
		cancel()
		if err := <-caller; !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled readiness wait: %v", err)
		}
		stop()
		if err := <-runtime; !errors.Is(err, rbac.ErrUnavailable) {
			t.Fatalf("readiness wait on shutdown: %v", err)
		}
	})
}

func waitingForReady(t *testing.T, ctx context.Context, cache *rbaccache.Cache) <-chan error {
	t.Helper()
	result := make(chan error, 1)
	go func() { result <- cache.WaitReady(ctx) }()
	synctest.Wait()
	select {
	case err := <-result:
		t.Fatalf("readiness wait returned before a usable snapshot: %v", err)
	default:
	}
	return result
}

func TestWatcherCoalescesAndClosesWithRuntime(t *testing.T) {
	t.Parallel()
	catalog := &catalog{}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cache, err := rbaccache.Start(ctx, &source{catalog: catalog}, rbaccache.Options{RefreshInterval: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cache.Close)
	changes := cache.Watch(t.Context())
	_ = waitGeneration(t, cache, 0)
	for i := uint64(1); i <= 3; i++ {
		catalog.generation.Store(i)
		cache.Notify(i)
		_ = waitGeneration(t, cache, i)
	}
	waitSignal(t, changes)
	cancel()
	waitSignal(t, cache.Done())
	for range changes {
		// Drain the last indication if it raced with the cancellation.
	}
}

func TestWaitGenerationBypassesCoalescingJitterAndRespectsLifecycle(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		data := &catalog{}
		data.generation.Store(1)
		runCtx, stop := context.WithCancel(t.Context())
		defer stop()
		cache, err := rbaccache.Start(runCtx, &source{catalog: data}, rbaccache.Options{RefreshInterval: time.Hour})
		if err != nil {
			t.Fatal(err)
		}
		defer cache.Close()
		if err := cache.WaitReady(t.Context()); err != nil {
			t.Fatal(err)
		}

		// Already-installed or zero generation returns immediately without waiting.
		if err := cache.WaitGeneration(t.Context(), 0); err != nil {
			t.Fatalf("generation 0 wait: %v", err)
		}
		if err := cache.WaitGeneration(t.Context(), 1); err != nil {
			t.Fatalf("current generation wait: %v", err)
		}

		// Even if an ordinary Notify started the coalescing jitter timer, WaitGeneration
		// wakes the refresh immediately before the 20ms minimum delay elapses.
		data.generation.Store(2)
		cache.Notify(2)
		synctest.Wait()
		started := time.Now()
		if err := cache.WaitGeneration(t.Context(), 2); err != nil {
			t.Fatalf("WaitGeneration(2): %v", err)
		}
		if elapsed := time.Since(started); elapsed != 0 {
			t.Fatalf("WaitGeneration waited %v instead of bypassing coalescing delay", elapsed)
		}
		if index, err := cache.Current(); err != nil || index.Generation() != 2 {
			t.Fatalf("cache after WaitGeneration(2): index=%v err=%v", index, err)
		}

		// Cancellation and shutdown unblock waiters cleanly.
		waitCtx, cancel := context.WithCancel(t.Context())
		canceled := make(chan error, 1)
		go func() { canceled <- cache.WaitGeneration(waitCtx, 3) }()
		synctest.Wait()
		cancel()
		if err := <-canceled; !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled WaitGeneration: %v", err)
		}

		stopped := make(chan error, 1)
		go func() { stopped <- cache.WaitGeneration(t.Context(), 3) }()
		synctest.Wait()
		stop()
		if err := <-stopped; !errors.Is(err, rbac.ErrUnavailable) {
			t.Fatalf("shutdown WaitGeneration: %v", err)
		}
	})
}

func start(t *testing.T, source rbac.Source, options rbaccache.Options) *rbaccache.Cache {
	t.Helper()
	cache, err := rbaccache.Start(t.Context(), source, options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cache.Close)
	return cache
}

func waitGeneration(t *testing.T, cache *rbaccache.Cache, generation uint64) *rbac.Index {
	t.Helper()
	var index *rbac.Index
	waitFor(t, func() bool {
		index, _ = cache.Current()
		return index != nil && index.Generation() == generation
	})
	return index
}

func waitFor(t *testing.T, ready func() bool) {
	t.Helper()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for !ready() {
		select {
		case <-deadline.C:
			t.Fatal("timed out waiting for cache state")
		case <-tick.C:
		}
	}
}

func waitSignal(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for signal")
	}
}

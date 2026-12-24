package e2etest_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint"
)

func TestAccessRestartsAfterLifetimeCancellation(t *testing.T) {
	t.Parallel()
	source := readOnlyAccessSource{flint.AccessSnapshot{Generation: 1}}
	panel := flint.New(flint.Config{}, flint.Access(flint.AccessConfig{Headless: true, Source: source}))
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "review_"))
	lifetime, stop := context.WithCancel(client.Context())
	defer stop()
	if err := panel.Access().Start(lifetime); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)

	views := panel.Access().Watch(client.Context())
	stop()
	select {
	case <-views:
	case <-time.After(time.Second):
		t.Fatal("old watcher failed to wake")
	}
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	waitForAccess(t, panel)
	if got := panel.Access().Status().Generation; got != 1 {
		t.Fatalf("restarted generation = %d", got)
	}
}

type accessPublicationBus struct {
	changes chan uint64
}

func (b accessPublicationBus) Run(ctx context.Context, subscribed func(), _ func(uint64)) error {
	subscribed()
	<-ctx.Done()
	return ctx.Err()
}

func (b accessPublicationBus) Publish(ctx context.Context, generation uint64) error {
	select {
	case b.changes <- generation:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type accessMutationFixture struct {
	readOnlyAccessSource
	err     error
	applied int
}

func (s *accessMutationFixture) Apply(context.Context, flint.Principal, flint.AccessChange) (uint64, error) {
	s.applied++
	return 2, s.err
}

func TestAccessManagementPublishesWithStartedBus(t *testing.T) {
	t.Parallel()
	actor := flint.Principal{Namespace: "staff", Subject: "manager"}
	bus := accessPublicationBus{changes: make(chan uint64, 1)}
	source := &accessMutationFixture{}
	panel := flint.New(flint.Config{}, flint.Access(flint.AccessConfig{Headless: true, Source: source, Bus: bus}))
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "review_"))
	ctx := flint.WithPrincipal(client.Context(), actor)
	change := flint.AccessChange{ExpectedGeneration: 1, Operation: flint.AccessAddMember, Principal: actor}
	if _, err := panel.Access().Change(ctx, change); !errors.Is(err, flint.ErrAccessUnavailable) || source.applied != 0 {
		t.Fatalf("write before starting broadcast = %v, calls = %d", err, source.applied)
	}

	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	waitForAccess(t, panel)
	source.err = errors.New("source unavailable")
	if _, err := panel.Access().Change(ctx, change); !errors.Is(err, flint.ErrAccessUnavailable) || !errors.Is(err, source.err) {
		t.Fatalf("source error = %v", err)
	}
	select {
	case got := <-bus.changes:
		t.Fatalf("failed write published generation %d", got)
	default:
	}

	source.err = nil
	if generation, err := panel.Access().Change(ctx, change); generation != 2 || err != nil {
		t.Fatalf("committed generation = %d, err = %v", generation, err)
	}
	select {
	case got := <-bus.changes:
		if got != 2 {
			t.Errorf("published generation %d", got)
		}
	default:
		t.Fatal("committed write did not publish")
	}
}

func TestAccessBootstrapPublishesCommittedGeneration(t *testing.T) {
	t.Parallel()
	bus := accessPublicationBus{changes: make(chan uint64, 1)}
	panel := flint.New(flint.Config{}, flint.Access(flint.AccessConfig{
		Headless:              true,
		Bus:                   bus,
		VerifyBootstrapTarget: bootstrapStaff("manager"),
		Policies:              &flint.AccessPolicies{Admission: bootstrapStaffAdmission("manager")},
	}))
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "review_"))
	client.Command("migrate --force").AssertSuccessful()
	client.Command("flint:admin:access:bootstrap staff manager").AssertSuccessful()

	select {
	case gen := <-bus.changes:
		if gen != 1 {
			t.Errorf("bootstrap broadcast generation %d", gen)
		}
	default:
		t.Fatal("bootstrap did not publish a committed generation")
	}
}

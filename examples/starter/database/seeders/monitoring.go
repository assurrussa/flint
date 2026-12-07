// This fixture populates the native Laravel stores, not the panel's view.
package seeders

import (
	"context"
	"errors"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/queue"
	"go.laravel.com/workflow"
)

const (
	MonitorScenario = "starter.demo-orders.v1"
	MonitorQueue    = "flint-demo"
	MonitorStep     = "prepare demo order"
	MonitorError    = "demo warehouse unavailable"
)

var Monitoring = laravel.Seeder{Name: "demo-monitoring", Run: seedMonitoring}

// MonitorJob deliberately does nothing when consumed. It never sends mail or
// contacts third-party services.
type MonitorJob struct{}

func (MonitorJob) Handle(context.Context) error { return nil }

func seedMonitoring(ctx context.Context) error {
	// db:seed holds a transaction while it calls the fixture. Native workflow
	// stores own their writes independently, so wait for that transaction to end.
	return db.AfterCommit(ctx, addMonitoringFixtures)
}

func addMonitoringFixtures(ctx context.Context) error {
	native := queue.From(ctx)
	counts, supported, err := native.Sizes(ctx, "database", MonitorQueue)
	if err != nil {
		return err
	}
	if !supported {
		return errors.New("monitor demo requires the local database queue")
	}
	if err := seedMonitorRuns(ctx); err != nil {
		return err
	}

	for i := counts.Pending; i < 3; i++ {
		if _, err := queue.OnConnection("database").OnQueue(MonitorQueue).Dispatch(ctx, MonitorJob{}); err != nil {
			return err
		}
	}
	for i := counts.Delayed; i < 2; i++ {
		if _, err := queue.OnConnection("database").OnQueue(MonitorQueue).
			Delay(30*time.Minute).Dispatch(ctx, MonitorJob{}); err != nil {
			return err
		}
	}
	return nil
}

func seedMonitorRuns(ctx context.Context) error {
	store := workflow.From(ctx).Store()
	now := time.Now()
	for _, item := range []struct {
		id     workflow.RunID
		status workflow.Status
	}{
		{"dbca1000-11aa-45ab-9c00-000000000001", workflow.Completed},
		{"dbca1000-11aa-45ab-9c00-000000000002", workflow.Failed},
		{"dbca1000-11aa-45ab-9c00-000000000003", workflow.Cancelled},
	} {
		if err := seedMonitorRun(ctx, store, item.id, item.status, now); err != nil {
			return err
		}
	}
	return nil
}

func seedMonitorRun(ctx context.Context, store workflow.Store, id workflow.RunID, status workflow.Status, now time.Time) error {
	if _, found, err := store.Find(ctx, id); found || err != nil {
		return err
	}
	if _, err := store.Create(ctx, workflow.NewRun{
		ID: id, Workflow: MonitorScenario, Input: "{}", WakeAt: now, CreatedAt: now.Add(-time.Minute),
	}); err != nil {
		return err
	}
	if status == workflow.Cancelled {
		_, err := store.Cancel(ctx, id, "demo order cancelled", now)
		return err
	}
	claim, err := store.Claim(ctx, id, time.Minute)
	if err != nil {
		return err
	}
	var failure string
	tries := 1
	if status == workflow.Failed {
		failure, tries = MonitorError, 2
	}
	if err := store.Record(ctx, id, claim.Lease, workflow.Entry{
		Kind: workflow.KindStep, Name: MonitorStep, Status: status, Tries: tries,
		StartedAt: now.Add(-time.Minute), FinishedAt: now, Error: failure,
	}); err != nil {
		return err
	}
	return store.Release(ctx, id, claim.Lease, workflow.Outcome{Status: status, Error: failure}, now)
}

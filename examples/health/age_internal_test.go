package healthpanel

import (
	"testing"
	"time"

	health "github.com/spatie/laravel-health-go"
)

func TestReportAgeAndMissingChecks(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_800_000_000, 0)
	snapshot := &health.Snapshot{FinishedAt: now.Unix(), CheckResults: []health.Result{
		{Name: "Other", Status: health.OK}, {Name: "Schedule", Status: health.OK},
	}}
	if got := rows(nil, now, time.Minute); len(got) != 1 || got[0].Detail != "No data" {
		t.Fatalf("unexpected initial state: %+v", got)
	}
	for _, elapsed := range []time.Duration{-time.Second, time.Minute + time.Second} {
		got := rows(snapshot, now.Add(elapsed), time.Minute)
		if len(got) < 2 || got[0].Detail != "No fresh data" {
			t.Fatalf("trusted an out-of-date report: %+v", got)
		}
	}
	got := rows(snapshot, now.Add(time.Minute), time.Minute)
	if len(got) != 4 || got[0].Detail != "No reliable result" || got[1].Detail != "Signal received" ||
		got[2].Detail != "2027-01-15 08:00:00 UTC" || got[3].Detail != "1 minute" || got[3].Details["ru"] != "1 мин" {
		t.Fatalf("missing result or wrong time at the age limit: %+v", got)
	}
	for _, status := range []health.Status{health.Skipped, health.Crashed, health.Warning, "unknown"} {
		snapshot.CheckResults[1].Status = status
		if got := rows(snapshot, now, time.Minute); got[1].Detail != "No reliable result" {
			t.Fatalf("trusted status %q", status)
		}
	}
}

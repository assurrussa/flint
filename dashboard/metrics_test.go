package dashboard_test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/dashboard"
)

type metricOrder struct {
	ID        int64
	TenantID  int64
	Amount    int64
	CreatedAt time.Time
}

func TestPeriodBounds(t *testing.T) {
	t.Parallel()
	now := func() time.Time { return time.Date(2026, 6, 15, 14, 30, 0, 0, time.UTC) }
	for _, tc := range []struct {
		name   string
		period dashboard.Period
		valid  bool
	}{
		{"last 7 days", dashboard.Last7Days().WithNow(now), true},
		{"last 30 days", dashboard.Last30Days().WithNow(now), true},
		{"last 90 days", dashboard.Last90Days().WithNow(now), true},
		{"this month", dashboard.ThisMonth().WithNow(now), true},
		{"custom valid", dashboard.CustomPeriod(now().Add(-48*time.Hour), now()), true},
		{"custom reversed", dashboard.CustomPeriod(now(), now().Add(-time.Hour)), false},
	} {
		w := dashboard.CountModel(dashboard.Metric(tc.name, tc.name), "created_at", tc.period,
			func(_ *web.Request, q *model.Builder[metricOrder]) (*model.Builder[metricOrder], error) {
				return q, nil
			})
		if (w.Load != nil) != tc.valid {
			t.Errorf("%s: load non-nil = %v, want %v", tc.name, w.Load != nil, tc.valid)
		}
	}
}

func TestModelMetricsAndTrends(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	t.Parallel()

	dsn := "sqlite:" + filepath.Join(t.TempDir(), "metrics.sqlite")
	app := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": dsn}))

	ctx := app.Context()
	if err := schema.Create(ctx, "metric_orders", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("tenant_id")
		table.BigInteger("amount")
		table.DateTime("created_at")
	}); err != nil {
		t.Fatal(err)
	}

	fixedNow := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return fixedNow }
	seed := []metricOrder{
		// Current 7 days: [June 9, June 16)
		{TenantID: 1, Amount: 100, CreatedAt: time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)},
		{TenantID: 1, Amount: 200, CreatedAt: time.Date(2026, 6, 15, 11, 0, 0, 0, time.UTC)},
		{TenantID: 1, Amount: 150, CreatedAt: time.Date(2026, 6, 12, 9, 0, 0, 0, time.UTC)},
		// Previous 7 days: [June 2, June 9)
		{TenantID: 1, Amount: 100, CreatedAt: time.Date(2026, 6, 5, 9, 0, 0, 0, time.UTC)},
		{TenantID: 1, Amount: 200, CreatedAt: time.Date(2026, 6, 6, 9, 0, 0, 0, time.UTC)},
		// Different tenant (must be excluded by scope)
		{TenantID: 2, Amount: 9999, CreatedAt: time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)},
	}
	for i := range seed {
		if err := model.Create(ctx, &seed[i]); err != nil {
			t.Fatal(err)
		}
	}

	scope := func(_ *web.Request, q *model.Builder[metricOrder]) (*model.Builder[metricOrder], error) {
		return q.WhereEq("tenant_id", 1), nil
	}
	req := web.NewRequest(httptest.NewRequestWithContext(ctx, http.MethodGet, "/admin", nil)).WithContext(ctx)
	period := dashboard.Last7Days().WithNow(clock)
	checkModelMetrics(t, req, period, scope)
	checkModelTrends(t, req, clock, scope)
}

func checkModelMetrics(
	t *testing.T, req *web.Request, period dashboard.Period,
	scope func(*web.Request, *model.Builder[metricOrder]) (*model.Builder[metricOrder], error),
) {
	t.Helper()
	countW := dashboard.CountModel(dashboard.Metric("orders", "Orders"), "created_at", period, scope)
	data, err := countW.Load(req)
	if err != nil {
		t.Fatalf("CountModel failed: %v", err)
	}
	if data.Value != "3" || data.Delta == nil || data.Delta.Text != "+50.0%" || data.Delta.Tone != "success" {
		t.Fatalf("unexpected CountModel data: value=%q delta=%+v", data.Value, data.Delta)
	}

	sumW := dashboard.SumModel(dashboard.Metric("revenue", "Revenue"), "amount", "created_at", period, nil, scope)
	data, err = sumW.Load(req)
	if err != nil {
		t.Fatalf("SumModel failed: %v", err)
	}
	if data.Value != "450" || data.Delta == nil || data.Delta.Text != "+50.0%" {
		t.Fatalf("unexpected SumModel data: value=%q delta=%+v", data.Value, data.Delta)
	}

	avgW := dashboard.AvgModel(dashboard.Metric("avg", "Average"), "amount", "created_at", period, nil, scope)
	data, err = avgW.Load(req)
	if err != nil {
		t.Fatalf("AvgModel failed: %v", err)
	}
	if data.Value != "150.00" || data.Delta == nil || data.Delta.Text != "0%" || data.Delta.Tone != "neutral" {
		t.Fatalf("unexpected AvgModel data: value=%q delta=%+v", data.Value, data.Delta)
	}

	// Nil scope must fail closed (Load stays nil).
	bad := dashboard.CountModel[metricOrder](dashboard.Metric("bad", "Bad"), "created_at", period, nil)
	if bad.Load != nil {
		t.Fatal("expected CountModel with nil scope to leave Load nil")
	}
}

func checkModelTrends(
	t *testing.T, req *web.Request, clock func() time.Time,
	scope func(*web.Request, *model.Builder[metricOrder]) (*model.Builder[metricOrder], error),
) {
	t.Helper()
	// Zero-filled daily buckets.
	trendCount := dashboard.TrendCount(
		dashboard.Chart("daily", "Daily"), "Orders", "created_at", dashboard.LastNDays(4).WithNow(clock), scope,
	)
	data, err := trendCount.Load(req)
	if err != nil {
		t.Fatalf("TrendCount daily failed: %v", err)
	}
	if data.Chart == nil || len(data.Chart.Series) != 1 || len(data.Chart.Series[0].Points) != 4 {
		t.Fatalf("unexpected daily chart: %+v", data.Chart)
	}
	pts := data.Chart.Series[0].Points
	if pts[0].Label != "2026-06-12" || pts[0].Value != 1 ||
		pts[1].Label != "2026-06-13" || pts[1].Value != 0 ||
		pts[2].Label != "2026-06-14" || pts[2].Value != 0 ||
		pts[3].Label != "2026-06-15" || pts[3].Value != 2 {
		t.Fatalf("unexpected daily buckets: %+v", pts)
	}

	// Zero-filled weekly and monthly buckets for TrendSum.
	trendWeek := dashboard.TrendSum(
		dashboard.Chart("weekly", "Weekly"), "Revenue", "amount", "created_at",
		dashboard.LastNWeeks(2).WithNow(clock), scope,
	)
	data, err = trendWeek.Load(req)
	if err != nil || data.Chart == nil || len(data.Chart.Series[0].Points) != 2 {
		t.Fatalf("TrendSum weekly failed: %v, %+v", err, data.Chart)
	}
	wPts := data.Chart.Series[0].Points
	if wPts[0].Label != "2026-06-08" || wPts[0].Value != 150 ||
		wPts[1].Label != "2026-06-15" || wPts[1].Value != 300 {
		t.Fatalf("unexpected weekly buckets: %+v", wPts)
	}

	trendMonth := dashboard.TrendSum(
		dashboard.Chart("monthly", "Monthly"), "Revenue", "amount", "created_at",
		dashboard.LastNMonths(2).WithNow(clock), scope,
	)
	data, err = trendMonth.Load(req)
	if err != nil || data.Chart == nil || len(data.Chart.Series[0].Points) != 2 {
		t.Fatalf("TrendSum monthly failed: %v, %+v", err, data.Chart)
	}
	mPts := data.Chart.Series[0].Points
	if mPts[0].Label != "2026-05" || mPts[0].Value != 0 ||
		mPts[1].Label != "2026-06" || mPts[1].Value != 750 {
		t.Fatalf("unexpected monthly buckets: %+v", mPts)
	}
}

type metricDatedOrder struct {
	ID       int64
	Amount   int64
	IssuedOn date.Date
}

func TestDateColumnTrendsAndDeltaRounding(t *testing.T) {
	if testing.Short() {
		t.Skip("full suite")
	}
	t.Parallel()

	dsn := "sqlite:" + filepath.Join(t.TempDir(), "metrics-date.sqlite")
	app := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": dsn}))
	ctx := app.Context()

	if err := schema.Create(ctx, "metric_dated_orders", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("amount")
		table.Date("issued_on")
	}); err != nil {
		t.Fatal(err)
	}
	for _, row := range []metricDatedOrder{
		{Amount: 50, IssuedOn: date.Date{Year: 2026, Month: 6, Day: 14}},
		{Amount: 75, IssuedOn: date.Date{Year: 2026, Month: 6, Day: 15}},
	} {
		item := row
		if err := model.Create(ctx, &item); err != nil {
			t.Fatal(err)
		}
	}
	fixedNow := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	req := web.NewRequest(httptest.NewRequestWithContext(ctx, http.MethodGet, "/admin", nil)).WithContext(ctx)
	scope := func(_ *web.Request, q *model.Builder[metricDatedOrder]) (*model.Builder[metricDatedOrder], error) {
		return q, nil
	}
	w := dashboard.TrendSum(
		dashboard.Chart("dated", "Dated"), "Revenue", "amount", "issued_on",
		dashboard.LastNDays(3).WithNow(func() time.Time { return fixedNow }), scope,
	)
	data, err := w.Load(req)
	if err != nil || data.Chart == nil || len(data.Chart.Series[0].Points) != 3 {
		t.Fatalf("TrendSum date.Date failed: %v, %+v", err, data.Chart)
	}
	pts := data.Chart.Series[0].Points
	if pts[0].Label != "2026-06-13" || pts[0].Value != 0 ||
		pts[1].Label != "2026-06-14" || pts[1].Value != 50 ||
		pts[2].Label != "2026-06-15" || pts[2].Value != 75 {
		t.Fatalf("unexpected date.Date buckets: %+v", pts)
	}

	// Verify tiny non-zero delta (+0.001%, current=100001 vs previous=100000) rounds to neutral "0%" instead of "+0.0%".
	for _, row := range []metricDatedOrder{
		{Amount: 100000, IssuedOn: date.Date{Year: 2026, Month: 6, Day: 5}},
		{Amount: 99876, IssuedOn: date.Date{Year: 2026, Month: 6, Day: 12}},
	} {
		item := row
		if err := model.Create(ctx, &item); err != nil {
			t.Fatal(err)
		}
	}
	sumW := dashboard.SumModel(
		dashboard.Metric("round", "Round"), "amount", "issued_on",
		dashboard.Last7Days().WithNow(func() time.Time { return fixedNow }), nil, scope,
	)
	sumData, err := sumW.Load(req)
	if err != nil {
		t.Fatalf("SumModel rounding failed: %v", err)
	}
	if sumData.Delta == nil || sumData.Delta.Text != "0%" || sumData.Delta.Tone != "neutral" {
		t.Fatalf("expected neutral 0%% delta for ~0.01%% change, got %+v", sumData.Delta)
	}
}

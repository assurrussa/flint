package dashboard_test

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/dashboard"
)

func TestWidgetDefaultWidths(t *testing.T) {
	metric := dashboard.Metric("count", "Count").ForResource("orders")
	items := func(*web.Request) ([]dashboard.WidgetItem, error) { return nil, nil }
	for _, tc := range []struct {
		widget dashboard.Widget
		want   int
	}{
		{metric.Count(), 3},
		{metric.Span(4).Count(), 4},
		{dashboard.Actions("links", "Links").Items(dashboard.Link("tasks", "Tasks")), 6},
		{dashboard.Distribution("status", "Status").Rows(items), 6},
		{dashboard.List("recent", "Recent").Rows(items), 12},
		{dashboard.Activity("events", "Events").Rows(items), 12},
	} {
		if tc.widget.Span != tc.want || tc.widget.Load == nil {
			t.Errorf("%s got span %d, want %d and a loader", tc.widget.Key, tc.widget.Span, tc.want)
		}
	}
}

func TestHostLoaders(t *testing.T) {
	request := &web.Request{}
	denied := errors.New("restricted")
	check := func(*web.Request) error { return denied }
	titles := map[string]string{"ru": "Продажи"}
	items := []dashboard.WidgetItem{{
		Label: "June", Labels: map[string]string{"ru": "Июнь"}, Value: 7,
		Detail: "Seven orders", Details: map[string]string{"ru": "Семь заказов"},
	}}
	calls := 0
	rows := func(r *web.Request) ([]dashboard.WidgetItem, error) {
		if r != request {
			t.Fatal("loader lost the current request")
		}
		calls++
		return items, nil
	}
	for kind, constructor := range map[dashboard.WidgetKind]func(string, string) dashboard.RowsSpec{
		dashboard.ChartWidget: dashboard.Chart, dashboard.DistributionWidget: dashboard.Distribution,
		dashboard.ListWidget: dashboard.List, dashboard.ActivityWidget: dashboard.Activity, dashboard.MonitorWidget: dashboard.Monitor,
	} {
		w := constructor("sales", "Sales").Span(12).Titles(titles).Authorize(check).
			ForResource("orders").EmptyState("No sales yet", nil).Rows(rows)
		if err := flint.DashboardWidgets(w).Validate(); err != nil {
			t.Fatal(err)
		}
		if w.EmptyState == nil || w.EmptyState.Text != "No sales yet" || w.EmptyState.Translations != nil {
			t.Fatalf("unexpected %s empty state: %+v", kind, w.EmptyState)
		}
		if w.Kind != kind || w.Key != "sales" || w.Title != "Sales" || w.Span != 12 || w.Titles["ru"] != "Продажи" ||
			w.Destination != flint.ResourceDestination("orders") || !errors.Is(w.Authorize(request), denied) {
			t.Fatalf("unexpected %s declaration: %+v", kind, w)
		}
		data, err := w.Load(request)
		if err != nil || !reflect.DeepEqual(data, dashboard.WidgetData{Items: items}) {
			t.Fatalf("unexpected %s data: %+v, %v", kind, data, err)
		}
		data.Items[0].Labels["ru"] = "changed"
		data.Items[0].Details["ru"] = "changed"
		if items[0].Labels["ru"] != "Июнь" || items[0].Details["ru"] != "Семь заказов" {
			t.Fatalf("%s exposed the loader's translations", kind)
		}
	}
	if calls != 5 {
		t.Fatalf("got %d row loads", calls)
	}
	metric := dashboard.Metric("revenue", "Revenue").Span(1).Value(func(r *web.Request) (string, error) {
		if r != request {
			t.Fatal("metric lost the current request")
		}
		return "$123", nil
	})
	if data, err := metric.Load(request); err != nil || data.Value != "$123" || metric.Kind != dashboard.MetricWidget {
		t.Fatalf("unexpected metric: %+v, %v", data, err)
	}
}

func TestReusableEmptyState(t *testing.T) {
	base := dashboard.List("sales", "Sales").Span(12)
	translations := map[string]string{"ru": "Продаж пока нет"}
	configured := base.EmptyState("No sales yet", translations)
	translations["ru"] = "changed"
	rows := func(*web.Request) ([]dashboard.WidgetItem, error) { return nil, nil }
	first := configured.Rows(rows)
	first.EmptyState.Text = "changed"
	first.EmptyState.Translations["ru"] = "changed"
	second := configured.Rows(rows)
	if base.Rows(rows).EmptyState != nil || second.EmptyState.Text != "No sales yet" ||
		second.EmptyState.Translations["ru"] != "Продаж пока нет" {
		t.Fatalf("empty state leaked between declarations: %+v", second.EmptyState)
	}
}

func TestReusableDeclarations(t *testing.T) {
	titles := map[string]string{"ru": "Счёт"}
	labels := map[string]string{"ru": "Добавить"}
	base := dashboard.Actions("invoices", "Invoices").Span(6).Titles(titles)
	option := dashboard.Labels(labels)
	labels["ru"], titles["ru"] = "changed", "changed"
	items := []dashboard.WidgetItem{
		dashboard.Create("invoices", "Add", option),
		dashboard.Link("reports", "Reports", dashboard.Labels(map[string]string{"ru": "Отчёты"})),
	}
	check := func(*web.Request) error { return nil }
	first := base.Span(3).ForResource("invoices").Authorize(check).Items(items...)
	first.Titles["ru"] = "modified"
	second := base.Items(items...)
	if first.Span != 3 || first.Authorize == nil || first.Destination != flint.ResourceDestination("invoices") ||
		second.Span != 6 || second.Titles["ru"] != "Счёт" || second.Authorize != nil || second.Destination != "" {
		t.Fatalf("options leaked between declarations: %+v, %+v", first, second)
	}
	items[0].Labels["ru"] = "changed"
	items[1] = dashboard.WidgetItem{}
	for range 2 {
		data, err := second.Load(nil)
		if err != nil || len(data.Items) != 2 || !data.Items[0].Create || data.Items[0].Labels["ru"] != "Добавить" ||
			data.Items[1].Destination != "reports" || data.Items[1].Labels["ru"] != "Отчёты" || data.Items[1].Create {
			t.Fatalf("shortcut data mutated: %+v, %v", data, err)
		}
		data.Items[0].Labels["ru"] = "modified"
		data.Items[1].Destination = "changed"
	}
}

func TestInvalidDeclarationsFailAtStartup(t *testing.T) {
	load := func(*web.Request) (string, error) {
		t.Fatal("validation called a host loader")
		return "", nil
	}
	metric := dashboard.Metric("count", "Count").Span(3)
	actions := dashboard.Actions("add", "Add").Span(6)
	emptyRows := dashboard.List("sales", "Sales").Span(6).EmptyState(" \t", map[string]string{"ru": "Продаж пока нет"})
	unsupportedMetric := metric.Value(load)
	unsupportedActions := actions.Items(dashboard.Link("reports", "Reports"))
	unsupportedMetric.EmptyState = &dashboard.WidgetEmptyState{Text: "No records"}
	unsupportedActions.EmptyState = unsupportedMetric.EmptyState
	deny := func(*web.Request) error { return errors.New("denied") }
	allow := func(*web.Request) error { return nil }
	for name, widget := range map[string]dashboard.Widget{
		"empty key":           dashboard.Metric(" ", "Count").Span(1).Value(load),
		"control in key":      dashboard.Metric("a\nb", "Count").Span(1).Value(load),
		"invalid UTF-8 key":   dashboard.Metric("orders\xff", "Count").Span(1).Value(load),
		"long key":            dashboard.Metric(strings.Repeat("x", 257), "Count").Span(1).Value(load),
		"empty title":         dashboard.Metric("count", " ").Span(1).Value(load),
		"zero span":           dashboard.Metric("count", "Count").Span(0).Value(load),
		"too wide":            metric.Span(13).Value(load),
		"nil metric":          metric.Value(nil),
		"nil rows":            dashboard.Chart("chart", "Chart").Span(6).Rows(nil),
		"blank empty state":   emptyRows.Rows(func(*web.Request) ([]dashboard.WidgetItem, error) { return nil, nil }),
		"metric empty state":  unsupportedMetric,
		"actions empty state": unsupportedActions,
		"nil policy":          metric.Authorize(nil).Value(load),
		"replaced policy":     metric.Authorize(deny).Authorize(allow).Value(load),
		"unbound count":       metric.Count(),
		"empty resource":      metric.ForResource("").Value(load),
		"invalid resource":    metric.ForResource("not/a/key").Count(),
		"replaced resource":   metric.ForResource("tasks").ForResource("users").Count(),
		"no actions":          actions.Items(),
		"missing resource":    actions.Items(dashboard.Create("", "New")),
		"bad resource":        actions.Items(dashboard.Create("demo.products", "New")),
		"empty label":         actions.Items(dashboard.Link("reports", " ")),
		"missing destination": actions.Items(dashboard.Link("", "Open")),
		"path":                actions.Items(dashboard.Link("/admin", "Dashboard")),
		"external URL":        actions.Items(dashboard.Create("tasks", "Add"), dashboard.Link("https://example.org", "Go")),
	} {
		if err := flint.DashboardWidgets(widget).Validate(); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	widgets := make([]dashboard.Widget, 101)
	for i := range widgets {
		widgets[i] = dashboard.Metric(strconv.Itoa(i), "Count").Span(1).Value(load)
	}
	if err := flint.DashboardWidgets(widgets[:100]...).Validate(); err != nil {
		t.Fatal(err)
	}
	if err := flint.DashboardWidgets(widgets...).Validate(); err == nil {
		t.Fatal("accepted more than 100 widgets")
	}
}

func TestCustomWidgetSpec(t *testing.T) {
	type payload struct {
		Count int `json:"count"`
	}
	req := &web.Request{}
	w := dashboard.Custom[payload]("funnel", "Funnel", "sales.funnel").
		Span(6).
		Titles(map[string]string{"ru": "Воронка"}).
		Permission("sales.view").
		ForResource("orders").
		EmptyState("No funnel data", nil).
		Load(func(r *web.Request) (payload, error) {
			if r != req {
				t.Fatal("custom loader lost request")
			}
			return payload{Count: 5}, nil
		})
	if err := flint.DashboardWidgets(w).Validate(); err != nil {
		t.Fatalf("custom widget validation failed: %v", err)
	}
	if w.Kind != dashboard.CustomWidget || w.Component != "sales.funnel" || w.Permission != "sales.view" {
		t.Fatalf("unexpected custom widget: %+v", w)
	}
	data, err := w.Load(req)
	if err != nil || !reflect.DeepEqual(data.Data, payload{Count: 5}) {
		t.Fatalf("unexpected custom data: %+v, %v", data, err)
	}
	bad := dashboard.Custom[payload]("empty-comp", "Bad", "").Span(6).Load(func(*web.Request) (payload, error) {
		return payload{}, nil
	})
	if err := flint.DashboardWidgets(bad).Validate(); err == nil {
		t.Fatal("expected custom widget without component ID to fail validation")
	}
}

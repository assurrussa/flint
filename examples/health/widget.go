// Package healthpanel shows how a host can display two stored Health checks in Flint.
package healthpanel

import (
	"fmt"
	"time"

	health "github.com/spatie/laravel-health-go"
	"go.laravel.com/date"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/dashboard"
)

// Module reads a single stored snapshot after authorization. The host registers
// the checks named Queue and Schedule and chooses the maximum age of the report.
func Module(canView func(*web.Request) error, freshFor time.Duration) flint.Module {
	widget := dashboard.List("background-checks", "Background checks").
		Titles(ru("Фоновые проверки")).Span(6).Authorize(canView).
		Rows(func(r *web.Request) ([]dashboard.WidgetItem, error) {
			ctx := r.Context()
			snapshot, err := health.From(ctx).Latest(ctx)
			if err != nil {
				return nil, err
			}
			return rows(snapshot, date.Now(ctx), freshFor), nil
		})
	return flint.Module{ID: "background-checks", Widgets: []dashboard.Widget{widget}}
}

func rows(snapshot *health.Snapshot, now time.Time, freshFor time.Duration) []dashboard.WidgetItem {
	report := dashboard.WidgetItem{Label: "Last check", Labels: ru("Последняя проверка")}
	if snapshot == nil || snapshot.FinishedAt <= 0 {
		report.Detail, report.Details = "No data", ru("Нет данных")
		return []dashboard.WidgetItem{report}
	}
	checked := time.Unix(snapshot.FinishedAt, 0).UTC()
	report.Detail = checked.Format("2006-01-02 15:04:05 UTC")
	age := now.Sub(checked)
	if freshFor <= 0 || age < 0 || age > freshFor {
		result := []dashboard.WidgetItem{{
			Label: "Report", Labels: ru("Отчёт"), Detail: "No fresh data", Details: ru("Нет свежих данных"),
		}, report}
		if age >= 0 {
			result = append(result, reportAge(age))
		}
		return result
	}

	// Never send raw messages, metadata, errors or other checks to a browser.
	status := func(name string) health.Status {
		for _, result := range snapshot.CheckResults {
			if result.Name == name {
				return result.Status
			}
		}
		return ""
	}
	queue := dashboard.WidgetItem{Label: "Queue", Labels: ru("Очередь")}
	switch status("Queue") {
	case health.OK:
		queue.Detail, queue.Details = "Job completed", ru("Задание выполнено")
	case health.Failed:
		queue.Detail, queue.Details = "Job delayed or missing", ru("Задание задержано или не получено")
	default:
		queue.Detail, queue.Details = "No reliable result", ru("Нет достоверного результата")
	}
	scheduler := dashboard.WidgetItem{Label: "Scheduler", Labels: ru("Планировщик")}
	switch status("Schedule") {
	case health.OK:
		scheduler.Detail, scheduler.Details = "Signal received", ru("Сигнал получен")
	case health.Failed:
		scheduler.Detail, scheduler.Details = "No recent signal", ru("Нет свежего сигнала")
	default:
		scheduler.Detail, scheduler.Details = "No reliable result", ru("Нет достоверного результата")
	}
	return []dashboard.WidgetItem{queue, scheduler, report, reportAge(age)}
}

func reportAge(age time.Duration) dashboard.WidgetItem {
	elapsed := fmt.Sprintf("%d с", age/time.Second)
	if age >= time.Minute {
		elapsed = fmt.Sprintf("%d мин", age/time.Minute)
	}
	return dashboard.WidgetItem{
		Label: "Age at page load", Labels: ru("Возраст при загрузке"),
		Detail: date.DurationForHumans(age), Details: ru(elapsed),
	}
}

func ru(text string) map[string]string { return map[string]string{"ru": text} }

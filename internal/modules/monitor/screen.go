// Package monitor renders the panel's queue and workflow pages from authorized data.
package monitor

import (
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

const statusKey = "Status"

type cell struct {
	Text      string     `json:"text,omitempty"`
	Key       string     `json:"key,omitempty"`
	URL       string     `json:"url,omitempty"`
	Time      string     `json:"time,omitempty"`
	LocalTime bool       `json:"localTime,omitzero"`
	Tone      string     `json:"tone,omitempty"`
	Remove    *JobAction `json:"remove,omitempty"`
	Note      *cell      `json:"note,omitempty"`
}

type table struct {
	Description string   `json:"description"`
	Columns     []string `json:"columns"`
	Rows        [][]cell `json:"rows"`
}

type screen struct {
	Snapshots   *table   `json:"snapshots,omitempty"`
	Title       cell     `json:"title"`
	Description string   `json:"description"`
	Columns     []string `json:"columns"`
	Rows        [][]cell `json:"rows"`
	Empty       string   `json:"empty,omitempty"`
	Links       []cell   `json:"links,omitempty"`
	Highlights  []cell   `json:"highlights,omitempty"`
}

func render(page string, data screen) *web.Response {
	return inertia.Render(page, inertia.Props{"monitor": data}).WithHeader("Cache-Control", "private, no-store")
}

func number(n int64) cell { return cell{Text: strconv.FormatInt(n, 10)} }

func statusCell(value string) cell {
	const neutral = "neutral"
	labels := map[string]cell{
		"pending":   {Key: Pending, Tone: neutral},
		"waiting":   {Key: "Waiting", Tone: neutral},
		"running":   {Key: "Running", Tone: "active"},
		"completed": {Key: "Completed", Tone: "active"},
		"failed":    {Key: "Failed", Tone: "danger"},
		"cancelled": {Key: "Cancelled", Tone: neutral},
	}
	if label, ok := labels[value]; ok {
		return label
	}
	return cell{Key: "Unknown status", Tone: neutral}
}

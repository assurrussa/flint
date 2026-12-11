package monitor

import (
	"time"

	"go.laravel.com/web"
)

const (
	QueuesPage          = "Flint/Monitor/Queues"
	QueuesTitle         = "Queues"
	Available           = "available"
	Unsupported         = "unsupported"
	Unavailable         = "unavailable"
	snapshotUnavailable = "Unavailable"
)

type Queue struct {
	Title, Oldest, Status, JobsURL string
	Pending, Delayed, Reserved     int64
}

type Snapshot struct {
	Backend, Title   string
	Ready, Active    *int64
	OldestEligibleAt time.Time
}

func RenderQueues(rows []Queue, snapshots []Snapshot) *web.Response {
	s := screen{
		Title:       cell{Key: QueuesTitle},
		Description: "Queue depths at page load.",
		Columns:     []string{"Queue", Pending, Delayed, Reserved, "Oldest pending dispatch"},
		Rows:        make([][]cell, 0, len(rows)),
	}
	for _, row := range rows {
		title := cell{Text: row.Title, URL: row.JobsURL}
		switch row.Status {
		case Available:
			s.Rows = append(s.Rows, []cell{
				title, number(row.Pending), number(row.Delayed),
				number(row.Reserved),
				{Time: row.Oldest},
			})
		case Unsupported:
			title.Note = &cell{Key: "Driver does not report queue sizes"}
			s.Rows = append(s.Rows, []cell{title, {}, {}, {}, {}})
		default:
			title.Note = &cell{Key: "Queue status unavailable"}
			s.Rows = append(s.Rows, []cell{title, {}, {}, {}, {}})
		}
	}
	if len(snapshots) != 0 {
		s.Snapshots = snapshotTable(rows, snapshots)
	}
	return render(QueuesPage, s)
}

func snapshotTable(native []Queue, snapshots []Snapshot) *table {
	t := &table{
		Description: "Queue snapshots",
		Columns:     []string{"Backend", "Queue", "Ready", "Active / reserved", "Oldest ready job"},
		Rows:        make([][]cell, 0, len(native)+len(snapshots)),
	}
	for _, row := range native {
		metrics := Snapshot{Backend: "Laravel Queue", Title: row.Title}
		if row.Status == Available {
			metrics.Ready, metrics.Active = &row.Pending, &row.Reserved
		}
		oldest := cell{Key: "Dispatched at", Time: row.Oldest}
		t.Rows = append(t.Rows, metrics.cells(oldest))
	}
	for _, metrics := range snapshots {
		var oldest cell
		if !metrics.OldestEligibleAt.IsZero() {
			oldest = cell{Key: "Eligible since", Time: metrics.OldestEligibleAt.UTC().Format(time.RFC3339)}
		}
		t.Rows = append(t.Rows, metrics.cells(oldest))
	}
	return t
}

func (snapshot Snapshot) cells(oldest cell) []cell {
	if snapshot.Ready != nil && *snapshot.Ready == 0 {
		oldest = cell{Key: "No ready jobs"}
	} else if oldest.Time == "" || (snapshot.Ready != nil && *snapshot.Ready < 0) {
		oldest = cell{Key: snapshotUnavailable}
	}
	return []cell{
		{Text: snapshot.Backend},
		{Text: snapshot.Title},
		snapshotCount(snapshot.Ready), snapshotCount(snapshot.Active), oldest,
	}
}

func snapshotCount(count *int64) cell {
	if count == nil || *count < 0 {
		return cell{Key: snapshotUnavailable}
	}
	return number(*count)
}

package analytics

import (
	"context"
	"errors"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/queue"
)

var periods = [...]int{week, month}

type refreshJob struct {
	Binding string `json:"binding"`
	Version int64  `json:"version"`
	Ticket  int64  `json:"ticket"`
}

func (refreshJob) JobOptions() queue.Options {
	return queue.Options{Tries: 2, Timeout: 80 * time.Second, Backoff: []time.Duration{time.Minute}}
}

func (s *service) dispatch(ctx context.Context) error {
	var errs []error
	for _, b := range s.sites {
		job, err := b.next(ctx)
		if err == nil && job.Ticket != 0 {
			_, err = queue.Dispatch(ctx, job)
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (job refreshJob) Handle(ctx context.Context) error {
	s := laravel.ServicesOf[*service](ctx)
	if s == nil {
		return errors.New("analytics: missing report service")
	}
	for _, b := range s.sites {
		if b.key() == job.Binding && b.version == job.Version {
			return job.refresh(ctx, b)
		}
	}
	return nil
}

func (job refreshJob) refresh(ctx context.Context, b binding) error {
	now := date.Now(ctx)
	for _, days := range periods {
		pending, err := b.rows(ctx, days).WhereLt(ticketColumn, job.Ticket).Exists(ctx)
		if err != nil {
			return err
		}
		if !pending {
			continue
		}
		q := b.period(now, days)
		data, err := b.read(ctx, q)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var success *snapshot
		if err == nil {
			success = &snapshot{
				Format: formatVersion, Site: b.id, Source: b.source, Property: q.Property,
				Version: b.version, Host: q.Hostname, Zone: q.TimeZone, Start: q.Start, End: q.End,
				Synced: date.Now(ctx).UTC(), Report: data,
			}
		}
		// Never put upstream errors, credentials or bodies into failed_jobs.
		if err := b.publish(ctx, days, job.Ticket, success); err != nil {
			return errors.New("analytics: could not store report")
		}
	}
	return nil
}

func (b binding) read(ctx context.Context, q GA4Query) (GA4Report, error) {
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	report, err := b.reader.Read(ctx, q)
	if err == nil {
		err = report.normalize(q)
	}
	return report, err
}

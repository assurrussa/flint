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

var errSkipped = errors.New("analytics: collection skipped")

type refreshJob struct {
	Binding    string `json:"binding"`
	Version    int64  `json:"version"`
	Ticket     int64  `json:"ticket"`
	Generation string `json:"generation,omitempty"`
}

func (refreshJob) JobOptions() queue.Options {
	return queue.Options{Tries: 2, Timeout: 80 * time.Second, Backoff: []time.Duration{time.Minute}}
}

func (s *service) dispatch(ctx context.Context) error {
	var errs []error
	if s.hasOAuth() {
		if err := pruneAttempts(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	for _, b := range s.sites {
		resolved, active, err := b.resolve(ctx)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if !active {
			continue
		}
		job, err := resolved.next(ctx)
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
			resolved, active, err := b.resolve(ctx)
			if err != nil || !active || job.Generation != resolved.generation {
				return err
			}
			return job.refresh(ctx, resolved)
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
		success, err := b.fetch(ctx, q)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// A queued job inside another worker's Retry-After window must
		// not advance the ticket and discard that worker's successful retry.
		if errors.Is(err, errSkipped) {
			return nil
		}
		if errors.Is(err, errRefreshing) {
			return errRefreshing
		}
		if err != nil {
			success = nil
		}
		// Never put upstream errors, credentials or bodies into failed_jobs.
		if err := b.publish(ctx, days, job.Ticket, success); err != nil {
			return errors.New("analytics: could not store report")
		}
	}
	return nil
}

func (b binding) fetch(ctx context.Context, q GA4Query) (*snapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	if _, sdk := b.reader.(googleReader); !sdk && b.search == nil && !b.oauth {
		return b.collect(ctx, q)
	}
	ctx, skipped := b.collectionContext(ctx)
	result, err := b.collect(ctx, q)
	if skipped.Load() {
		return nil, errSkipped
	}
	return result, err
}

func (b binding) collect(ctx context.Context, q GA4Query) (*snapshot, error) {
	if b.oauth {
		reader, err := b.oauthReader(ctx)
		if err != nil {
			return nil, err
		}
		b.reader, b.search = reader, &reader
	}
	result := &snapshot{
		Format: formatVersion, Site: b.id, Source: b.source, Property: q.Property,
		Version: b.version, Host: q.Hostname, Zone: q.TimeZone, Start: q.Start, End: q.End,
	}
	var err error
	if b.source == searchSource {
		result.Search, err = b.search.readSearch(ctx, q)
	} else {
		result.Report, err = b.read(ctx, q)
	}
	result.Synced = date.Now(ctx).UTC()
	return result, err
}

func (b binding) read(ctx context.Context, q GA4Query) (GA4Report, error) {
	report, err := b.reader.Read(ctx, q)
	if err == nil {
		err = report.normalize(q)
	}
	return report, err
}

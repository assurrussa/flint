package analytics

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"
)

const (
	bindingsTable = "flint_analytics_bindings"
	reportsTable  = "flint_analytics_reports"
	scopeColumn   = "scope_key"
	keyColumn     = "binding_key"
	ticketColumn  = "ticket"
	retryColumn   = "retry_after"
	bodyColumn    = "snapshot"
	successColumn = "success_id"
	failedColumn  = "failed"
)

func migrations() []db.Migration {
	return []db.Migration{
		{Name: "2026_12_21_010001_create_flint_analytics_bindings", Run: func(ctx context.Context) error {
			return schema.Create(ctx, bindingsTable, func(t *schema.Blueprint) {
				t.String(keyColumn).Length(96).Primary()
				t.String(scopeColumn).Length(64)
				t.BigInteger("version")
				t.BigInteger(ticketColumn)
			})
		}},
		{Name: "2026_12_21_010002_create_flint_analytics_reports", Run: func(ctx context.Context) error {
			return schema.Create(ctx, reportsTable, func(t *schema.Blueprint) {
				t.String(scopeColumn).Length(64)
				t.Integer("days")
				t.Primary(scopeColumn, "days")
				t.BigInteger(ticketColumn).Default(0)
				t.String(successColumn).Length(64)
				t.Boolean(failedColumn).Default(false)
				t.LongText(bodyColumn)
			})
		}},
		{Name: "2026_12_21_030001_add_flint_analytics_retry_after", Run: func(ctx context.Context) error {
			exists, err := schema.HasColumn(ctx, bindingsTable, retryColumn)
			if err != nil || exists {
				return err
			}
			return schema.Alter(ctx, bindingsTable, func(t *schema.Blueprint) {
				t.BigInteger(retryColumn).Default(0)
			})
		}},
	}
}

type head struct {
	Version, Ticket int64
	ScopeKey        string
	RetryAfter      int64
}

func heads(ctx context.Context, key string) *db.Query {
	return db.Table(bindingsTable).On(db.From(ctx).Writer()).WhereEq(keyColumn, key)
}

// Allocate an ordered ticket on the writer. A retiring scheduler cannot
// reactivate an older configuration after a rollout.
func (b binding) next(ctx context.Context) (refreshJob, error) {
	var job refreshJob
	err := db.Transaction(ctx, func(tx context.Context) error {
		if b.oauth {
			// Serialize with a rebind before updating the scheduler head.
			_, err := b.currentGrant(tx).LockForUpdate().First[grantRow](tx)
			if db.IsNotFound(err) {
				return nil
			}
			if err != nil {
				return err
			}
		}
		table := db.Table(bindingsTable)
		_, err := table.InsertOrIgnore(tx, db.Values{
			keyColumn: b.key(), scopeColumn: b.scope(), "version": b.version, ticketColumn: 0,
		})
		if err != nil {
			return err
		}
		current, err := heads(tx, b.key()).LockForUpdate().First[head](tx)
		if err != nil {
			return err
		}
		if current.Version > b.version {
			return nil
		}
		if !b.oauth && current.Version == b.version && current.ScopeKey != b.scope() {
			return errors.New("analytics: increase the binding version after changing the report scope")
		}
		if current.ScopeKey == b.scope() && current.RetryAfter > date.Now(tx).UnixMilli() {
			return nil
		}
		job = refreshJob{Binding: b.key(), Version: b.version, Ticket: current.Ticket + 1, Generation: b.generation}
		_, err = heads(tx, b.key()).Update(tx, db.Values{
			ticketColumn: job.Ticket, "version": b.version, scopeColumn: b.scope(), retryColumn: 0,
		})
		if err != nil {
			return err
		}
		for _, days := range periods {
			_, err = db.Table(reportsTable).InsertOrIgnore(tx, db.Values{
				scopeColumn: b.scope(), "days": days, successColumn: "", bodyColumn: "",
			})
			if err != nil {
				return err
			}
		}
		return nil
	})
	return job, err
}

// Scope includes site, source, version, property, hostname and reporting zone.
// Keep this predicate in the write itself: an in-flight fetch can lose access.
func (b binding) active(ctx context.Context) *db.Query {
	active := heads(ctx, b.key()).WhereEq(scopeColumn, b.scope())
	if b.oauth {
		active = active.WhereExists(b.currentGrant(ctx))
	}
	return active
}

func (b binding) rows(ctx context.Context, days int) *db.Query {
	return db.Table(reportsTable).On(db.From(ctx).Writer()).WhereEq(scopeColumn, b.scope()).
		WhereEq("days", days).WhereExists(b.active(ctx))
}

func (b binding) publish(ctx context.Context, days int, ticket int64, success *snapshot) error {
	values := db.Values{ticketColumn: ticket, failedColumn: success == nil}
	if success != nil {
		body, err := json.Marshal(success)
		if err != nil {
			return err
		}
		values[bodyColumn] = string(body)
		values[successColumn] = rand.Text()
	}
	_, err := b.rows(ctx, days).WhereLt(ticketColumn, ticket).Update(ctx, values)
	return err
}

type savedReport struct {
	Failed    bool
	SuccessID string `db:"success_id"`
	Snapshot  string
}

// Check the current version on the writer before serving even a cached
// result. A new success has a new immutable key, including after a restore.
func (b binding) latest(ctx context.Context, days int) (*snapshot, bool, error) {
	row, err := b.rows(ctx, days).Select(failedColumn, successColumn).First[savedReport](ctx)
	if db.IsNotFound(err) {
		return nil, false, nil
	}
	if err != nil || row.SuccessID == "" {
		return nil, row.Failed, err
	}
	cacheKey := func(id string) string { return fmt.Sprintf("flint:analytics:%s:%d:%s", b.scope(), days, id) }
	record, ok, err := cache.Get[snapshot](ctx, cacheKey(row.SuccessID))
	if err != nil || !ok {
		// A publication may have superseded the initial success while we
		// checked the cache. Read the current body and its key atomically.
		row, err = b.rows(ctx, days).Select(failedColumn, successColumn, bodyColumn).First[savedReport](ctx)
		if db.IsNotFound(err) {
			return nil, false, nil
		}
		if err != nil || row.SuccessID == "" {
			return nil, row.Failed, err
		}
		if json.Unmarshal([]byte(row.Snapshot), &record) != nil {
			return nil, false, errInvalidReport
		}
		// A cache outage must not prevent reading a committed report.
		_ = cache.Put(ctx, cacheKey(row.SuccessID), record, 10*time.Minute)
	}
	end, parseErr := time.ParseInLocation(time.DateOnly, record.End, b.zone)
	if record.Format != formatVersion || record.Site != b.id || record.Source != b.source || record.Zone != b.zone.String() ||
		record.Property != b.property || record.Host != b.host || record.Version != b.version || record.Synced.IsZero() ||
		parseErr != nil || record.Start != end.AddDate(0, 0, 1-days).Format(time.DateOnly) ||
		b.source == ga4Source && (record.Search != nil || len(record.Report.Daily) != days) ||
		b.source == searchSource && record.Search == nil {
		return nil, false, errInvalidReport
	}
	return &record, row.Failed, nil
}

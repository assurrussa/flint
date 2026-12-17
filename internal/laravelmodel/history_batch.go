package laravelmodel

import (
	"context"

	audit "github.com/assurrussa/laravel-go-audit"
)

const (
	historyBatchRows  = 100
	historyBatchBytes = 1 << 20
)

// The plan is copied for each row. Only this transaction's pending entries
// are shared between those copies, never between calls on the same resource.
type historyBatch struct {
	entries []audit.Entry
	size    int
}

func (s *store[T]) batchPlan(tx context.Context, key string) writePlan[T] {
	plan := s.actionPlan(tx, key, true)
	if s.historyEnabled(tx) && s.options.History.batchVersions {
		plan.history = &historyBatch{}
	}
	return plan
}

// historySnapshot already owns fresh maps of projected primitives and
// repeater rows. Estimate the retained data without encoding a second copy.
// Audit independently limits each SQL statement by actual encoded bytes.
func historyValueSize(value any) int {
	n := 16
	switch v := value.(type) {
	case string:
		n += len(v)
	case []string:
		for _, key := range v {
			n += len(key) + 16
		}
	case map[string]any:
		for key, item := range v {
			n += len(key) + 32 + historyValueSize(item)
		}
	case []map[string]any:
		for _, row := range v {
			n += historyValueSize(row)
		}
	}
	return n
}

func (s *store[T]) bufferHistory(tx context.Context, batch *historyBatch, entry audit.Entry) error {
	size := len(entry.RecordID) + len(entry.Scope) + historyValueSize(entry.Before) + historyValueSize(entry.After)
	if size > historyBatchBytes-batch.size {
		if err := s.flushHistory(tx, batch); err != nil {
			return err
		}
	}
	if size > historyBatchBytes {
		return s.appendHistory(tx, entry)
	}
	batch.entries = append(batch.entries, entry)
	batch.size += size
	if len(batch.entries) == historyBatchRows {
		return s.flushHistory(tx, batch)
	}
	return nil
}

func (s *store[T]) flushHistory(tx context.Context, batch *historyBatch) error {
	if batch == nil || len(batch.entries) == 0 {
		return nil
	}
	if err := Journal(tx).AppendMany(tx, batch.entries); err != nil {
		return HistoryError(s, err)
	}
	clear(batch.entries)
	batch.entries = batch.entries[:0]
	batch.size = 0
	return nil
}

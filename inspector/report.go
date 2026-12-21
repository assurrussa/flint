package inspector

import (
	"sync"
	"time"

	"go.laravel.com/db"
)

const (
	maxTables  = 16
	maxQueries = 32
)

type pageReport struct {
	Preparation float64       `json:"preparationMs"`
	Header      bool          `json:"header"`
	Footer      bool          `json:"footer"`
	Tables      []tableReport `json:"tables,omitempty"`
}

type tableReport struct {
	Key    string     `json:"key"`
	Header bool       `json:"header"`
	Footer bool       `json:"footer"`
	SQL    *sqlReport `json:"sql,omitempty"`
}

type sqlReport struct {
	Dialect      string        `json:"dialect,omitempty"`
	Count        int           `json:"count"`
	Elapsed      float64       `json:"elapsedMs"`
	Counted      bool          `json:"counted"`
	CountUnknown bool          `json:"countUnknown,omitempty"`
	Queries      []queryReport `json:"queries,omitempty"`
}

type queryReport struct {
	Pattern string  `json:"pattern"`
	Elapsed float64 `json:"elapsedMs"`
	Slow    bool    `json:"slow"`
}

type selection struct {
	owner    *Inspector
	settings Settings
	mu       sync.Mutex
	info     tableReport
}

func millis(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func (s *selection) record(q db.ExecutedQuery) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.info.SQL == nil {
		s.info.SQL = &sqlReport{Dialect: dialect(q.Dialect)}
	}
	stats := s.info.SQL
	if stats.Dialect != dialect(q.Dialect) {
		stats.Dialect = ""
	}
	stats.Count++
	stats.Elapsed += millis(q.Duration)
	debug := s.settings.Mode == Debug && len(stats.Queries) < maxQueries
	pattern, status := shape(q.SQL, debug)
	stats.Counted = stats.Counted || status == countFound
	stats.CountUnknown = !stats.Counted && (stats.CountUnknown || status == countUnknown)
	if pattern != "" {
		stats.Queries = append(stats.Queries, queryReport{
			Pattern: pattern, Elapsed: millis(q.Duration), Slow: q.Duration >= s.settings.Slow,
		})
	}
}

func dialect(d db.Dialect) string {
	switch d {
	case db.SQLite, db.MySQL, db.MariaDB, db.Postgres:
		return d.String()
	}
	return ""
}

func (v *visit) report() *pageReport {
	result := &pageReport{Preparation: millis(time.Since(v.start))}
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.tables) == 0 {
		if !v.settings.visible() {
			return nil
		}
		result.Header = !v.settings.HideHeader
		result.Footer = !v.settings.HideFooter
	}
	for _, s := range v.tables {
		s.mu.Lock()
		table := s.info
		if table.SQL != nil {
			snapshot := *table.SQL
			table.SQL = &snapshot
		}
		s.mu.Unlock()
		result.Header = result.Header || table.Header
		result.Footer = result.Footer || table.Footer
		result.Tables = append(result.Tables, table)
	}
	return result
}

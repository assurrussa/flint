package commands

import (
	"context"
	"errors"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// The operator supplies the physical columns from a measured SELECT. A host
// scope can add predicates that Flint cannot infer from a field declaration.
type indexPrefix struct {
	table   string
	columns []string
}

func (p *indexPrefix) set(raw string) error {
	if p.table != "" {
		return errors.New("specify one index prefix per run")
	}
	table, names, ok := strings.Cut(raw, ":")
	if !ok || !sqlIdentifier.MatchString(table) {
		return errors.New("expected table:column[,column...] with unqualified names")
	}
	columns := strings.Split(names, ",")
	for i, name := range columns {
		if !sqlIdentifier.MatchString(name) || slices.Contains(columns[:i], name) {
			return errors.New("expected distinct, unqualified column names")
		}
	}
	p.table, p.columns = table, columns
	return nil
}

func (p indexPrefix) check(ctx context.Context) DoctorCheck {
	result := DoctorCheck{
		ID: "database.index-prefix", Connection: panelWriter, Table: p.table,
		Status: statusWarn, Message: "Cannot inspect the index prefix on the default writer.",
		Details: []string{p.table + " (" + strings.Join(p.columns, ", ") + ")"},
	}
	if resolveOptionalDB(ctx) == nil {
		return result
	}
	ctx = db.Writer(ctx)
	ok, err := schema.HasColumns(ctx, p.table, p.columns...)
	if err != nil {
		return result
	}
	if !ok {
		result.Message = "Check the table and column names on the default writer."
		return result
	}
	indexes, err := schema.Indexes(ctx, p.table)
	if err != nil {
		return result
	}
	for _, idx := range indexes {
		if len(idx.Columns) >= len(p.columns) && slices.Equal(idx.Columns[:len(p.columns)], p.columns) {
			result.Status = statusOK
			result.Message = "Laravel reports matching leading columns. Verify sort directions and the query plan."
			return result
		}
	}
	result.Message = "No matching column prefix reported. Compare EXPLAIN plans before adding an index."
	return result
}

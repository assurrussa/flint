// Package importing maps spreadsheet columns to public resource fields and collects a bounded preview.
package importing

import (
	"io"
	"strings"
	"unicode/utf8"

	excel "github.com/assurrussa/laravel-go-excel"
)

// Request describes one file and an optional field-to-column mapping.
// The caller owns Reader and supplies the actual size in bytes. Column numbers
// start at one. A nil mapping asks Flint to propose matches from the header.
type Request struct {
	Reader  io.ReaderAt
	Size    int64
	Format  excel.Format
	Mapping map[string]int
}

// Field describes a permitted input and its localized labels.
type Field struct {
	Key    string            `json:"key"`
	Label  string            `json:"label"`
	Labels map[string]string `json:"labels,omitempty"`
}

// Row contains only mapped values keyed by public field name.
type Row struct {
	Number int               `json:"number"`
	Values map[string]string `json:"values"`
	Status string            `json:"status"`
}

// Problem identifies an input error by source record number and public field key.
type Problem struct {
	Number  int            `json:"number"`
	Field   string         `json:"field"`
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Params  map[string]int `json:"params,omitempty"`
}

// Preview contains a sample for mapping and totals for the entire file.
// Ready means that every declared field is mapped, even if some rows failed.
type Preview struct {
	// Confirmation binds a clean, complete preview to its source and actor.
	Confirmation string         `json:"confirmation,omitempty"`
	Headers      []string       `json:"headers"`
	Sample       []string       `json:"sample"`
	Fields       []Field        `json:"fields"`
	Mapping      map[string]int `json:"mapping"`
	Ready        bool           `json:"ready"`
	Total        int            `json:"total"`
	Create       int            `json:"create"`
	Update       int            `json:"update"`
	Conflicts    int            `json:"conflicts"`
	Invalid      int            `json:"invalid"`
	Rows         []Row          `json:"rows"`
	Errors       []Problem      `json:"errors"`
	ErrorCount   int            `json:"errorCount"`
}

// Add counts a validated row and keeps the first 50 rows and 100 problems independently.
func (p *Preview) Add(row Row, problems []Problem) {
	switch row.Status {
	case "create":
		p.Create++
	case "update":
		p.Update++
	case "conflict":
		p.Conflicts++
	case "invalid":
		p.Invalid++
	}
	if len(p.Rows) < 50 {
		values := make(map[string]string, len(row.Values))
		for key, value := range row.Values {
			values[key] = excerpt(value, 256)
		}
		row.Values = values
		p.Rows = append(p.Rows, row)
	}
	p.ErrorCount += len(problems)
	p.Errors = AppendProblems(p.Errors, problems)
}

// AppendProblems bounds diagnostic size for both previews and rejected imports.
func AppendProblems(dst, problems []Problem) []Problem {
	for _, problem := range problems {
		if len(dst) >= 100 {
			break
		}
		problem.Message = excerpt(problem.Message, 256)
		dst = append(dst, problem)
	}
	return dst
}

func excerpt(value string, limit int) string {
	if utf8.RuneCountInString(value) <= limit {
		return strings.Clone(value)
	}
	return string([]rune(value)[:limit-1]) + "…"
}

package importing

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	excel "github.com/assurrussa/laravel-go-excel"
)

const maxColumns = 64

var (
	// ErrInvalid indicates an invalid spreadsheet or field mapping.
	ErrInvalid = errors.New("flint: invalid import file or mapping")
	// ErrLimit indicates that a file cannot fit a synchronous preview.
	ErrLimit = errors.New("flint: import limit exceeded")
)

// Read visits each mapped record in source order. The visitor may retain
// individual rows. All results are provisional until the entire read succeeds.
func Read(
	ctx context.Context, req Request, fields []Field, maxRows int, maxBytes int64, visit func(Row) error,
) (Preview, error) {
	if len(fields) == 0 || len(fields) > maxColumns || maxRows <= 0 || maxBytes <= 0 || visit == nil {
		return Preview{}, ErrInvalid
	}
	p := Preview{Fields: slices.Clone(fields), Rows: []Row{}, Errors: []Problem{}}
	for i := range p.Fields {
		p.Fields[i].Labels = maps.Clone(p.Fields[i].Labels)
	}
	// Excel's MaxRows checks worksheet coordinates, including gaps. Count
	// actual data records here so a sparse sheet has the same budget as CSV.
	options := excel.ReadOptions{Limits: excel.Limits{
		MaxBytes: maxBytes, MaxColumns: maxColumns, MaxUncompressedBytes: 32 << 20, MaxSharedStringsBytes: 8 << 20,
	}}
	remaining := 16 << 20
	err := excel.Read(ctx, req.Reader, req.Size, req.Format, options, func(record excel.Record) error {
		if p.Total == 0 {
			if err := p.initMapping(record, req.Mapping); err != nil {
				return err
			}
		}
		p.Total++
		// Repeated shared strings can expand beyond the size of all XLSX parts.
		for _, value := range record.Values {
			remaining -= len(value)
		}
		if p.Total > maxRows || remaining < 0 {
			return ErrLimit
		}
		if !p.Ready {
			return nil
		}
		values := make(map[string]string, len(p.Mapping))
		for key, column := range p.Mapping {
			values[key] = strings.Clone(record.Values[column-1])
		}
		return visit(Row{Number: record.Number, Values: values})
	})
	if err != nil {
		return Preview{}, readError(err)
	}
	if p.Total == 0 {
		return Preview{}, ErrInvalid
	}
	return p, nil
}

func readError(err error) error {
	switch {
	case errors.Is(err, excel.ErrLimit):
		return fmt.Errorf("%w: %w", ErrLimit, err)
	case errors.Is(err, excel.ErrInvalid):
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	default:
		return err
	}
}

func (p *Preview) initMapping(record excel.Record, mapping map[string]int) error {
	p.Headers = record.Headers
	p.Sample = make([]string, len(p.Headers))
	for i, header := range p.Headers {
		if utf8.RuneCountInString(header) > 256 {
			return ErrLimit
		}
		p.Sample[i] = excerpt(record.Values[i], 80)
	}
	if mapping == nil {
		mapping = propose(p.Fields, p.Headers)
	}
	used := make([]bool, len(p.Headers))
	p.Mapping = make(map[string]int, len(p.Fields))
	for _, field := range p.Fields {
		column, ok := mapping[field.Key]
		if !ok {
			continue
		}
		if column < 1 || column > len(used) || used[column-1] {
			return ErrInvalid
		}
		used[column-1] = true
		p.Mapping[field.Key] = column
	}
	if len(p.Mapping) != len(mapping) {
		return ErrInvalid
	}
	p.Ready = len(p.Mapping) == len(p.Fields)
	return nil
}

// A match is safe only when both the field and the column have one candidate.
func propose(fields []Field, headers []string) map[string]int {
	mapping := make(map[string]int, len(fields))
	candidates := make([]int, len(headers))
	for _, field := range fields {
		column := 0
		for i, header := range headers {
			if !field.matches(strings.TrimSpace(header)) {
				continue
			}
			candidates[i]++
			if column == 0 {
				column = i + 1
			} else {
				column = -1
			}
		}
		if column > 0 {
			mapping[field.Key] = column
		}
	}
	maps.DeleteFunc(mapping, func(_ string, column int) bool { return candidates[column-1] > 1 })
	return mapping
}

func (f Field) matches(header string) bool {
	if strings.EqualFold(f.Key, header) || strings.EqualFold(strings.TrimSpace(f.Label), header) {
		return true
	}
	for _, label := range f.Labels {
		if strings.EqualFold(strings.TrimSpace(label), header) {
			return true
		}
	}
	return false
}

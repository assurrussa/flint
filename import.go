package flint

import (
	"context"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/laravelmodel"
)

type (
	// ImportOptions declares one resource's allowed inputs, matching rules and policy.
	ImportOptions[T any] = laravelmodel.ImportOptions[T]
	// ImportRequest supplies a caller-owned ReaderAt, actual size, format and optional one-based column mapping.
	ImportRequest = importing.Request
	// ImportPreview reports complete counts and bounded samples. It never authorizes a subsequent write.
	ImportPreview = importing.Preview
	// ImportField describes an input offered for mapping.
	ImportField = importing.Field
	// ImportRow describes one numbered input and its predicted outcome.
	ImportRow = importing.Row
	// ImportProblem is a public row and field diagnostic.
	ImportProblem = importing.Problem
)

var (
	// ErrImportLimit means the input exceeds a synchronous preview limit.
	ErrImportLimit = importing.ErrLimit
	// ErrInvalidImport indicates an invalid file, format or column mapping.
	ErrInvalidImport = importing.ErrInvalid
)

// Import opts in to an authorized spreadsheet preview.
func Import[T any]() *ImportOptions[T] { return &ImportOptions[T]{} }

// PreviewImport checks an entire spreadsheet using the current principal and resource policies.
// The caller retains ownership of the source. A nil mapping asks Flint to suggest a mapping.
func (p *Panel) PreviewImport(ctx context.Context, key string, request ImportRequest) (ImportPreview, error) {
	ctx, model, err := p.resourceOperation(ctx, key, p.operationContext)
	if err != nil {
		return ImportPreview{}, err
	}
	if len(model.ImportFormats()) == 0 {
		return ImportPreview{}, ErrOperationUnavailable
	}
	preview, err := model.PrepareImport(ctx)
	if err != nil {
		return ImportPreview{}, err
	}
	return preview(request)
}

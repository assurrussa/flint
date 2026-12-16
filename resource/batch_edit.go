package resource

import (
	"encoding/json"
	"errors"
)

// ErrInvalidConfirmation reports a malformed, expired, or tampered batch confirmation token.
var ErrInvalidConfirmation = errors.New("invalid batch edit confirmation")

// BatchEditColumn describes one scalar column editable in a table batch edit.
type BatchEditColumn struct {
	Key      string            `json:"key"`
	Label    string            `json:"label"`
	Labels   map[string]string `json:"labels,omitempty"`
	Kind     string            `json:"kind"`
	Currency string            `json:"currency,omitempty"`
	Required bool              `json:"required,omitempty"`
	Nullable bool              `json:"nullable,omitempty"`
	Choices  []Choice          `json:"choices,omitempty"`
}

// BatchEditRow exposes the authorized baseline values and revision for one editable row.
type BatchEditRow struct {
	ID       string         `json:"id"`
	Revision string         `json:"revision"`
	Values   map[string]any `json:"values"`
}

// BatchEditDescriptor describes batch editing capabilities for the visible page of a resource.
type BatchEditDescriptor struct {
	Columns    []BatchEditColumn       `json:"columns"`
	Rows       map[string]BatchEditRow `json:"rows"`
	PreviewURL string                  `json:"previewUrl"`
	ApplyURL   string                  `json:"applyUrl"`
}

// BatchEditRecordInput carries one row's submitted edits and expected revision.
type BatchEditRecordInput struct {
	ID       string                     `json:"id"`
	Revision string                     `json:"revision"`
	Values   map[string]json.RawMessage `json:"values"`
}

// BatchEditChange reports the baseline and prospective value of one modified cell.
type BatchEditChange struct {
	From any `json:"from"`
	To   any `json:"to"`
}

// BatchEditPreviewRow lists the effective changes computed for one row.
type BatchEditPreviewRow struct {
	ID       string                     `json:"id"`
	Revision string                     `json:"revision"`
	Changes  map[string]BatchEditChange `json:"changes"`
}

// BatchEditPreview is the side-effect-free diff and signed confirmation returned by preview.
type BatchEditPreview struct {
	Rows           []BatchEditPreviewRow `json:"rows"`
	UnchangedCount int                   `json:"unchangedCount,omitempty"`
	Confirmation   string                `json:"confirmation,omitempty"`
}

// BatchEditApplyResult reports the committed update count and resulting visible revisions.
type BatchEditApplyResult struct {
	Updated   int               `json:"updated"`
	Revisions map[string]string `json:"revisions,omitempty"`
}

// BatchEditConflict describes a single row whose stored revision diverged from the submitted one.
type BatchEditConflict struct {
	ID       string         `json:"id"`
	Revision string         `json:"revision"`
	Values   map[string]any `json:"values"`
}

// BatchEditConflictError reports one or more stale rows during batch preview or apply.
type BatchEditConflictError struct {
	Conflicts []BatchEditConflict `json:"conflicts"`
}

func (*BatchEditConflictError) Error() string {
	return "one or more records changed since they were opened"
}

// BatchEditValidationError reports per-row and per-cell validation failures.
type BatchEditValidationError struct {
	Rows  map[string]map[string]string `json:"errors"`
	Codes map[string]map[string]string `json:"codes,omitempty"`
}

func (*BatchEditValidationError) Error() string { return "invalid batch edit values" }

package resource

import (
	"errors"
	"maps"
)

// ErrActionUnavailable means the record no longer allows a requested transition.
var ErrActionUnavailable = errors.New("resource action is unavailable in the current state")

// ActionCommand supplies public form inputs and the expected version of a record.
// Confirmed acknowledges the prompt. It never grants permission.
type ActionCommand struct {
	Revision  string
	Values    map[string]any
	Confirmed bool
}

// BulkActionCommand applies one shared form to an explicit versioned selection.
type BulkActionCommand struct {
	Records   []RevisionedID
	Values    map[string]any
	Confirmed bool
}

// ActionOutcome reports changes in the caller's transaction. An outer
// transaction still controls the commit. No-op rows retain their revision.
type ActionOutcome struct {
	Changed int
	Records []RevisionedID
}

// RecordActionState describes an authorized action for this particular row.
type RecordActionState struct {
	Key            string            `json:"key"`
	Disabled       string            `json:"disabled,omitempty"`
	DisabledLabels map[string]string `json:"disabledLabels,omitempty"`
}

// Badge formats a text or boolean value using the client's localized status palette.
type Badge struct {
	Tooltip string            `json:"tooltip,omitempty"`
	Label   string            `json:"label"`
	Labels  map[string]string `json:"labels,omitempty"`
	Tone    string            `json:"tone"`
}

// CloneBadges makes an independent copy, including translations.
func CloneBadges(in map[string]Badge) map[string]Badge {
	result := maps.Clone(in)
	for key, item := range result {
		item.Labels = maps.Clone(item.Labels)
		result[key] = item
	}
	return result
}

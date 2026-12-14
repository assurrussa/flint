package workspace

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
)

var (
	ErrInvalidDashboard  = errors.New("invalid dashboard settings")
	ErrDashboardTooLarge = errors.New("dashboard settings exceed the workspace limit")
)

type dashboard struct {
	Order  []string       `json:"order"`
	Hidden []string       `json:"hidden"`
	Spans  dashboardSpans `json:"spans,omitzero"`
}

// A nil map means the client omitted widths. An empty object explicitly
// clears overrides, even when all of them matched the provider defaults.
type dashboardSpans map[string]int

func (s *dashboardSpans) UnmarshalJSON(data []byte) error {
	var spans map[string]int
	if *s != nil || json.Unmarshal(data, &spans) != nil || spans == nil {
		return ErrInvalidDashboard
	}
	if len(spans) > maxKeys {
		return ErrDashboardTooLarge
	}
	for key, width := range spans {
		if !ValidKey(key) || width < 1 || width > 12 {
			return ErrInvalidDashboard
		}
	}
	*s = spans
	return nil
}

func (d dashboard) entry(revision string) (Entry, error) {
	data, err := json.Marshal(d)
	if err != nil {
		return Entry{}, err
	}
	if len(data) > maxPayload {
		return Entry{}, ErrDashboardTooLarge
	}
	return Entry{Value: data, Revision: revision}, nil
}

func decodeDashboard(input Entry) (dashboard, error) {
	if len(input.Value) > maxPayload {
		return dashboard{}, ErrDashboardTooLarge
	}
	if !validEntry(input) {
		return dashboard{}, ErrInvalidDashboard
	}
	// Keep legacy field matching (e.g. Order), but reject two spellings
	// of the same field, duplicate widget keys and malformed Unicode.
	var d dashboard
	err := jsonv2.Unmarshal(input.Value, &d, jsonv2.MatchCaseInsensitiveNames(true),
		json.MatchCaseSensitiveDelimiter(true), jsonv2.RejectUnknownMembers(true))
	if err != nil {
		if errors.Is(err, ErrDashboardTooLarge) {
			return dashboard{}, err
		}
		return dashboard{}, ErrInvalidDashboard
	}
	if len(d.Order) > maxKeys || len(d.Hidden) > maxKeys {
		return dashboard{}, ErrDashboardTooLarge
	}
	if !validKeys(d.Order) || !validKeys(d.Hidden) {
		return dashboard{}, ErrInvalidDashboard
	}
	return d, nil
}

// LegacyDashboard excludes inactive widths from client props and responses,
// leaving their storage and revision intact.
func LegacyDashboard(entry Entry) (Entry, error) {
	if len(entry.Value) == 0 {
		return entry, nil
	}
	var d dashboard
	if err := json.Unmarshal(entry.Value, &d); err != nil || d.Spans == nil {
		return entry, err
	}
	d.Spans = nil
	return d.entry(entry.Revision)
}

// SaveDashboard merges only omitted widths from the supplied revision.
// Save still compares that revision atomically if another request races the read.
func SaveDashboard(ctx context.Context, input Entry, widths bool) (Entry, bool, error) {
	d, err := decodeDashboard(input)
	if err != nil {
		return Entry{}, false, err
	}
	if !widths && d.Spans != nil {
		return Entry{}, false, ErrInvalidDashboard
	}
	if d.Spans == nil && input.Revision != "0" {
		current, err := Read(ctx, DashboardKey)
		if err != nil || current.Revision != input.Revision {
			return current, false, err
		}
		stored, err := decodeDashboard(current)
		if err != nil {
			return Entry{}, false, err
		}
		d.Spans = stored.Spans
	}
	entry, err := d.entry(input.Revision)
	if err != nil {
		return Entry{}, false, err
	}
	return Save(ctx, DashboardKey, entry)
}

package ai

import (
	"context"
	"strings"
	"time"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

type record struct {
	ID      string `json:"id"`
	Text    string `json:"text,omitempty"`
	Version string `json:"version,omitempty"`
}

func validSelection(t Tool, q request, apply bool) bool {
	if q.Records == nil {
		return strings.TrimSpace(q.ID) != "" && len(q.ID) <= 256 && validRequest(t, q, apply)
	}
	if !t.CanBatch || !t.CanApply || len(q.Records) < 2 || len(q.Records) > 10 ||
		q.ID != "" || q.Version != "" || q.Text != "" || q.Locale != "" || q.Confirmed != apply {
		return false
	}
	seen := map[string]bool{}
	for _, r := range q.Records {
		if r.ID == "" || r.ID != strings.TrimSpace(r.ID) || len(r.ID) > 256 || seen[r.ID] ||
			!validRequest(t, request{Version: r.Version, Text: r.Text, Confirmed: q.Confirmed}, apply) {
			return false
		}
		seen[r.ID] = true
	}
	return true
}

type batchSource struct {
	text     string
	provider ProviderConfig
}

// Authorize every source before the first disclosure. Do not pass one record's
// text, output or ID to the provider when drafting another record.
func (c Config) draftBatch(ctx context.Context, ops operations, t Tool, records []record) ([]batchSource, error) {
	sources := make([]batchSource, len(records))
	for i, r := range records {
		if c.Authorize(ctx, t, r.ID) != nil || !c.hasProvider(ctx, t, r.ID) {
			return nil, resource.ErrForbidden
		}
		row, err := t.read(ctx, ops, r.ID)
		if err != nil {
			return nil, err
		}
		sources[i].text, _ = row[t.Field].(string)
		records[i].Version, _ = row["_version"].(string)
		if !validText(sources[i].text) || records[i].Version == "" {
			return nil, resource.ErrForbidden
		}
	}
	for i, r := range records {
		q := request{ID: r.ID, Version: r.Version}
		text, p, err := c.generate(ctx, ops, t, q, sources[i].text)
		if err != nil {
			return nil, err
		}
		records[i].Text, sources[i].provider = text, p
	}
	return sources, nil
}

func (c Config) batch(ctx context.Context, ops operations, t Tool, records []record, apply bool) (reply, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	var sources []batchSource
	if !apply {
		var err error
		sources, err = c.draftBatch(ctx, ops, t, records)
		if err != nil {
			return reply{}, err
		}
	}
	changes := make([]flint.MCPChange, len(records))
	for i, r := range records {
		if c.Authorize(ctx, t, r.ID) != nil {
			return reply{}, resource.ErrForbidden
		}
		changes[i] = flint.MCPChange{ID: r.ID, Version: r.Version, Values: map[string]any{t.Field: r.Text}}
	}
	command, err := ops.Prepare(ctx, t.Resource, changes)
	if err != nil {
		return reply{}, err
	}
	// A later generation or the common review can outlive the first grant.
	for i, r := range records {
		if !apply {
			if err = c.recheck(ctx, ops, t, request{ID: r.ID, Version: r.Version}, sources[i].text); err != nil {
				return reply{}, err
			}
			if p := sources[i].provider; p.policy != nil && !p.policy(ctx, t, r.ID) {
				return reply{}, resource.ErrForbidden
			}
		}
		if c.Authorize(ctx, t, r.ID) != nil || ctx.Err() != nil || apply && !c.hasProvider(ctx, t, r.ID) {
			return reply{}, resource.ErrForbidden
		}
	}
	if apply {
		return reply{}, ops.Apply(ctx, command)
	}
	return reply{Changes: command.Changes, Records: records}, nil
}

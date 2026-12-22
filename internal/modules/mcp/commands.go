package mcp

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/mcpwire"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/resource"
)

// Change binds a patch to one exact version returned by Read. The client
// never supplies authorization, a review decision or executable action code.
type Change struct {
	ID      string         `json:"id"`
	Version string         `json:"version"`
	Values  map[string]any `json:"values"`
}

const batchSize = 100

// Update resolves an entire command before invoking a writer. An explicit
// proposal still uses ProposeUpdate, even when the field allows direct writes.
func (reader *Reader) Update(ctx context.Context, key, requestID string, changes []Change, queued bool) (Proposal, error) {
	if !reader.commands {
		return Proposal{}, resource.ErrForbidden
	}
	if len(changes) == 0 || len(changes) > 1000 || !queued && len(changes) > batchSize {
		return Proposal{}, resource.ErrInvalidQuery
	}
	ordered := slices.Clone(changes)
	slices.SortFunc(ordered, func(a, b Change) int { return strings.Compare(a.ID, b.ID) })
	return reader.propose(ctx, mcpInput{
		key: key, op: resource.Update, id: ordered[0].ID, values: ordered[0].Values,
		requestID: requestID, changes: ordered, queued: queued,
	})
}

func (call *mcpCall) commandRow(ctx context.Context, row *mcpProposalRow, in mcpInput) error {
	encoded, err := json.Marshal(in.changes)
	if err != nil || len(encoded) > mcpwire.MaxInput {
		return resource.ErrInvalidQuery
	}
	for i, c := range in.changes {
		if c.Version == "" || i > 0 && c.ID == in.changes[i-1].ID {
			return resource.ErrInvalidQuery
		}
		if _, err := call.inputRow(ctx, mcpInput{
			key: in.key, op: resource.Update, id: c.ID,
			values: c.Values, requestID: in.requestID,
		}); err != nil {
			return err
		}
	}
	row.Digest = panel.OperationHash("flint:update", in.key, strconv.FormatBool(in.queued), string(encoded))
	return nil
}

func (call *mcpCall) authorizeCommand(ctx context.Context, data mcpProposalData) (bool, error) {
	if data.Candidate.Operation == resource.Create {
		fields := call.fields(ctx, data.Resource, resource.Create)
		direct := call.directCreateFields(ctx, data.Resource, fields)
		if len(direct) == 0 || len(fields) != len(data.Fields) || data.Queued || data.Multiple {
			return false, resource.ErrForbidden
		}
		return subset(data.Fields, direct), nil
	}
	e := call.commandAccess(ctx, data.Resource)
	if len(e.DirectUpdate)+len(e.BulkUpdate) == 0 {
		return false, resource.ErrForbidden
	}
	if data.Multiple && !subset(data.Fields, e.BulkUpdate) || data.Queued && !subset(data.Fields, e.QueueUpdate) {
		return false, resource.ErrForbidden
	}
	if data.Queued && !call.service.host.QueueAvailable() {
		return false, panel.ErrOperationUnavailable
	}
	permitted, err := call.permitted(ctx, data.Resource, resource.Update)
	if err != nil {
		return false, err
	}
	if !subset(data.Fields, permitted) {
		return false, resource.ErrForbidden
	}
	return subset(data.Fields, e.DirectUpdate), nil
}

func (call *mcpCall) prepareData(ctx context.Context, in mcpInput) (mcpProposalData, error) {
	data := mcpProposalData{Resource: in.key}
	plan, err := call.writer(in.key, in.op)
	if err != nil {
		return data, err
	}
	if len(in.changes) == 0 {
		c, err := plan.Prepare(ctx, in.op, in.id, in.values)
		data.Candidate = c
		if in.createCommand && err == nil {
			for _, change := range c.Changes {
				data.Fields = append(data.Fields, change.Field)
			}
			data.Direct, err = call.authorizeCommand(ctx, data)
			if !data.Direct {
				data.Fields = nil
			}
		}
		return data, err
	}
	data.Multiple = len(in.changes) > 1
	data.Queued = in.queued
	for _, change := range in.changes {
		for key := range change.Values {
			if !slices.Contains(data.Fields, key) {
				data.Fields = append(data.Fields, key)
			}
		}
	}
	slices.Sort(data.Fields)
	direct, err := call.authorizeCommand(ctx, data)
	if err != nil {
		return data, err
	}
	data.Direct = direct
	for _, change := range in.changes {
		c, err := plan.Prepare(ctx, resource.Update, change.ID, change.Values)
		if err != nil {
			return data, err
		}
		if c.ID != change.ID || c.Revision == "" || change.Version != RecordVersion(in.key, c.ID, c.Revision) {
			return data, ErrMCPConflict
		}
		if len(data.Candidate.Changes) == 0 {
			data.Candidate = c
		} else if len(c.Changes) > 0 {
			data.Batch = append(data.Batch, c)
		}
	}
	return data, nil
}

func (data mcpProposalData) candidates() []laravelmodel.ProposalCandidate {
	return append([]laravelmodel.ProposalCandidate{data.Candidate}, data.Batch...)
}

func (data mcpProposalData) changes() []ProposalChange {
	if !data.Multiple {
		return data.Candidate.Changes
	}
	var out []ProposalChange
	for _, c := range data.candidates() {
		for _, item := range c.Changes {
			item.Label = "#" + c.ID + " · " + item.Label
			item.Field = c.ID + "." + item.Field
			out = append(out, item)
		}
	}
	return out
}

func (call *mcpCall) executeDirect(ctx context.Context, row *mcpProposalRow, data mcpProposalData) error {
	direct, err := call.authorizeCommand(ctx, data)
	if err != nil {
		return err
	}
	if !direct {
		return resource.ErrForbidden
	}
	ctx, err = call.service.host.EnableDirectWrite(ctx, mcpActor(call.source().account))
	if err != nil {
		return err
	}
	return call.transition(ctx, row, data, proposalApplied)
}

func (call *mcpCall) applyCommand(ctx context.Context, row *mcpProposalRow, data mcpProposalData,
	before func(context.Context) error,
) (string, error) {
	plan, err := call.writer(data.Resource, data.Candidate.Operation)
	if err != nil {
		return "", err
	}
	if len(data.Batch) == 0 {
		return plan.Apply(ctx, data.Candidate, row.ID, func() error { return before(ctx) })
	}
	// A stale conflict is a persisted decision. Roll back the entire business
	// batch before the enclosing transaction marks the decision stale.
	err = db.Transaction(ctx, func(tx context.Context) error {
		for _, c := range data.candidates() {
			if _, err := plan.Apply(tx, c, row.ID, func() error { return before(tx) }); err != nil {
				return err
			}
		}
		return nil
	})
	return "", err
}

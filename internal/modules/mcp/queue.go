package mcp

import (
	"context"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const proposalQueued = "queued"

func validBatch(ctx context.Context, operation, proposal string, start, end, total int) bool {
	return db.InTransaction(ctx) && validProposalID(proposal) && operation != "" &&
		start >= 0 && end > start && end <= total && end-start <= batchSize
}

// RunBatch restores only the original employee and grant. An operation ID
// alone is never authority to access any record or to approve a proposal.
func (s *Service) RunBatch(ctx context.Context, operation, proposal, key string, start, end, total int) error {
	if !validBatch(ctx, operation, proposal, start, end, total) {
		return resource.ErrForbidden
	}
	actor, err := panelweb.VerifiedPrincipal(ctx)
	if err != nil {
		return resource.ErrForbidden
	}
	id, err := strconv.ParseInt(actor.Subject, 10, 64)
	if err != nil || actor != mcpActor(id) {
		return resource.ErrForbidden
	}
	if err = lockMCPAccount(ctx, id); err != nil {
		return err
	}
	account, err := adminauth.Find(ctx, id)
	if err != nil {
		return resource.ErrForbidden
	}
	ctx, generation, err := s.host.Authorize(ctx, actor)
	if err != nil {
		return resource.ErrForbidden
	}
	partition, err := s.partition(ctx, actor)
	if err != nil {
		return resource.ErrForbidden
	}
	viewer := proposalViewer{service: s, account: account, generation: generation, partition: partition}
	row, call, err := viewer.lookup(ctx, proposal)
	if err != nil || row.ResultID != operation || row.Status != proposalQueued || row.OwnerHash != call.owner() {
		return resource.ErrForbidden
	}
	if err = call.lockGrant(ctx); err != nil {
		return resource.ErrForbidden
	}
	data, err := row.decode(ctx)
	if err != nil || !data.Queued || data.Resource != key || 1+len(data.Batch) != total {
		return resource.ErrForbidden
	}
	if call.remote != nil {
		call.remote.write = data.Direct
	}
	verify := func() error { return call.validateBatch(ctx, data) }
	if err = verify(); err != nil {
		return err
	}
	var writer context.Context
	if data.Direct {
		writer, err = s.host.EnableDirectWrite(ctx, actor)
	} else {
		writer, err = s.host.EnableProposalWrite(ctx, actor)
	}
	if err != nil {
		return err
	}
	plan := s.proposals[key]
	for _, candidate := range data.candidates()[start:end] {
		if _, err = plan.Apply(writer, candidate, proposal, verify); err != nil {
			return err
		}
	}
	if err = verify(); err != nil {
		return err
	}
	return adminauth.Audit(ctx, id, "mcp_batch_applied", "accepted")
}

func (call *mcpCall) validateBatch(ctx context.Context, data mcpProposalData) error {
	if data.ExpiresAt > 0 && date.Now(ctx).UnixMilli() >= data.ExpiresAt {
		return resource.ErrForbidden
	}
	if e := call.checkLocked(ctx); e != nil {
		return resource.ErrForbidden
	}
	direct, e := call.authorizeCommand(ctx, data)
	if e != nil || data.Direct && !direct {
		return resource.ErrForbidden
	}
	return nil
}

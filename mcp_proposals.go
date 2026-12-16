package flint

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/mcpwire"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/resource"
)

var (
	ErrMCPConflict = errors.New("flint: conflicting proposal request")
	ErrMCPLimited  = errors.New("flint: proposal limit reached")
)

// MCPProposalChange contains only the explicitly authorized display values.
type MCPProposalChange = laravelmodel.ProposalChange

type MCPProposal struct {
	ProposalID string              `json:"proposalId,omitempty"`
	Operation  string              `json:"operation"`
	Status     string              `json:"status"`
	Changes    []MCPProposalChange `json:"changes,omitempty"`
	ReviewURL  string              `json:"reviewUrl,omitempty"`
	ReviewPath string              `json:"reviewPath,omitempty"`
	ExpiresAt  *time.Time          `json:"expiresAt,omitempty"`
}

type MCPProposalStatus struct {
	ProposalID string `json:"proposalId"`
	Status     string `json:"status"`
}

// ProposeCreate prepares one candidate. Only an authenticated panel decision can insert it.
func (reader *MCPReader) ProposeCreate(
	ctx context.Context, key string, values map[string]any, requestID string,
) (MCPProposal, error) {
	return reader.propose(ctx, mcpInput{key, resource.Create, "", values, requestID})
}

// ProposeUpdate prepares one patch, leaving the original record untouched.
func (reader *MCPReader) ProposeUpdate(
	ctx context.Context, key, id string, values map[string]any, requestID string,
) (MCPProposal, error) {
	return reader.propose(ctx, mcpInput{key, resource.Update, id, values, requestID})
}

type mcpInput struct {
	key       string
	op        resource.Operation
	id        string
	values    map[string]any
	requestID string
}

func (call *mcpCall) owner() string {
	return panel.OperationHash(mcpActor(call.source().account).Subject, call.grant.Partition)
}

func (call *mcpCall) inputRow(ctx context.Context, in mcpInput) (mcpProposalRow, error) {
	allowed, err := call.permitted(ctx, in.key, in.op)
	if err != nil {
		return mcpProposalRow{}, err
	}
	if strings.TrimSpace(in.requestID) == "" || !utf8.ValidString(in.requestID) || utf8.RuneCountInString(in.requestID) > 128 ||
		len(in.values) == 0 || in.op == resource.Update && in.id == "" {
		return mcpProposalRow{}, resource.ErrInvalidQuery
	}
	for name, value := range in.values {
		if !slices.Contains(allowed, name) {
			return mcpProposalRow{}, resource.ErrInvalidQuery
		}
		switch value.(type) {
		case string, bool:
		default:
			return mcpProposalRow{}, resource.ErrInvalidQuery
		}
	}
	encoded, err := json.Marshal(in.values)
	if err != nil || len(encoded) > mcpwire.MaxInput {
		return mcpProposalRow{}, resource.ErrInvalidQuery
	}
	owner := call.owner()
	src := call.source()
	hash := panel.OperationHash(owner, call.key.ID, in.requestID)
	if call.remote != nil {
		hash = panel.OperationHash("flint/mcp/remote/v1", owner, src.kind, src.id, call.remote.row.ClientKey, in.requestID)
	}
	return mcpProposalRow{
		OwnerHash: owner, KeyID: call.key.ID, SourceKind: src.kind, SourceID: src.id, RequestHash: hash,
		Digest: panel.OperationHash(in.key, string(in.op), in.id, string(encoded)), Status: proposalPending,
	}, nil
}

func (reader *MCPReader) propose(ctx context.Context, in mcpInput) (MCPProposal, error) {
	ctx, call, err := reader.begin(ctx)
	if err != nil {
		return MCPProposal{}, err
	}
	row, err := call.inputRow(ctx, in)
	if err != nil {
		return MCPProposal{}, err
	}
	ctx = adminauth.WithOperation(ctx)
	result, err := db.TransactionValue(ctx, func(tx context.Context) (MCPProposal, error) {
		if e := call.lock(tx); e != nil {
			return MCPProposal{}, e
		}
		return call.prepare(tx, row, in)
	})
	if err != nil {
		if _, ok := errors.AsType[*resource.ValidationError](err); ok {
			return MCPProposal{}, resource.ErrInvalidQuery
		}
		return MCPProposal{}, err
	}
	if err = call.finishProposal(ctx, in.key, in.op, result.ProposalID); err != nil {
		return MCPProposal{}, err
	}
	return result, nil
}

func (call *mcpCall) prepare(ctx context.Context, row mcpProposalRow, in mcpInput) (MCPProposal, error) {
	prev, err := proposalRows(ctx).WhereEq(proposalRequest, row.RequestHash).LockForUpdate().First[mcpProposalRow](ctx)
	if err != nil && !db.IsNotFound(err) {
		return MCPProposal{}, err
	}
	if err = call.checkLocked(ctx); err != nil {
		return MCPProposal{}, err
	}
	if prev.ID != "" && prev.PurgeAt > date.Now(ctx).UnixMilli() {
		if prev.Digest != row.Digest {
			return MCPProposal{}, ErrMCPConflict
		}
		data, _, e := call.review(ctx, prev)
		if e != nil {
			return MCPProposal{}, e
		}
		return call.response(ctx, prev, data), nil
	}
	if prev.ID != "" {
		if _, err = proposalRows(ctx).WhereEq("id", prev.ID).Delete(ctx); err != nil {
			return MCPProposal{}, err
		}
	}
	if err = call.budget(ctx, row); err != nil {
		return MCPProposal{}, err
	}
	candidate, err := call.service.proposals[in.key].Prepare(ctx, in.op, in.id, in.values)
	if err != nil {
		return MCPProposal{}, err
	}
	if len(candidate.Changes) == 0 {
		row.Status = proposalUnchanged
	}
	// Host validation can outlive the row policy that admitted the preview.
	// Recheck the actual record and relation choices before persisting its diff.
	if call.remote != nil {
		if _, err = call.permitted(ctx, in.key, in.op); err != nil {
			return MCPProposal{}, err
		}
		if _, err = call.service.proposals[in.key].Review(ctx, candidate, ""); err != nil {
			return MCPProposal{}, err
		}
	}
	data := mcpProposalData{Resource: in.key, Candidate: candidate}
	if err = call.checkLocked(ctx); err != nil {
		return MCPProposal{}, err
	}
	// A short input can replace a very long value. Do not leave a pending
	// proposal or consume the request ID if the diff cannot be delivered.
	row.initialize(ctx)
	if call.remote != nil {
		row.ExpiresAt = min(row.ExpiresAt, time.Unix(call.remote.row.ExpiresAt, 0).UnixMilli(), call.remote.expiry.UnixMilli())
		if row.ExpiresAt <= row.CreatedAt {
			return MCPProposal{}, ErrUnauthenticated
		}
	}
	response := call.response(ctx, row, data)
	if err = mcpwire.CheckResult(response); err != nil {
		return MCPProposal{}, err
	}
	if err = row.insert(ctx, data); err != nil {
		return MCPProposal{}, err
	}
	if row.Status == proposalPending {
		if err = adminauth.Audit(ctx, call.source().account, "mcp_proposal_created", "accepted"); err != nil {
			return MCPProposal{}, err
		}
	}
	if err = pruneProposals(ctx); err != nil {
		return MCPProposal{}, err
	}
	return response, nil
}

func (call *mcpCall) response(ctx context.Context, row mcpProposalRow, data mcpProposalData) MCPProposal {
	response := MCPProposal{Operation: string(data.Candidate.Operation), Status: row.status(ctx)}
	if row.Status != proposalUnchanged {
		expiry := time.UnixMilli(row.ExpiresAt).UTC()
		response.ProposalID = row.ID
		response.ExpiresAt = &expiry
		response.ReviewPath = call.service.panel.URL(mcpProposalsPath + "/" + row.ID)
		if call.remote != nil && response.Status == proposalPending {
			response.ReviewURL = call.service.reviewOrigin + response.ReviewPath
		}
		response.Changes = data.Candidate.Changes
	}
	return response
}

func (call *mcpCall) review(ctx context.Context, row mcpProposalRow) (mcpProposalData, string, error) {
	var empty mcpProposalData
	if row.OwnerHash != call.owner() || !row.belongsTo(call.source()) {
		return empty, "", resource.ErrNotFound
	}
	data, err := row.decode(ctx)
	if err != nil {
		return empty, "", err
	}
	keys, err := call.permitted(ctx, data.Resource, data.Candidate.Operation)
	if err != nil {
		return empty, "", err
	}
	for _, change := range data.Candidate.Changes {
		if !slices.Contains(keys, change.Field) {
			return empty, "", resource.ErrNotFound
		}
	}
	plan := call.service.proposals[data.Resource]
	title, err := plan.Review(ctx, data.Candidate, row.ResultID)
	// A new field binding may no longer accept a previously valid value.
	// Hide that snapshot without blocking other proposals in the same list.
	if _, invalid := errors.AsType[*resource.ValidationError](err); invalid || errors.Is(err, resource.ErrInvalidQuery) {
		return empty, "", resource.ErrNotFound
	}
	if err != nil {
		return empty, "", err
	}
	if !slices.Contains(call.grant.issued(data.Resource).Detail, plan.TitleField()) {
		title = ""
	}
	return data, title, nil
}

func validProposalID(id string) bool {
	raw, ok := strings.CutPrefix(id, "p_")
	return ok && validKeyID(raw)
}

// ProposalStatus reveals no historical values, action URL or browser proof.
func (reader *MCPReader) ProposalStatus(ctx context.Context, id string) (MCPProposalStatus, error) {
	ctx, call, err := reader.begin(ctx)
	if err != nil {
		return MCPProposalStatus{}, err
	}
	if !validProposalID(id) || !reader.create && !reader.update {
		return MCPProposalStatus{}, resource.ErrNotFound
	}
	row, err := findProposal(ctx, proposalRows(ctx).WhereEq("id", id).WhereEq(proposalOwner, call.owner()))
	if err != nil {
		return MCPProposalStatus{}, err
	}
	data, _, err := call.review(ctx, row)
	if err != nil {
		return MCPProposalStatus{}, err
	}
	if err = call.finishProposal(ctx, data.Resource, data.Candidate.Operation, row.ID); err != nil {
		return MCPProposalStatus{}, err
	}
	return MCPProposalStatus{row.ID, row.status(ctx)}, nil
}

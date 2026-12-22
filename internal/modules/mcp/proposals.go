package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/auth"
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

// ProposalChange contains only the explicitly authorized display values.
type ProposalChange = laravelmodel.ProposalChange

type Proposal struct {
	OperationID string           `json:"operationId,omitempty"`
	ProposalID  string           `json:"proposalId,omitempty"`
	Operation   string           `json:"operation"`
	Status      string           `json:"status"`
	Changes     []ProposalChange `json:"changes,omitempty"`
	ReviewURL   string           `json:"reviewUrl,omitempty"`
	ReviewPath  string           `json:"reviewPath,omitempty"`
	ExpiresAt   *time.Time       `json:"expiresAt,omitempty"`
}

type ProposalStatus struct {
	ProposalID string `json:"proposalId"`
	Status     string `json:"status"`
}

// ProposeCreate prepares one candidate. Only an authenticated panel decision can insert it.
func (reader *Reader) ProposeCreate(
	ctx context.Context, key string, values map[string]any, requestID string,
) (Proposal, error) {
	return reader.propose(ctx, mcpInput{key: key, op: resource.Create, values: values, requestID: requestID})
}

// ProposeUpdate prepares one patch, leaving the original record untouched.
func (reader *Reader) ProposeUpdate(
	ctx context.Context, key, id string, values map[string]any, requestID string,
) (Proposal, error) {
	return reader.propose(ctx, mcpInput{key: key, op: resource.Update, id: id, values: values, requestID: requestID})
}

type mcpInput struct {
	createCommand bool
	changes       []Change
	queued        bool
	key           string
	op            resource.Operation
	id            string
	values        map[string]any
	requestID     string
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

func (reader *Reader) propose(ctx context.Context, in mcpInput) (Proposal, error) {
	ctx, call, err := reader.begin(ctx)
	if err != nil {
		return Proposal{}, err
	}
	row, err := call.inputRow(ctx, in)
	if err != nil {
		return Proposal{}, err
	}
	if in.createCommand {
		row.Digest = panel.OperationHash("flint:create", row.Digest)
	}
	if len(in.changes) > 0 {
		if err = call.commandRow(ctx, &row, in); err != nil {
			return Proposal{}, err
		}
	}
	ctx = adminauth.WithOperation(ctx)
	result, err := db.TransactionValue(ctx, func(tx context.Context) (Proposal, error) {
		if e := call.lock(tx); e != nil {
			return Proposal{}, e
		}
		return call.prepare(tx, row, in)
	})
	if err != nil {
		if _, ok := errors.AsType[*resource.ValidationError](err); ok {
			return Proposal{}, resource.ErrInvalidQuery
		}
		return Proposal{}, err
	}
	if err = call.finishProposal(ctx, in.key, in.op, result.ProposalID); err != nil {
		return Proposal{}, err
	}
	return result, nil
}

func (call *mcpCall) prepare(ctx context.Context, row mcpProposalRow, in mcpInput) (Proposal, error) {
	prev, err := proposalRows(ctx).WhereEq(proposalRequest, row.RequestHash).LockForUpdate().First[mcpProposalRow](ctx)
	if err != nil && !db.IsNotFound(err) {
		return Proposal{}, err
	}
	if err = call.checkLocked(ctx); err != nil {
		return Proposal{}, err
	}
	if prev.ID != "" && prev.PurgeAt > date.Now(ctx).UnixMilli() {
		if prev.Digest != row.Digest {
			return Proposal{}, ErrMCPConflict
		}
		data, _, e := call.review(ctx, prev)
		if e != nil {
			return Proposal{}, e
		}
		replay := call.response(ctx, prev, data)
		replay.Status, e = call.currentStatus(ctx, prev, data.Resource)
		return replay, e
	}
	if prev.ID != "" {
		if _, err = proposalRows(ctx).WhereEq("id", prev.ID).Delete(ctx); err != nil {
			return Proposal{}, err
		}
	}
	if err = call.budget(ctx, row); err != nil {
		return Proposal{}, err
	}
	data, err := call.prepareData(ctx, in)
	if err != nil {
		return Proposal{}, err
	}
	return call.persist(ctx, row, in, data)
}

func (call *mcpCall) persist(ctx context.Context, row mcpProposalRow, in mcpInput, data mcpProposalData) (Proposal, error) {
	var err error
	if len(data.Candidate.Changes) == 0 {
		row.Status = proposalUnchanged
	}
	// Host validation can outlive the row policy that admitted the preview.
	// Recheck the actual record and relation choices before persisting its diff.
	if call.remote != nil {
		if _, err = call.permitted(ctx, in.key, in.op); err != nil {
			return Proposal{}, err
		}
		plan, e := call.writer(in.key, in.op)
		if e != nil {
			return Proposal{}, e
		}
		for _, c := range data.candidates() {
			if _, err = plan.Review(ctx, c, ""); err != nil {
				return Proposal{}, err
			}
		}
	}

	if err = call.checkLocked(ctx); err != nil {
		return Proposal{}, err
	}
	// A short input can replace a very long value. Do not leave a pending
	// proposal or consume the request ID if the diff cannot be delivered.
	row.initialize(ctx)
	if call.remote != nil {
		data.ExpiresAt = min(time.Unix(call.remote.row.ExpiresAt, 0).UnixMilli(), call.remote.expiry.UnixMilli())
		row.ExpiresAt = min(row.ExpiresAt, data.ExpiresAt)
		if row.ExpiresAt <= row.CreatedAt {
			return Proposal{}, auth.ErrUnauthenticated
		}
	}
	response := call.response(ctx, row, data)
	if err = mcpwire.CheckResult(response); err != nil {
		return Proposal{}, err
	}
	if err = row.insert(ctx, data); err != nil {
		return Proposal{}, err
	}
	if row.Status == proposalPending {
		if err = adminauth.Audit(ctx, call.source().account, "mcp_proposal_created", "accepted"); err != nil {
			return Proposal{}, err
		}
	}
	if row.Status == proposalPending && data.Direct {
		if err = call.executeDirect(ctx, &row, data); err != nil {
			return Proposal{}, err
		}
		response = call.response(ctx, row, data)
	}
	if err = pruneProposals(ctx); err != nil {
		return Proposal{}, err
	}
	return response, nil
}

func (call *mcpCall) response(ctx context.Context, row mcpProposalRow, data mcpProposalData) Proposal {
	response := Proposal{Operation: string(data.Candidate.Operation), Status: row.status(ctx)}
	if row.Status != proposalUnchanged {
		expiry := time.UnixMilli(row.ExpiresAt).UTC()
		response.ProposalID = row.ID
		response.ExpiresAt = &expiry
		response.ReviewPath = call.service.host.URL(mcpProposalsPath + "/" + row.ID)
		if call.remote != nil && response.Status == proposalPending {
			response.ReviewURL = call.service.reviewOrigin + response.ReviewPath
		}
		response.Changes = data.changes()
		if row.Status == proposalQueued {
			response.OperationID = row.ResultID
		}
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
	if data.Multiple || data.Queued {
		if _, err = call.authorizeCommand(ctx, data); err != nil {
			return empty, "", err
		}
	}
	for _, c := range data.candidates() {
		for _, change := range c.Changes {
			if !slices.Contains(keys, change.Field) {
				return empty, "", resource.ErrNotFound
			}
		}
	}
	plan, err := call.writer(data.Resource, data.Candidate.Operation)
	if err != nil {
		return empty, "", err
	}
	for _, c := range data.Batch {
		if _, e := plan.Review(ctx, c, ""); e != nil {
			return empty, "", e
		}
	}
	appliedID := row.ResultID
	if data.Queued {
		appliedID = ""
	}
	title, err := plan.Review(ctx, data.Candidate, appliedID)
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

// A queued decision records acceptance. Only the linked, authorized
// operation knows whether all batches were applied, stopped or failed.
func (call *mcpCall) currentStatus(ctx context.Context, row mcpProposalRow, key string) (string, error) {
	if row.Status != proposalQueued {
		return row.status(ctx), nil
	}
	return call.service.host.MCPStatus(ctx, row.ResultID, row.ID, key)
}

// ProposalStatus reveals no historical values, action URL or browser proof.
func (reader *Reader) ProposalStatus(ctx context.Context, id string) (ProposalStatus, error) {
	ctx, call, err := reader.begin(ctx)
	if err != nil {
		return ProposalStatus{}, err
	}
	if !validProposalID(id) || !reader.create && !reader.update {
		return ProposalStatus{}, resource.ErrNotFound
	}
	row, err := findProposal(ctx, proposalRows(ctx).WhereEq("id", id).WhereEq(proposalOwner, call.owner()))
	if err != nil {
		return ProposalStatus{}, err
	}
	data, _, err := call.review(ctx, row)
	if err != nil {
		return ProposalStatus{}, err
	}
	status, err := call.currentStatus(ctx, row, data.Resource)
	if err != nil {
		return ProposalStatus{}, err
	}
	if err = call.finishProposal(ctx, data.Resource, data.Candidate.Operation, row.ID); err != nil {
		return ProposalStatus{}, err
	}
	return ProposalStatus{row.ID, status}, nil
}

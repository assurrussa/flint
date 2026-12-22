package mcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/rbacsql"
	"github.com/assurrussa/flint/resource"
)

const (
	proposalStatus    = "status"
	proposalPayload   = "payload"
	proposalExpiry    = "expires_at"
	proposalPurge     = "purge_at"
	proposalCreated   = "created_at"
	proposalTable     = "mcp_proposals"
	proposalPending   = "pending"
	proposalApplied   = "applied"
	proposalRejected  = "rejected"
	proposalExpired   = "expired"
	proposalStale     = "stale"
	proposalUnchanged = "unchanged"
	proposalLifetime  = 15 * time.Minute
	proposalRetention = 24 * time.Hour
	proposalRequest   = "request_hash"
	proposalKey       = "key_id"
	proposalOwner     = "owner_hash"
	proposalResult    = "result_id"
)

type mcpProposalRow struct {
	SourceKind, SourceID                                                 string
	ID, OwnerHash, KeyID, RequestHash, Digest, Payload, Status, ResultID string
	CreatedAt, ExpiresAt, PurgeAt                                        int64
}

type mcpProposalData struct {
	ExpiresAt int64                            `json:"sourceExpiry,omitempty"`
	Batch     []laravelmodel.ProposalCandidate `json:"batch,omitempty"`
	Fields    []string                         `json:"fields,omitempty"`
	Multiple  bool                             `json:"multiple,omitempty"`
	Direct    bool                             `json:"direct,omitempty"`
	Queued    bool                             `json:"queued,omitempty"`
	ID        string                           `json:"id"`
	Resource  string                           `json:"resource"`
	Candidate laravelmodel.ProposalCandidate   `json:"candidate"`
}

func mcpProposalMigration() db.Migration {
	return db.Migration{Name: "2026_12_13_220000_create_flint_mcp_proposals", Run: func(ctx context.Context) error {
		table := panelstore.Table(ctx, proposalTable)
		if exists, err := schema.HasTable(ctx, table); err != nil {
			return err
		} else if !exists {
			if err = schema.Create(ctx, table, func(t *schema.Blueprint) {
				t.String("id").Length(34).Primary()
				for _, col := range []string{proposalKey, proposalOwner, proposalRequest, mcpDigestColumn, proposalStatus} {
					t.String(col).Length(64)
				}
				t.LongText(proposalPayload)
				t.LongText(proposalResult)
				t.BigInteger(proposalCreated)
				t.BigInteger(proposalExpiry)
				t.BigInteger(proposalPurge)
			}); err != nil {
				return err
			}
		}
		for _, idx := range []struct {
			name    string
			columns []string
		}{
			{"mcp_request_uq", []string{proposalRequest}},
			{"mcp_owner_time_idx", []string{proposalOwner, proposalCreated}},
			{"mcp_key_time_idx", []string{proposalKey, proposalCreated}},
			{"mcp_purge_idx", []string{proposalPurge}},
		} {
			name := panelstore.Table(ctx, idx.name)
			if exists, err := schema.HasIndex(ctx, table, name); err != nil {
				return err
			} else if exists {
				continue
			}
			if err := schema.Alter(ctx, table, func(t *schema.Blueprint) {
				if idx.name == "mcp_request_uq" {
					t.Unique(idx.columns...).Name(name)
				} else {
					t.Index(idx.columns...).Name(name)
				}
			}); err != nil {
				return err
			}
		}
		return nil
	}}
}

func proposalRows(ctx context.Context) *db.Query {
	return db.Table(panelstore.Table(ctx, proposalTable)).On(db.From(ctx).Writer())
}

func (row mcpProposalRow) status(ctx context.Context) string {
	if row.Status == proposalPending && date.Now(ctx).UnixMilli() >= row.ExpiresAt {
		return proposalExpired
	}
	return row.Status
}

func (row mcpProposalRow) decode(ctx context.Context) (mcpProposalData, error) {
	var data mcpProposalData
	enc, err := crypt.From(ctx)
	if err != nil {
		return data, err
	}
	raw, err := enc.DecryptString(row.Payload)
	if err != nil {
		return data, err
	}
	if err = json.Unmarshal([]byte(raw), &data); err != nil {
		return data, err
	}
	if data.ID != row.ID {
		return data, resource.ErrNotFound
	}
	return data, nil
}

func (row *mcpProposalRow) initialize(ctx context.Context) {
	var nonce [16]byte
	_, _ = rand.Read(nonce[:])
	row.ID = "p_" + hex.EncodeToString(nonce[:])
	now := date.Now(ctx)
	row.CreatedAt = now.UnixMilli()
	row.ExpiresAt = now.Add(proposalLifetime).UnixMilli()
	row.PurgeAt = now.Add(proposalRetention).UnixMilli()
}

func (row *mcpProposalRow) insert(ctx context.Context, data mcpProposalData) error {
	data.ID = row.ID
	enc, err := crypt.From(ctx)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	row.Payload = enc.EncryptString(string(raw))
	return proposalRows(ctx).Insert(ctx, db.Values{
		proposalSourceKind: row.SourceKind, proposalSourceID: row.SourceID,
		"id": row.ID, proposalKey: row.KeyID, proposalOwner: row.OwnerHash, proposalRequest: row.RequestHash,
		mcpDigestColumn: row.Digest, proposalPayload: row.Payload, proposalStatus: row.Status, proposalResult: "",
		proposalCreated: row.CreatedAt, proposalExpiry: row.ExpiresAt, proposalPurge: row.PurgeAt,
	})
}

func (row *mcpProposalRow) decide(ctx context.Context, status, id string, accountID int64) error {
	n, err := proposalRows(ctx).WhereEq("id", row.ID).WhereEq(proposalStatus, proposalPending).
		Update(ctx, db.Values{proposalStatus: status, proposalResult: id})
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrMCPConflict
	}
	row.Status, row.ResultID = status, id
	return adminauth.Audit(ctx, accountID, "mcp_proposal_"+status, "accepted")
}

// Count new requests on the writer so restarting stdio or opening a second
// connection cannot bypass the budget. The account lock serializes this check.
func (call *mcpCall) budget(ctx context.Context, row mcpProposalRow) error {
	src := call.source()
	now := date.Now(ctx)
	q := proposalRows(ctx).WhereGt(proposalCreated, now.Add(-time.Minute).UnixMilli())
	if src.kind == sourceKey {
		q = q.WhereEq(proposalKey, src.id)
	} else {
		q = q.WhereEq(proposalSourceKind, src.kind).WhereEq(proposalSourceID, src.id)
	}
	recent, err := q.Count(ctx)
	if err != nil {
		return err
	}
	if recent >= 10 {
		return ErrMCPLimited
	}
	pending, err := call.service.activeProposalRows(ctx, src.account, src.securityVersion).
		WhereEq(proposalOwner, row.OwnerHash).WhereEq(proposalStatus, proposalPending).
		WhereGt(proposalExpiry, now.UnixMilli()).Count(ctx)
	if err != nil {
		return err
	}
	if pending >= 25 {
		return ErrMCPLimited
	}
	return nil
}

func pruneProposals(ctx context.Context) error {
	now := date.Now(ctx).UnixMilli()
	rows, err := proposalRows(ctx).Select("id").WhereLe(proposalPurge, now).
		OrderBy(proposalPurge).Limit(100).Get[struct{ ID string }](ctx)
	if err != nil || len(rows) == 0 {
		return err
	}
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	_, err = proposalRows(ctx).WhereIn("id", ids).WhereLe(proposalPurge, now).Delete(ctx)
	return err
}

// Delay consistent reads until the lock chain has been acquired. A previous
// MySQL snapshot must not outlive a wait for an account or key change.
// Lock in the same order for an immediate write and each queued batch.
// Do this before any consistent read can freeze a stale MySQL account snapshot.
func lockMCPAccount(ctx context.Context, id int64) error {
	if err := rbacsql.LockGeneration(ctx); err != nil {
		return err
	}
	_, err := db.Table(panelstore.Table(ctx, panelstore.AdminAccounts)).WhereEq("id", id).
		Update(ctx, db.Values{"security_version": db.Raw("security_version")})
	return err
}

func (call *mcpCall) lock(ctx context.Context) error {
	if err := lockMCPAccount(ctx, call.source().account); err != nil {
		return err
	}
	return call.lockGrant(ctx)
}

func (call *mcpCall) lockGrant(ctx context.Context) error {
	err := call.lockSource(ctx)
	if db.IsNotFound(err) {
		return resource.ErrNotFound
	}
	return err
}

func (call *mcpCall) checkLocked(ctx context.Context) error {
	if err := call.checkSource(ctx); err != nil {
		return err
	}
	if err := call.service.host.DirectHostPolicy(ctx, mcpActor(call.source().account)); err != nil {
		return err
	}
	if err := call.service.proposalPermission(ctx); err != nil {
		return err
	}
	return call.finish(ctx)
}

func findProposal(ctx context.Context, q *db.Query) (mcpProposalRow, error) {
	row, err := q.First[mcpProposalRow](ctx)
	if db.IsNotFound(err) || err == nil && row.PurgeAt <= date.Now(ctx).UnixMilli() {
		return mcpProposalRow{}, resource.ErrNotFound
	}
	return row, err
}

var errProposalDeadline = errors.New("flint: proposal expired before write")

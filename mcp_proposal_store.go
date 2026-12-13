package flint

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
	ID, OwnerHash, KeyID, RequestHash, Digest, Payload, Status, ResultID string
	CreatedAt, ExpiresAt, PurgeAt                                        int64
}

type mcpProposalData struct {
	ID        string                         `json:"id"`
	Resource  string                         `json:"resource"`
	Candidate laravelmodel.ProposalCandidate `json:"candidate"`
}

func mcpProposalMigration() db.Migration {
	return db.Migration{Name: "2026_12_13_220000_create_flint_mcp_proposals", Run: func(ctx context.Context) error {
		table := panelstore.Table(ctx, proposalTable)
		if exists, err := schema.HasTable(ctx, table); err != nil {
			return err
		} else if !exists {
			if err = schema.Create(ctx, table, func(t *schema.Blueprint) {
				t.String("id").Length(34).Primary()
				for _, col := range []string{proposalKey, proposalOwner, proposalRequest, mcpDigestColumn, opStatus} {
					t.String(col).Length(64)
				}
				t.LongText(opPayload)
				t.LongText(proposalResult)
				t.BigInteger(proposalCreated)
				t.BigInteger(opExpiry)
				t.BigInteger(opPurge)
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
			{"mcp_purge_idx", []string{opPurge}},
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

// A revoked, expired or superseded key leaves no actionable proposals. Remove
// these rows before paginating or counting slots. Each review still checks
// the complete grant, account, partition and record policies.
func activeProposalRows(ctx context.Context, accountID, securityVersion int64) *db.Query {
	keyTable := panelstore.Table(ctx, mcpTable)
	live := db.Table(keyTable).WhereColumn(keyTable+".id", "=", panelstore.Table(ctx, proposalTable)+"."+proposalKey).
		WhereEq(mcpAccount, accountID).WhereEq("security_version", securityVersion).
		WhereEq(mcpRevoked, 0).WhereGt("expires_at", date.Now(ctx).Unix())
	return proposalRows(ctx).WhereExists(live)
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
		"id": row.ID, proposalKey: row.KeyID, proposalOwner: row.OwnerHash, proposalRequest: row.RequestHash,
		mcpDigestColumn: row.Digest, opPayload: row.Payload, opStatus: row.Status, proposalResult: "",
		proposalCreated: row.CreatedAt, opExpiry: row.ExpiresAt, opPurge: row.PurgeAt,
	})
}

func (row *mcpProposalRow) decide(ctx context.Context, status, id string, accountID int64) error {
	n, err := proposalRows(ctx).WhereEq("id", row.ID).WhereEq(opStatus, proposalPending).
		Update(ctx, db.Values{opStatus: status, proposalResult: id})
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
func (row mcpProposalRow) budget(ctx context.Context, key mcpKey) error {
	now := date.Now(ctx)
	recent, err := proposalRows(ctx).WhereEq(proposalKey, row.KeyID).
		WhereGt(proposalCreated, now.Add(-time.Minute).UnixMilli()).Count(ctx)
	if err != nil {
		return err
	}
	if recent >= 10 {
		return ErrMCPLimited
	}
	pending, err := activeProposalRows(ctx, key.AccountID, key.SecurityVersion).
		WhereEq(proposalOwner, row.OwnerHash).WhereEq(opStatus, proposalPending).
		WhereGt(opExpiry, now.UnixMilli()).Count(ctx)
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
	rows, err := proposalRows(ctx).Select("id").WhereLe(opPurge, now).OrderBy(opPurge).Limit(100).Get[struct{ ID string }](ctx)
	if err != nil || len(rows) == 0 {
		return err
	}
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	_, err = proposalRows(ctx).WhereIn("id", ids).WhereLe(opPurge, now).Delete(ctx)
	return err
}

// Delay consistent reads until the lock chain has been acquired. A previous
// MySQL snapshot must not outlive a wait for an account or key change.
func (call *mcpCall) lock(ctx context.Context) error {
	if err := rbacsql.LockGeneration(ctx); err != nil {
		return err
	}
	_, err := db.Table(panelstore.Table(ctx, panelstore.AdminAccounts)).WhereEq("id", call.key.AccountID).
		Update(ctx, db.Values{"security_version": db.Raw("security_version")})
	if err != nil {
		return err
	}
	key, err := mcpKeys(ctx).WhereEq("id", call.key.ID).LockForUpdate().First[mcpKey](ctx)
	if db.IsNotFound(err) {
		return resource.ErrNotFound
	}
	if err != nil {
		return err
	}
	if key != call.key {
		return resource.ErrForbidden
	}
	return nil
}

func (call *mcpCall) checkLocked(ctx context.Context) error {
	if _, _, err := call.service.verifyStoredKey(ctx, call.key); err != nil {
		return err
	}
	if err := call.service.panel.directHostPolicy(ctx, call.key.actor()); err != nil {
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

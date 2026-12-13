package flint

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/resource"
)

const (
	sourceKey          = "key"
	sourceRemote       = "remote"
	proposalSourceKind = "source_kind"
	proposalSourceID   = "source_id"
)

type mcpSource struct {
	kind, id, name, clientID string
	account, securityVersion int64
}

func (call *mcpCall) source() mcpSource {
	if call.remote != nil {
		r := call.remote.row
		return mcpSource{sourceRemote, r.ID, r.Name, r.ClientID, r.AccountID, r.SecurityVersion}
	}
	k := call.key
	return mcpSource{sourceKey, k.ID, k.Name, "", k.AccountID, k.SecurityVersion}
}

// Empty source columns identify a legacy key row only. A partial or
// contradictory binding must never be interpreted as a different credential.
func (row mcpProposalRow) belongsTo(src mcpSource) bool {
	if !validKeyID(src.id) {
		return false
	}
	if src.kind == sourceKey && row.KeyID == src.id {
		return row.SourceKind == "" && row.SourceID == "" || row.SourceKind == sourceKey && row.SourceID == src.id
	}
	return src.kind == sourceRemote && row.KeyID == "" && row.SourceKind == sourceRemote && row.SourceID == src.id
}

func proposalSourceMigration() db.Migration {
	return db.Migration{Name: "2026_12_14_020000_add_flint_mcp_proposal_source", Run: func(ctx context.Context) error {
		table := panelstore.Table(ctx, proposalTable)
		for _, column := range []string{proposalSourceKind, proposalSourceID} {
			exists, err := schema.HasColumn(ctx, table, column)
			if err != nil {
				return err
			}
			if !exists {
				if err = schema.Alter(ctx, table, func(b *schema.Blueprint) {
					b.String(column).Length(32).Default("")
				}); err != nil {
					return err
				}
			}
		}
		index := panelstore.Table(ctx, "mcp_source_time_idx")
		if ok, err := schema.HasIndex(ctx, table, index); err != nil || ok {
			return err
		}
		return schema.Alter(ctx, table, func(b *schema.Blueprint) {
			b.Index(proposalSourceKind, proposalSourceID, proposalCreated).Name(index)
		})
	}}
}

// Only build subqueries for installed transports. Filter before counting or
// paginating so retired grants cannot crowd out live proposals.
func (s *mcpService) activeProposalRows(ctx context.Context, accountID, version int64) *db.Query {
	table := panelstore.Table(ctx, proposalTable)
	now := date.Now(ctx).Unix()
	live := func(source, column string) *db.Query {
		name := panelstore.Table(ctx, source)
		return db.Table(name).WhereColumn(name+".id", "=", table+"."+column).
			WhereEq(mcpAccount, accountID).WhereEq(remoteSecurityVersion, version).
			WhereEq(mcpRevoked, 0).WhereGt("expires_at", now)
	}
	local := func(q *db.Query) *db.Query {
		return q.WhereExists(live(mcpTable, proposalKey)).WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereEq(proposalSourceKind, "").WhereEq(proposalSourceID, "").
				OrWhereGroup(func(q *db.Query) *db.Query {
					return q.WhereEq(proposalSourceKind, sourceKey).WhereColumn(proposalSourceID, "=", proposalKey)
				})
		})
	}
	remote := func(q *db.Query) *db.Query {
		return q.WhereEq(proposalSourceKind, sourceRemote).WhereEq(proposalKey, "").
			WhereExists(live(mcpRemoteTable, proposalSourceID))
	}
	q := proposalRows(ctx)
	switch {
	case s.localProposals && s.remoteProposals:
		return q.WhereGroup(func(q *db.Query) *db.Query { return q.WhereGroup(local).OrWhereGroup(remote) })
	case s.localProposals:
		return local(q)
	case s.remoteProposals:
		return remote(q)
	default:
		return q.WhereRaw("1 = 0")
	}
}

func (call *mcpCall) lockSource(ctx context.Context) error {
	if call.remote == nil {
		key, err := mcpKeys(ctx).WhereEq("id", call.key.ID).LockForUpdate().First[mcpKey](ctx)
		if err == nil && key != call.key {
			return resource.ErrForbidden
		}
		return err
	}
	expected := call.remote.row
	row, err := remoteGrants(ctx).WhereEq("id", expected.ID).LockForUpdate().First[mcpRemoteRow](ctx)
	if err != nil {
		return err
	}
	// OpenRemoteMCP itself advances the timestamp after loading this row.
	expected.LastUsedAt = row.LastUsedAt
	if expected != row {
		return resource.ErrForbidden
	}
	return nil
}

func (call *mcpCall) checkSource(ctx context.Context) error {
	s := call.service
	if call.remote == nil {
		_, _, err := s.verifyStoredKey(ctx, call.key)
		return err
	}
	if err := s.remotePermission(ctx); err != nil {
		return err
	}
	_, err := s.remoteProjection(ctx, call.remote.row)
	return err
}

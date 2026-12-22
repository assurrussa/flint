package mcp

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/internal/rbacsql"
	"github.com/assurrussa/flint/resource"
)

const (
	remoteCreated         = "created_at"
	remoteSecurityVersion = "security_version"
	mcpRemoteTable        = "mcp_remote_grants"
	remoteIssued          = "mcp_remote_issued"
	remoteRevoked         = "mcp_remote_revoked"
	remoteClientKey       = "client_key"
	remoteIdentityKey     = "identity_key"
)

type mcpRemoteRow struct {
	ID, ClientID, Name, ClientKey, IdentityKey, GrantJSON                   string
	AccountID, SecurityVersion, CreatedAt, ExpiresAt, RevokedAt, LastUsedAt int64
	VerifiedMFA                                                             bool
}

func mcpRemoteMigration() db.Migration {
	return db.Migration{Name: "2026_12_14_010000_create_flint_mcp_remote_grants", Run: func(ctx context.Context) error {
		table := panelstore.Table(ctx, mcpRemoteTable)
		if exists, err := schema.HasTable(ctx, table); err != nil {
			return err
		} else if !exists {
			if err = schema.Create(ctx, table, func(t *schema.Blueprint) {
				t.String("id").Length(32).Primary()
				t.String("client_id").Length(512)
				t.String(mcpNameColumn).Length(80)
				t.String(remoteClientKey).Length(64)
				t.String(remoteIdentityKey).Length(64)
				t.BigInteger(mcpAccount)
				t.BigInteger(remoteSecurityVersion)
				t.Boolean("verified_mfa")
				t.LongText("grant_json")
				t.BigInteger(remoteCreated)
				t.BigInteger("expires_at")
				t.BigInteger("last_used_at").Default(0)
				t.BigInteger(mcpRevoked).Default(0)
			}); err != nil {
				return err
			}
		}
		for name, cols := range map[string][]string{
			"mcp_remote_owner_idx":   {mcpAccount, remoteCreated},
			"mcp_remote_binding_idx": {remoteIdentityKey, mcpRevoked},
			"mcp_remote_client_idx":  {mcpAccount, remoteClientKey, mcpRevoked},
		} {
			index := panelstore.Table(ctx, name)
			if exists, err := schema.HasIndex(ctx, table, index); err != nil {
				return err
			} else if exists {
				continue
			}
			if err := schema.Alter(ctx, table, func(t *schema.Blueprint) { t.Index(cols...).Name(index) }); err != nil {
				return err
			}
		}
		return nil
	}}
}

func remoteGrants(ctx context.Context) *db.Query {
	return db.Table(panelstore.Table(ctx, mcpRemoteTable)).On(db.From(ctx).Writer())
}

func (s *Service) remoteProjection(ctx context.Context, row mcpRemoteRow) (mcpGrant, error) {
	var grant mcpGrant
	if row.ExpiresAt <= date.Now(ctx).Unix() || row.RevokedAt != 0 {
		return grant, resource.ErrForbidden
	}
	if err := s.checkMCPAccount(ctx, row.AccountID, row.SecurityVersion, row.VerifiedMFA); err != nil {
		// A new OAuth token cannot repair a stale local grant.
		if errors.Is(err, auth.ErrUnauthenticated) {
			return grant, resource.ErrForbidden
		}
		return grant, err
	}
	client, err := s.remote.client(row.ClientID)
	if err != nil {
		return grant, err
	}
	if json.Unmarshal([]byte(row.GrantJSON), &grant) != nil {
		return grant, rbac.ErrUnavailable
	}
	grant.Resources = slices.DeleteFunc(grant.Resources, func(spec Resource) bool {
		return !slices.Contains(client.Read, spec.Key)
	})
	for i, spec := range grant.Resources {
		grant.Resources[i] = client.restrict(spec)
	}
	if len(grant.Resources) == 0 {
		return grant, resource.ErrForbidden
	}
	return grant, nil
}

func (row mcpRemoteRow) checkCurrent(ctx context.Context, generation uint64) error {
	query := "SELECT EXISTS (SELECT 1 FROM " + panelstore.Table(ctx, mcpRemoteTable) + " r JOIN " +
		panelstore.Table(ctx, panelstore.AdminAccounts) + " a ON a.id = r.account_id JOIN " +
		panelstore.Table(ctx, panelstore.AccessGeneration) + " g ON g.singleton_id = 1 " +
		"WHERE r.id = ? AND r.account_id = ? AND r.revoked_at = 0 AND r.expires_at > ? " +
		"AND a.deleted_at IS NULL AND a.security_version = ? AND g.generation = ?)"
	ok, err := db.SelectOne[bool](db.Writer(ctx), query, row.ID, row.AccountID,
		date.Now(ctx).Unix(), row.SecurityVersion, generation)
	if err != nil {
		return err
	}
	if !ok || row.ExpiresAt <= date.Now(ctx).Unix() {
		return resource.ErrForbidden
	}
	return nil
}

type mcpRemoteForm struct {
	writeSelections
	Summary       []string        `json:"summary"`
	Days          json.RawMessage `json:"days"`
	ProposeCreate []string        `json:"proposeCreate"`
	ProposeUpdate []string        `json:"proposeUpdate"`
	ClientID      string          `json:"clientId"`
	Revision      string          `json:"revision"`
	Resources     []string        `json:"resources"`
	Current       string          `json:"current"`
	Code          string          `json:"code"`
}

// Build the grant from the same authorized options as the form. Recheck
// inside the issuance transaction before retiring any previous grant.
func (s *Service) remoteSelection(ctx context.Context, a adminauth.Account, client RemoteClient,
	form mcpRemoteForm,
) (mcpGrant, string, error) {
	var grant mcpGrant
	actor := mcpActor(a.ID)
	partition, err := s.partition(ctx, actor)
	if err != nil {
		return grant, "", err
	}
	binding, err := s.remote.binding(ctx, actor, client.ID)
	if err != nil {
		return grant, "", err
	}
	view, err := s.remoteOption(ctx, a, client, binding, partition)
	if err != nil {
		return grant, "", err
	}
	if !hmac.Equal([]byte(view.Revision), []byte(form.Revision)) {
		return grant, "", rbac.ErrConflict
	}
	grant.Partition = partition
	for _, option := range view.Resources {
		if !slices.Contains(form.Resources, option.Key) {
			continue
		}
		if slices.Contains(form.ProposeCreate, option.Key) && len(option.ProposeCreate) == 0 ||
			slices.Contains(form.ProposeUpdate, option.Key) && len(option.ProposeUpdate) == 0 {
			return grant, "", resource.ErrForbidden
		}
		spec := option.Resource
		clearWriteSpec(&spec)
		spec.Summary = nil
		spec.ProposeCreate, spec.ProposeUpdate = nil, nil
		grant.Resources = append(grant.Resources, spec)
	}
	if len(grant.Resources) == 0 || len(grant.Resources) != len(form.Resources) {
		return grant, "", resource.ErrInvalidQuery
	}
	if err = s.grantSummaries(ctx, &grant, form.Summary, &client); err != nil {
		return grant, "", err
	}
	err = s.grantProposals(ctx, &grant, mcpIssueForm{
		Resources: form.Resources, ProposeCreate: form.ProposeCreate, ProposeUpdate: form.ProposeUpdate,
	})
	if err == nil {
		err = s.grantWrites(ctx, &grant, form.writeSelections, &client)
	}
	return grant, binding, err
}

func (s *Service) issueRemote(ctx context.Context, account adminauth.Account, generation uint64,
	form mcpRemoteForm,
) (mcpRemoteRow, string, error) {
	var row mcpRemoteRow
	lifetime, err := s.lifetimePolicy.lifetime(form.Days)
	if err != nil {
		return row, "", err
	}
	client, err := s.remote.client(form.ClientID)
	if err != nil {
		return row, "", err
	}
	for _, key := range form.Resources {
		if !slices.Contains(client.Read, key) {
			return row, "", resource.ErrForbidden
		}
	}
	if _, _, err = s.remoteSelection(ctx, account, client, form); err != nil {
		return row, "", err
	}
	var id [16]byte
	_, _ = rand.Read(id[:])
	row = mcpRemoteRow{
		ID: hex.EncodeToString(id[:]), Name: client.Name, ClientID: client.ID, ClientKey: s.remote.clientKey(client.ID),
		AccountID: account.ID, SecurityVersion: account.SecurityVersion,
	}
	var replaced string
	ctx = adminauth.WithOperation(ctx)
	apply := func(tx context.Context) error {
		ok, e := db.Table(panelstore.Table(tx, panelstore.AccessGeneration)).On(db.From(tx).Writer()).
			WhereEq("singleton_id", 1).WhereEq("generation", generation).Exists(tx)
		if e != nil {
			return e
		}
		if !ok {
			return rbac.ErrConflict
		}
		fresh, binding, e := s.remoteSelection(tx, account, client, form)
		if e != nil {
			return e
		}
		row.IdentityKey = binding
		replaced, e = row.replace(tx, fresh, s.security, lifetime)
		return e
	}
	err = adminauth.WithFreshAccount(ctx, account, s.security, form.Current, form.Code, rbacsql.LockGeneration, apply)
	if err == nil {
		adminauth.LogSecurity(ctx, remoteIssued, "accepted", slog.String("grant", row.ID))
	}
	return row, replaced, err
}

// WithFreshAccount serializes issuance under the Access generation and account
// locks. Keep the original partition pinned even after revocation or expiry.
func (row *mcpRemoteRow) replace(ctx context.Context, grant mcpGrant, security adminauth.Settings,
	lifetime time.Duration,
) (string, error) {
	previous, err := remoteGrants(ctx).WhereEq(mcpAccount, row.AccountID).WhereEq(remoteClientKey, row.ClientKey).
		OrderBy(mcpRevoked).OrderByDesc(remoteCreated).LockForUpdate().First[mcpRemoteRow](ctx)
	if err != nil && !db.IsNotFound(err) {
		return "", err
	}
	var replaced string
	if previous.ID != "" {
		var old mcpGrant
		if json.Unmarshal([]byte(previous.GrantJSON), &old) != nil || old.Partition != grant.Partition {
			return "", resource.ErrForbidden
		}
		if previous.RevokedAt == 0 {
			if err = retireRemote(ctx, row.AccountID, previous.ID); err != nil {
				return "", err
			}
			replaced = previous.ID
		}
	}
	duplicate, err := remoteGrants(ctx).WhereEq(remoteIdentityKey, row.IdentityKey).WhereNe(mcpAccount, row.AccountID).Exists(ctx)
	if err != nil {
		return "", err
	}
	if duplicate {
		return "", resource.ErrForbidden
	}
	row.VerifiedMFA, err = adminauth.RequiresSessionMFA(ctx, security, row.AccountID)
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(grant)
	if err != nil {
		return "", err
	}
	now := date.Now(ctx)
	row.GrantJSON, row.CreatedAt, row.ExpiresAt = string(data), now.Unix(), now.Add(lifetime).Unix()
	err = remoteGrants(ctx).Insert(ctx, db.Values{
		"id": row.ID, "client_id": row.ClientID, mcpNameColumn: row.Name,
		remoteClientKey: row.ClientKey, remoteIdentityKey: row.IdentityKey,
		mcpAccount: row.AccountID, remoteSecurityVersion: row.SecurityVersion, "verified_mfa": row.VerifiedMFA,
		"grant_json": row.GrantJSON, remoteCreated: row.CreatedAt, "expires_at": row.ExpiresAt,
	})
	if err != nil {
		return "", err
	}
	return replaced, adminauth.Audit(ctx, row.AccountID, remoteIssued, "accepted")
}

func retireRemote(ctx context.Context, accountID int64, id string) error {
	if !validKeyID(id) {
		return resource.ErrNotFound
	}
	n, err := remoteGrants(ctx).WhereEq(mcpAccount, accountID).WhereEq("id", id).WhereEq(mcpRevoked, 0).
		Update(ctx, db.Values{mcpRevoked: date.Now(ctx).Unix()})
	if err != nil {
		return err
	}
	if n != 1 {
		return resource.ErrNotFound
	}
	return adminauth.Audit(ctx, accountID, remoteRevoked, "accepted")
}

package mcp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/internal/rbacsql"
	"github.com/assurrussa/flint/resource"
)

const (
	mcpDigestColumn = "digest"
	mcpNameColumn   = "name"
	mcpTable        = "mcp_keys"
	mcpPrefix       = "flint_mcp_"

	mcpAccount = "account_id"
	mcpRevoked = "revoked_at"
)

type mcpKey struct {
	ID, Name, Digest, GrantJSON                                 string
	AccountID, SecurityVersion, CreatedAt, ExpiresAt, RevokedAt int64
	VerifiedMFA                                                 bool
}

type mcpGrant struct {
	Partition       string            `json:"partition,omitempty"`
	Resources       []Resource        `json:"resources"`
	CreateContracts map[string]string `json:"createContracts,omitempty"`
}

type mcpCredential struct{ id, digest string }

func mcpMigration() db.Migration {
	return db.Migration{Name: "2026_12_13_210000_create_flint_mcp_keys", Run: func(ctx context.Context) error {
		table := panelstore.Table(ctx, mcpTable)
		if exists, err := schema.HasTable(ctx, table); err != nil {
			return err
		} else if !exists {
			if err = schema.Create(ctx, table, func(t *schema.Blueprint) {
				t.String("id").Length(32).Primary()
				t.BigInteger(mcpAccount)
				t.String(mcpNameColumn).Length(80)
				t.String(mcpDigestColumn).Length(64)
				t.BigInteger("security_version")
				t.Boolean("verified_mfa")
				t.LongText("grant_json")
				t.BigInteger("created_at")
				t.BigInteger("expires_at")
				t.BigInteger(mcpRevoked).Default(0)
			}); err != nil {
				return err
			}
		}
		index := panelstore.Table(ctx, "mcp_owner_idx")
		if exists, err := schema.HasIndex(ctx, table, index); err != nil || exists {
			return err
		}
		return schema.Alter(ctx, table, func(t *schema.Blueprint) {
			t.Index(mcpAccount, "created_at").Name(index)
		})
	}}
}

func mcpKeys(ctx context.Context) *db.Query {
	return db.Table(panelstore.Table(ctx, mcpTable)).On(db.From(ctx).Writer())
}

func (key mcpKey) actor() panel.Principal {
	return mcpActor(key.AccountID)
}

func mcpActor(id int64) panel.Principal {
	return panel.Principal{Namespace: panel.AdminNamespace, Subject: strconv.FormatInt(id, 10)}
}

func mcpDigest(token string) string {
	digest := sha256.Sum256([]byte("flint/mcp/key/v1\x00" + token))
	return hex.EncodeToString(digest[:])
}

func validKeyID(id string) bool {
	if len(id) != 32 || strings.ToLower(id) != id {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func parseMCPCredential(token string) (mcpCredential, error) {
	raw, ok := strings.CutPrefix(token, mcpPrefix)
	if !ok || len(raw) != 32+1+43 {
		return mcpCredential{}, auth.ErrUnauthenticated
	}
	id, secret, _ := strings.Cut(raw, ".")
	b, err := base64.RawURLEncoding.Strict().DecodeString(secret)
	if err != nil || len(b) != 32 || !validKeyID(id) {
		return mcpCredential{}, auth.ErrUnauthenticated
	}
	return mcpCredential{id, mcpDigest(token)}, nil
}

func (s *Service) validateKey(ctx context.Context, credential mcpCredential) (mcpKey, mcpGrant, error) {
	var grant mcpGrant
	key, err := mcpKeys(ctx).WhereEq("id", credential.id).First[mcpKey](ctx)
	if err != nil && !db.IsNotFound(err) {
		return key, grant, rbac.ErrUnavailable
	}
	if key.ID != credential.id || subtle.ConstantTimeCompare([]byte(key.Digest), []byte(credential.digest)) != 1 ||
		key.RevokedAt != 0 || key.ExpiresAt <= date.Now(ctx).Unix() {
		return key, grant, auth.ErrUnauthenticated
	}
	return s.verifyStoredKey(ctx, key)
}

func (s *Service) verifyStoredKey(ctx context.Context, key mcpKey) (mcpKey, mcpGrant, error) {
	var grant mcpGrant
	if key.RevokedAt != 0 || key.ExpiresAt <= date.Now(ctx).Unix() {
		return key, grant, auth.ErrUnauthenticated
	}
	if err := s.checkMCPAccount(ctx, key.AccountID, key.SecurityVersion, key.VerifiedMFA); err != nil {
		return key, grant, err
	}
	if err := json.Unmarshal([]byte(key.GrantJSON), &grant); err != nil || len(grant.Resources) == 0 {
		return key, grant, rbac.ErrUnavailable
	}
	if s.remote != nil {
		grant.limitLocal(s.remote.StdioReadOnly)
		if len(grant.Resources) == 0 {
			return key, grant, resource.ErrForbidden
		}
	}
	return key, grant, nil
}

func (grant *mcpGrant) limitLocal(readOnly []string) {
	if readOnly == nil {
		return
	}
	grant.Resources = slices.DeleteFunc(grant.Resources, func(spec Resource) bool {
		return !slices.Contains(readOnly, spec.Key)
	})
	for i := range grant.Resources {
		clearWriteSpec(&grant.Resources[i])
		grant.Resources[i].ProposeCreate, grant.Resources[i].ProposeUpdate = nil, nil
	}
}

func (s *Service) partition(ctx context.Context, actor panel.Principal) (string, error) {
	if s.scope == nil {
		return "", nil
	}
	value, err := s.scope.Current(ctx, actor)
	if err != nil {
		return "", err
	}
	if value == "" || !utf8.ValidString(value) {
		return "", resource.ErrForbidden
	}
	return value, nil
}

func (s *Service) checkPartition(ctx context.Context, actor panel.Principal, expected string) error {
	actual, err := s.partition(ctx, actor)
	if err != nil {
		return err
	}
	if actual != expected {
		return resource.ErrForbidden
	}
	return nil
}

// This is the final authorization observation before releasing a buffered
// response. Never use an old transaction or wait for a replica to catch up.
func (key mcpKey) checkCurrent(ctx context.Context, generation uint64) error {
	query := "SELECT EXISTS (SELECT 1 FROM " + panelstore.Table(ctx, mcpTable) + " k JOIN " +
		panelstore.Table(ctx, panelstore.AdminAccounts) + " a ON a.id = k.account_id JOIN " +
		panelstore.Table(ctx, panelstore.AccessGeneration) + " g ON g.singleton_id = 1 " +
		"WHERE k.id = ? AND k.account_id = ? AND k.revoked_at = 0 AND k.expires_at > ? " +
		"AND a.deleted_at IS NULL AND a.security_version = ? AND g.generation = ?)"
	ok, err := db.SelectOne[bool](db.Writer(ctx), query,
		key.ID, key.AccountID, date.Now(ctx).Unix(), key.SecurityVersion, generation)
	if err != nil {
		return err
	}
	if !ok || key.ExpiresAt <= date.Now(ctx).Unix() {
		return resource.ErrForbidden
	}
	return ctx.Err()
}

func (s *Service) selectGrant(ctx context.Context, account adminauth.Account, form mcpIssueForm) (mcpGrant, error) {
	var grant mcpGrant
	selected := form.Resources
	if len(selected) == 0 || len(selected) > len(s.localSpecs) {
		return grant, resource.ErrInvalidQuery
	}
	for _, spec := range s.localSpecs {
		if !slices.Contains(selected, spec.Key) {
			continue
		}
		if err := s.plans[spec.Key].Authorize(ctx); err != nil {
			return grant, err
		}
		scoped, ok, err := s.scopedSpec(ctx, spec)
		if err != nil {
			return grant, err
		}
		if !ok {
			return grant, resource.ErrForbidden
		}
		clearWriteSpec(&scoped)
		scoped.Summary = nil
		scoped.ProposeCreate, scoped.ProposeUpdate = nil, nil
		grant.Resources = append(grant.Resources, scoped)
	}
	if len(grant.Resources) != len(selected) {
		return grant, resource.ErrInvalidQuery
	}
	if !s.localProposals && len(form.ProposeCreate)+len(form.ProposeUpdate) != 0 {
		return grant, resource.ErrForbidden
	}
	if err := s.grantSummaries(ctx, &grant, form.Summary, nil); err != nil {
		return grant, err
	}
	if err := s.grantProposals(ctx, &grant, form); err != nil {
		return grant, err
	}
	if err := s.grantWrites(ctx, &grant, form.writeSelections, nil); err != nil {
		return grant, err
	}
	var err error
	grant.Partition, err = s.partition(ctx, (mcpKey{AccountID: account.ID}).actor())
	return grant, err
}

type mcpIssueForm struct {
	writeSelections
	Summary       []string        `json:"summary"`
	Days          json.RawMessage `json:"days"`
	ProposeCreate []string        `json:"proposeCreate"`
	ProposeUpdate []string        `json:"proposeUpdate"`
	Name          string          `json:"name"`
	Resources     []string        `json:"resources"`
	Current       string          `json:"current"`
	Code          string          `json:"code"`
}

func (s *Service) issue(ctx context.Context, account adminauth.Account, generation uint64,
	form mcpIssueForm,
) (mcpKey, string, error) {
	lifetime, err := s.lifetimePolicy.lifetime(form.Days)
	if err != nil {
		return mcpKey{}, "", err
	}
	form.Name = strings.TrimSpace(form.Name)
	if form.Name == "" || !utf8.ValidString(form.Name) || utf8.RuneCountInString(form.Name) > 80 {
		return mcpKey{}, "", resource.ErrInvalidQuery
	}
	grant, err := s.selectGrant(ctx, account, form)
	if err != nil {
		return mcpKey{}, "", err
	}
	encoded, err := json.Marshal(grant)
	if err != nil {
		return mcpKey{}, "", err
	}
	var id [16]byte
	var secret [32]byte
	_, _ = rand.Read(id[:])
	_, _ = rand.Read(secret[:])
	key := mcpKey{
		ID: hex.EncodeToString(id[:]), Name: form.Name, AccountID: account.ID, SecurityVersion: account.SecurityVersion,
		GrantJSON: string(encoded),
	}
	token := mcpPrefix + key.ID + "." + base64.RawURLEncoding.EncodeToString(secret[:])
	key.Digest = mcpDigest(token)
	// Lock the catalogue before the account, but defer the first consistent
	// read until both locks are held. Otherwise MySQL's REPEATABLE READ can
	// retain stale credentials across a wait for a concurrent account change.
	apply := func(tx context.Context) error {
		ok, err := db.Table(panelstore.Table(tx, panelstore.AccessGeneration)).On(db.From(tx).Writer()).
			WhereEq("singleton_id", 1).WhereEq("generation", generation).Exists(tx)
		if err != nil {
			return err
		}
		if !ok {
			return rbac.ErrConflict
		}
		if len(form.Summary)+len(form.ProposeCreate)+len(form.ProposeUpdate) > 0 {
			current, err := s.selectGrant(tx, account, form)
			if err != nil {
				return err
			}
			if current.Partition != grant.Partition {
				return rbac.ErrConflict
			}
		}
		return key.insert(tx, s.security, lifetime)
	}
	ctx = adminauth.WithOperation(ctx)
	err = adminauth.WithFreshAccount(ctx, account, s.security, form.Current, form.Code, rbacsql.LockGeneration, apply)
	if err != nil {
		return mcpKey{}, "", err
	}
	adminauth.LogSecurity(ctx, "mcp_key_issued", "accepted")
	return key, token, nil
}

func (key *mcpKey) insert(ctx context.Context, security adminauth.Settings, lifetime time.Duration) error {
	mfa, err := adminauth.RequiresSessionMFA(ctx, security, key.AccountID)
	if err != nil {
		return err
	}
	now := date.Now(ctx)
	key.VerifiedMFA, key.CreatedAt, key.ExpiresAt = mfa, now.Unix(), now.Add(lifetime).Unix()
	err = mcpKeys(ctx).Insert(ctx, db.Values{
		"id": key.ID, mcpNameColumn: key.Name, mcpDigestColumn: key.Digest, mcpAccount: key.AccountID,
		remoteSecurityVersion: key.SecurityVersion,
		"verified_mfa":        key.VerifiedMFA, "grant_json": key.GrantJSON, "created_at": key.CreatedAt, "expires_at": key.ExpiresAt,
	})
	if err != nil {
		return err
	}
	return adminauth.Audit(ctx, key.AccountID, "mcp_key_issued", "accepted")
}

func revokeMCPKey(ctx context.Context, accountID int64, id string) error {
	if !validKeyID(id) {
		return resource.ErrNotFound
	}
	ctx = adminauth.WithOperation(ctx)
	err := db.Transaction(ctx, func(tx context.Context) error {
		n, err := mcpKeys(tx).WhereEq(mcpAccount, accountID).WhereEq("id", id).WhereEq(mcpRevoked, 0).
			Update(tx, db.Values{mcpRevoked: date.Now(tx).Unix()})
		if err != nil {
			return err
		}
		if n != 1 {
			return resource.ErrNotFound
		}
		return adminauth.Audit(tx, accountID, "mcp_key_revoked", "accepted")
	})
	if err == nil {
		adminauth.LogSecurity(ctx, "mcp_key_revoked", "accepted")
	}
	return err
}

func (s *Service) checkMCPAccount(ctx context.Context, id, version int64, verified bool) error {
	account, err := adminauth.Find(ctx, id)
	if err != nil && !db.IsNotFound(err) {
		return rbac.ErrUnavailable
	}
	if err != nil || account.SecurityVersion != version || account.NeedsEmail(s.security) {
		return auth.ErrUnauthenticated
	}
	if !verified {
		required, err := adminauth.RequiresSessionMFA(ctx, s.security, account.ID)
		if err != nil {
			return rbac.ErrUnavailable
		}
		if required {
			return auth.ErrUnauthenticated
		}
	}
	return nil
}

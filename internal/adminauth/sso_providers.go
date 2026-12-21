package adminauth

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	DefaultSSOProvider = "default"
	ssoLinks           = "admin_sso_links"
	ssoKeys            = "admin_sso_keys"
	ssoKeyField        = "provider_key"
	identityKeyField   = "identity_key"
)

// SSOMigrations keeps the original ledger entries and upgrades existing links
// only when the host explicitly retains the original provider.
func SSOMigrations(legacy bool) []db.Migration {
	return []db.Migration{
		SSOLinkMigration(), SSOLinkIndexMigration(),
		{Name: "2026_12_20_005900_flint_admin_sso_tables", Run: createSSOProviderTables},
		{Name: "2026_12_20_010000_flint_admin_sso_providers", Run: func(ctx context.Context) error {
			return migrateSSOProviders(ctx, legacy)
		}},
	}
}

// MySQL commits DDL implicitly. Keep table creation in a separate ledger
// entry so the next migration starts a fresh transaction for the whole copy.
func createSSOProviderTables(ctx context.Context) error {
	links := panelstore.Table(ctx, ssoLinks)
	if err := securityTable("", ssoKeys, func(t *schema.Blueprint) {
		t.String(ssoKeyField).Length(48).Primary()
		t.String("epoch").Length(64)
	}).Run(ctx); err != nil {
		return err
	}
	if err := securityTable("", ssoLinks, func(t *schema.Blueprint) {
		t.String(identityKeyField).Length(64).Primary()
		t.BigInteger(accountIDField)
		t.String(ssoKeyField).Length(48)
		t.Text(issuerField)
		t.Text("subject")
	}).Run(ctx); err != nil {
		return err
	}
	index := panelstore.Table(ctx, "sso_pair_uq")
	if ok, err := schema.HasUnique(ctx, links, index); err != nil || ok {
		return err
	}
	return schema.Alter(ctx, links, func(t *schema.Blueprint) {
		t.Unique(accountIDField, ssoKeyField).Name(index)
	})
}

func migrateSSOProviders(ctx context.Context, legacy bool) error {
	old := panelstore.Table(ctx, AdminSSOLinks)
	if exists, err := schema.HasTable(ctx, old); err != nil || !exists {
		return err
	}
	if !legacy {
		populated, err := securityTableQuery(ctx, AdminSSOLinks).Exists(ctx)
		if err != nil {
			return err
		}
		if populated {
			return errors.New("flint: existing SSO links require the original provider under key default before migration")
		}
	}
	if err := copySSOLinks(ctx); err != nil {
		return err
	}
	// After a crash MySQL can leave the copy committed and the old table
	// present. A retry compares all existing rows before retiring the source.
	return schema.Drop(ctx, old)
}

func copySSOLinks(ctx context.Context) error {
	type legacyLink struct {
		AccountID                    int64
		IdentityKey, Issuer, Subject string
	}
	var last int64
	for {
		q := securityTableQuery(ctx, AdminSSOLinks)
		if last != 0 {
			q = q.Where(accountIDField, ">", last)
		}
		rows, err := q.OrderBy(accountIDField).Limit(256).Get[legacyLink](ctx)
		if err != nil || len(rows) == 0 {
			return err
		}
		for _, row := range rows {
			if row.AccountID <= 0 || row.Issuer == "" || row.Subject == "" || row.IdentityKey != subjectKey(row.Issuer, row.Subject) {
				return errors.New("flint: invalid legacy SSO identity, restore or repair the original link before retrying")
			}
			want := SSOLink{AccountID: row.AccountID, ProviderKey: DefaultSSOProvider, Issuer: row.Issuer, Subject: row.Subject}
			if _, err := securityTableQuery(ctx, ssoLinks).InsertOrIgnore(ctx, want.values()); err != nil {
				return err
			}
			got, err := FindSSOLink(ctx, row.Issuer, row.Subject)
			if err != nil {
				return err
			}
			if got != want {
				return fmt.Errorf("flint: SSO identity mismatch for account %d", row.AccountID)
			}
			last = row.AccountID
		}
	}
}

func (l SSOLink) values() db.Values {
	return db.Values{
		accountIDField: l.AccountID, ssoKeyField: l.ProviderKey, identityKeyField: subjectKey(l.Issuer, l.Subject),
		issuerField: l.Issuer, "subject": l.Subject,
	}
}

// RetireSSOProviders invalidates pending callbacks and sessions at startup.
// The links themselves survive, so re-enabling a provider requires a new login.
func RetireSSOProviders(ctx context.Context, active []string) error {
	if len(active) == 0 {
		if exists, err := schema.HasTable(ctx, panelstore.Table(ctx, ssoKeys)); err != nil || !exists {
			return err
		}
	}
	q := securityTableQuery(ctx, ssoKeys)
	if len(active) > 0 {
		q = q.WhereNotIn(ssoKeyField, active)
	} else {
		q = q.WhereNotNull(ssoKeyField)
	}
	_, err := q.Delete(ctx)
	return err
}

func SSOEpoch(ctx context.Context, key string) (string, error) {
	q := securityTableQuery(ctx, ssoKeys)
	if _, err := q.InsertOrIgnore(ctx, db.Values{ssoKeyField: key, "epoch": rand.Text()}); err != nil {
		return "", err
	}
	return securityTableQuery(ctx, ssoKeys).WhereEq(ssoKeyField, key).Select("epoch").First[string](ctx)
}

func ActiveSSOEpoch(ctx context.Context, key, epoch string) (bool, error) {
	if key == "" || epoch == "" {
		return false, nil
	}
	return securityTableQuery(ctx, ssoKeys).WhereEq(ssoKeyField, key).WhereEq("epoch", epoch).Exists(ctx)
}

type socialExchange struct {
	provider, epoch string
}

// GuardSocialExchange binds the link or session rotation transaction to the
// exact session and provider that started the exchange. Neither lock is held
// during a network request to the provider.
func GuardSocialExchange(ctx context.Context, provider, epoch string) bool {
	loaded, _ := ctx.Value(loadedSessionKey{}).(*loadedSession)
	if loaded == nil || loaded.id == "" || provider == "" || epoch == "" {
		return false
	}
	loaded.social = &socialExchange{provider, epoch}
	return true
}

func (s socialExchange) lockProvider(ctx context.Context) error {
	epoch, err := securityTableQuery(ctx, ssoKeys).WhereEq(ssoKeyField, s.provider).
		Select("epoch").LockForUpdate().First[string](ctx)
	if db.IsNotFound(err) || err == nil && epoch != s.epoch {
		return ErrInvalid
	}
	return err
}

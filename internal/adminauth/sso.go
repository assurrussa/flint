package adminauth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panelstore"
)

const AdminSSOLinks = "admin_sso_link"

type SSOLink struct {
	AccountID                    int64
	ProviderKey, Issuer, Subject string
}

func SSOLinkMigration() db.Migration {
	create := securityTable("010008", AdminSSOLinks, func(t *schema.Blueprint) {
		t.BigInteger(accountIDField).Primary()
		t.String("identity_key").Length(64)
		t.Text(issuerField)
		t.Text("subject")
	})
	return db.Migration{Name: create.Name, Run: func(ctx context.Context) error {
		if err := create.Run(ctx); err != nil {
			return err
		}
		return ensureSSOLinkIdentityIndex(ctx)
	}}
}

func SSOLinkIndexMigration() db.Migration {
	return db.Migration{Name: "2026_12_06_010000_flint_admin_sso_identity_index", Run: ensureSSOLinkIdentityIndex}
}

func ensureSSOLinkIdentityIndex(ctx context.Context) error {
	table := panelstore.Table(ctx, AdminSSOLinks)
	exists, err := hasFullSSOIdentityIndex(ctx, table)
	if err != nil {
		return fmt.Errorf("inspect Flint SSO identity indexes on %s: %w", table, err)
	}
	if exists {
		return nil
	}
	name := panelstore.Table(ctx, "admin_sso_key_uq")
	if err := schema.Alter(ctx, table, func(t *schema.Blueprint) {
		t.Unique("identity_key").Name(name)
	}); err != nil {
		return fmt.Errorf("ensure unique Flint SSO identity index on %s: %w", table, err)
	}
	return nil
}

// The generic index metadata omits partial predicates and can omit expression
// key parts. An SSO identity needs a valid unique key over the whole column.
func hasFullSSOIdentityIndex(ctx context.Context, table string) (bool, error) {
	dialect := db.From(ctx).Dialect()
	switch dialect {
	case db.Postgres:
		return db.SelectOne[bool](ctx, `select exists (
			select 1 from pg_catalog.pg_index i
			join pg_catalog.pg_attribute a on a.attrelid = i.indrelid and a.attnum = i.indkey[0]
			where i.indrelid = pg_catalog.to_regclass(?) and a.attname = 'identity_key'
			  and i.indisunique and i.indisvalid and i.indisready and i.indislive
			  and i.indnkeyatts = 1 and i.indpred is null
		)`, table)
	case db.MySQL, db.MariaDB:
		return db.SelectOne[bool](ctx, `select exists (
			select 1 from information_schema.statistics
			where table_schema = database() and table_name = ?
			group by index_name
			having count(*) = 1 and max(non_unique) = 0
			  and max(column_name) = 'identity_key' and count(sub_part) = 0
		)`, table)
	case db.SQLite:
		return db.SelectOne[bool](ctx, `select exists (
			select 1 from pragma_index_list(?) i
			where i."unique" = 1 and i.partial = 0
			  and (select count(*) = 1 and max(name) = 'identity_key' from pragma_index_info(i.name))
		)`, table)
	default:
		return false, fmt.Errorf("unsupported database dialect %s", dialect)
	}
}

func FindSSOLink(ctx context.Context, issuer, subject string) (SSOLink, error) {
	link, err := securityTableQuery(ctx, ssoLinks).WhereEq(identityKeyField, subjectKey(issuer, subject)).First[SSOLink](ctx)
	if err == nil && (link.Issuer != issuer || link.Subject != subject) {
		return SSOLink{}, ErrInvalid
	}
	return link, err
}

func LinkedSSO(ctx context.Context, id int64) ([]string, error) {
	return securityTableQuery(ctx, ssoLinks).WhereEq(accountIDField, id).Select(ssoKeyField).Get[string](ctx)
}

func subjectKey(issuer, subject string) string {
	h := sha256.Sum256([]byte(strconv.Itoa(len(issuer)) + ":" + issuer + subject))
	return hex.EncodeToString(h[:])
}

func AuthorizeLink(ctx context.Context, s Settings, a Account, password, code string) error {
	return accountSecurityUpdate(ctx, a, func(tx context.Context) error {
		return RequireFresh(tx, a, password, code, ReauthID(a), s)
	})
}

func LinkSSO(
	ctx context.Context, s Settings, a Account, intent, provider, issuer, subject string, check func(context.Context) error,
) error {
	ctx = WithOperation(ctx)
	return db.Transaction(ctx, func(tx context.Context) error {
		if err := lockAccount(tx, a); err != nil {
			return err
		}
		if err := check(tx); err != nil {
			return err
		}
		if err := securityTableQuery(tx, AdminSpent).Insert(tx, db.Values{
			digestField: tokenDigest("link:" + intent), accountIDField: a.ID,
		}); err != nil {
			return err
		}
		link := SSOLink{AccountID: a.ID, ProviderKey: provider, Issuer: issuer, Subject: subject}
		if provider == "" || issuer == "" || subject == "" {
			return ErrInvalid
		}
		if err := securityTableQuery(tx, ssoLinks).Insert(tx, link.values()); err != nil {
			if db.IsUniqueViolation(err) {
				return ErrInvalid
			}
			return err
		}
		return changed(tx, s, a, "sso_linked")
	})
}

func UnlinkSSO(ctx context.Context, s Settings, a Account, provider, password, code string) error {
	ctx = WithOperation(ctx)
	return accountSecurityUpdate(ctx, a, func(tx context.Context) error {
		if err := RequireFresh(tx, a, password, code, ReauthID(a), s); err != nil {
			return err
		}
		n, err := securityTableQuery(tx, ssoLinks).WhereEq(accountIDField, a.ID).WhereEq(ssoKeyField, provider).Delete(tx)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrInvalid
		}
		if err := bumpVersion(tx, a, db.Values{}); err != nil {
			return err
		}
		return changed(tx, s, a, "sso_unlinked")
	})
}

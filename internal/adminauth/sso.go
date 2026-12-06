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
	AccountID       int64
	Issuer, Subject string
}

func SSOLinkMigration() db.Migration {
	create := securityTable("010008", AdminSSOLinks, func(t *schema.Blueprint) {
		t.BigInteger(accountIDField).Primary()
		t.String("identity_key").Length(64)
		t.Text("issuer")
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
	indexed, err := hasFullSSOLinkIdentityIndex(ctx, table)
	if err != nil {
		return err
	}
	if indexed {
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

// The generic schema index metadata omits predicates, validity and expression
// keys. Inspect the full uniqueness key before preserving an existing index.
func hasFullSSOLinkIdentityIndex(ctx context.Context, table string) (bool, error) {
	conn := db.From(ctx).Writer()
	const identityColumn = "identity_key"
	switch conn.Dialect() {
	case db.Postgres:
		return conn.SelectOne[bool](ctx, `select exists (select 1 from pg_index i
			join pg_attribute a on a.attrelid = i.indrelid and a.attnum = i.indkey[0]
			where i.indrelid = to_regclass(?) and i.indisunique and i.indisvalid
			and i.indisready and i.indislive and i.indpred is null and i.indnkeyatts = 1 and a.attname = ?)`,
			conn.Dialect().Quote(table), identityColumn)
	case db.MySQL, db.MariaDB:
		return conn.SelectOne[bool](ctx, `select exists (select 1 from information_schema.statistics
			where table_schema = database() and table_name = ? group by index_name
			having count(*) = 1 and min(non_unique) = 0
			and sum(case when column_name = ? and sub_part is null then 1 else 0 end) = 1)`, table, identityColumn)
	case db.SQLite:
		return conn.SelectOne[bool](ctx, `select exists (select 1 from pragma_index_list(?) i
			where i."unique" = 1 and i.partial = 0 and (select count(*) from pragma_index_xinfo(i.name) k
			where k."key" = 1) = 1 and exists (select 1 from pragma_index_xinfo(i.name) k
			where k."key" = 1 and k.name = ?))`,
			table, identityColumn)
	default:
		return false, fmt.Errorf("unsupported Flint SSO index dialect %v", conn.Dialect())
	}
}

func FindSSOLink(ctx context.Context, issuer, subject string) (SSOLink, error) {
	link, err := securityTableQuery(ctx, AdminSSOLinks).WhereEq("identity_key", subjectKey(issuer, subject)).First[SSOLink](ctx)
	if err == nil && (link.Issuer != issuer || link.Subject != subject) {
		return SSOLink{}, ErrInvalid
	}
	return link, err
}

func LinkedSSO(ctx context.Context, id int64) (bool, error) {
	return securityTableQuery(ctx, AdminSSOLinks).WhereEq(accountIDField, id).Exists(ctx)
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
	ctx context.Context, s Settings, a Account, intent, issuer, subject string, check func(context.Context) error,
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
		if err := securityTableQuery(tx, AdminSSOLinks).Insert(tx, db.Values{
			accountIDField: a.ID, "identity_key": subjectKey(issuer, subject), "issuer": issuer, "subject": subject,
		}); err != nil {
			return err
		}
		return changed(tx, s, a, "sso_linked")
	})
}

func UnlinkSSO(ctx context.Context, s Settings, a Account, password, code string) error {
	ctx = WithOperation(ctx)
	return accountSecurityUpdate(ctx, a, func(tx context.Context) error {
		if err := RequireFresh(tx, a, password, code, ReauthID(a), s); err != nil {
			return err
		}
		n, err := securityTableQuery(tx, AdminSSOLinks).WhereEq(accountIDField, a.ID).Delete(tx)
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

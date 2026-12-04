package adminauth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

const AdminSSOLinks = "admin_sso_link"

type SSOLink struct {
	AccountID       int64
	Issuer, Subject string
}

func SSOLinkMigration() db.Migration {
	return securityTable("010008", AdminSSOLinks, func(t *schema.Blueprint) {
		t.BigInteger(accountIDField).Primary()
		t.String("identity_key").Length(64).Unique()
		t.Text("issuer")
		t.Text("subject")
	})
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

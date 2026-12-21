package adminauth

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	emailRequiredField  = "email_required"
	verifiedEmailField  = "verified_email"
	verificationPurpose = "verify_email"
)

func migrateVerification(ctx context.Context) error {
	table := panelstore.Table(ctx, panelstore.AdminAccounts)
	for _, column := range []string{emailRequiredField, verifiedEmailField} {
		exists, err := schema.HasColumn(ctx, table, column)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		err = schema.Alter(ctx, table, func(b *schema.Blueprint) {
			if column == emailRequiredField {
				b.Boolean(column).Default(false)
			} else {
				b.String(column).Length(maxEmailBytes).Default("")
			}
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (s Settings) VerificationEnabled() bool {
	return s.EmailVerification == EmailNew || s.EmailVerification == EmailRequired
}

func (a Account) NeedsEmail(s Settings) bool {
	return a.VerifiedEmail != a.Email && (s.EmailVerification == EmailRequired || s.EmailVerification == EmailNew && a.EmailRequired)
}

// RecordEmailPolicy runs in the provisioning transaction. Only an accepted
// invitation supplies an address already proven by its recipient.
func RecordEmailPolicy(ctx context.Context, id int64, policy EmailPolicy, verified string) error {
	if !db.InTransaction(ctx) {
		return ErrInvalid
	}
	required := policy == EmailNew || policy == EmailRequired
	if !required && verified == "" {
		return nil
	}
	q := securityTableQuery(ctx, panelstore.AdminAccounts).WhereEq("id", id)
	if verified != "" {
		q = q.WhereEq("email", verified)
	}
	n, err := q.Update(ctx, db.Values{emailRequiredField: required, verifiedEmailField: verified})
	if err == nil && n != 1 {
		return ErrInvalid
	}
	return err
}

func RequestVerification(ctx context.Context, s Settings, a Account) error {
	if !a.NeedsEmail(s) {
		return ErrInvalid
	}
	return IssueCode(ctx, s, a, stableProofID(a, verificationPurpose), verificationPurpose, a.Email)
}

func VerifyCurrentEmail(ctx context.Context, s Settings, a Account, code string) error {
	if !a.NeedsEmail(s) || s.Mail == nil {
		return ErrInvalid
	}
	var rejected bool
	err := db.Transaction(WithOperation(ctx), func(tx context.Context) error {
		if err := lockAccount(tx, a); err != nil {
			return err
		}
		p, err := liveProof(tx, a, stableProofID(a, verificationPurpose), verificationPurpose)
		if err != nil {
			return err
		}
		if p.Target != a.Email {
			return ErrInvalid
		}
		ok, err := consumeMailCode(tx, p.ID, code)
		if err != nil {
			return err
		}
		if !ok {
			rejected = true
			return rejectProof(tx, p, verificationPurpose)
		}
		if err := deleteProof(tx, p); err != nil {
			return err
		}
		if err := bumpVersion(tx, a, db.Values{verifiedEmailField: a.Email}); err != nil {
			return err
		}
		return Audit(tx, a.ID, verificationPurpose, "accepted")
	})
	if err == nil && rejected {
		return ErrInvalid
	}
	return err
}

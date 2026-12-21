package adminauth

import (
	"context"
	"crypto/rand"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"

	"github.com/assurrussa/flint/internal/panelweb"
)

const (
	// PasswordResetPath is the guest password reset form.
	PasswordResetPath = "/admin/auth/reset" // #nosec G101 -- This constant identifies the public HTTP route.
	// ManualPasswordResetPath opens the reset form without a bearer token.
	ManualPasswordResetPath = PasswordResetPath + "?manual=1"
)

func ValidPassword(password string) bool {
	return utf8.RuneCountInString(password) >= minPasswordRunes && len(password) <= hash.MaxBytes
}

func ChangePassword(ctx context.Context, s Settings, a Account, current, next, code string, cli bool) error {
	if !ValidPassword(next) {
		return ErrInvalid
	}
	digest, err := hash.Make(ctx, next)
	if err != nil {
		return err
	}
	ctx = WithOperation(ctx)
	err = accountSecurityUpdate(ctx, a, func(tx context.Context) error {
		event := "password_changed"
		if cli {
			event = "password_changed_cli"
		} else if err := RequireFresh(tx, a, current, code, ReauthID(a), s); err != nil {
			return err
		}
		if err := bumpVersion(tx, a, db.Values{accountPasswordHashField: digest}); err != nil {
			return err
		}
		return changed(tx, s, a, event)
	})
	if err == nil {
		LogSecurity(ctx, "password_changed", "accepted")
	}
	return err
}

func BeginReset(ctx context.Context, s Settings, a Account) error {
	if s.Mail == nil {
		return ErrUnavailable
	}
	ctx = WithOperation(ctx)
	id := stableProofID(a, "reset")
	return db.Transaction(ctx, func(tx context.Context) error {
		if err := lockAccount(tx, a); err != nil {
			return err
		}
		old, err := securityTableQuery(tx, AdminProofs).WhereEq("id", id).First[Proof](tx)
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		now := date.Now(tx)
		// Only replace a live proof when its delivery definitely failed.
		// A queued or uncertain delivery might still reach the owner.
		if old.Version == a.SecurityVersion && old.ExpiresAt > now.Unix() {
			retry, err := canReplaceFailedMail(tx, old.DeliveryID, now.Unix())
			if err != nil || !retry {
				return err
			}
		}
		if err := cancelMail(tx, old.DeliveryID); err != nil {
			return err
		}
		token := rand.Text() + rand.Text()
		minutes := s.passwordResetMinutes()
		exp := now.Add(time.Duration(minutes) * time.Minute)
		base := strings.TrimRight(config.From(tx).App.URL, "/")
		reset := panelweb.URL(panelweb.BasePath(ctx), "/auth/reset")
		link := base + reset + "#" + url.Values{"token": {token}}.Encode()
		delivery, err := EnqueueTemplate(tx, s, a.Email, "password_reset", "password_reset",
			MailData{Name: a.DisplayName, Link: link, Code: token, ManualLink: base + reset + "?manual=1", ValidMinutes: minutes},
			true, exp)
		if err != nil {
			return err
		}
		err = securityTableQuery(tx, AdminProofs).UpdateOrInsert(tx, db.Values{"id": id}, db.Values{
			purposeField: "reset", accountIDField: a.ID, versionField: a.SecurityVersion, expiryField: exp.Unix(),
			attemptsField: 0, digestField: tokenDigest(token), targetField: "", deliveryIDField: delivery,
		})
		if err != nil {
			return err
		}
		return Audit(tx, a.ID, "password_reset", "queued")
	})
}

func CompleteReset(ctx context.Context, s Settings, token, password string) error {
	if s.Mail == nil || len(token) != 52 || !ValidPassword(password) {
		return ErrInvalid
	}
	ctx = WithOperation(ctx)
	d := tokenDigest(token)
	p, err := securityTableQuery(ctx, AdminProofs).WhereEq(purposeField, "reset").WhereEq(digestField, d).First[Proof](ctx)
	if err != nil {
		return err
	}
	account, err := Find(ctx, p.AccountID)
	if err != nil {
		return err
	}
	hash, err := hash.Make(ctx, password)
	if err != nil {
		return err
	}
	err = db.Transaction(ctx, func(tx context.Context) error {
		if err := lockAccount(tx, account); err != nil {
			return err
		}
		current, err := liveProof(tx, account, p.ID, "reset")
		if err != nil {
			return err
		}
		if current.Digest != d {
			return ErrInvalid
		}
		if err := deleteProof(tx, current); err != nil {
			return err
		}
		if err := bumpVersion(tx, account, db.Values{accountPasswordHashField: hash}); err != nil {
			return err
		}
		return changed(tx, s, account, "password_reset_completed")
	})
	if err == nil {
		LogSecurity(ctx, "password_reset_completed", "accepted")
	}
	return err
}

func StartEmailChange(ctx context.Context, s Settings, a Account, password, code, target string) error {
	email, ok := canonicalEmail(target)
	if !ok || email == a.Email {
		return ErrInvalid
	}
	ctx = WithOperation(ctx)
	return accountSecurityUpdate(ctx, a, func(tx context.Context) error {
		if err := RequireFresh(tx, a, password, code, ReauthID(a), s); err != nil {
			return err
		}
		return IssueCode(tx, s, a, stableProofID(a, "email_change"), "email_change", email)
	})
}

// PendingEmailChange returns the destination of this account's live email change.
func PendingEmailChange(ctx context.Context, s Settings, a Account) (string, error) {
	if s.Mail == nil {
		return "", nil
	}
	proof, err := liveProof(ctx, a, stableProofID(a, "email_change"), "email_change")
	if IsDenied(err) {
		return "", nil
	}
	return proof.Target, err
}

func ConfirmEmailChange(ctx context.Context, s Settings, a Account, code string) error {
	if s.Mail == nil {
		return ErrUnavailable
	}
	ctx = WithOperation(ctx)
	var rejected bool
	err := db.Transaction(ctx, func(tx context.Context) error {
		if err := lockAccount(tx, a); err != nil {
			return err
		}
		p, err := liveProof(tx, a, stableProofID(a, "email_change"), "email_change")
		if err != nil {
			return err
		}
		ok, err := consumeMailCode(tx, p.ID, code)
		if err != nil {
			return err
		}
		if !ok {
			rejected = true
			return rejectProof(tx, p, "email_change")
		}
		if err := bumpVersion(tx, a, db.Values{accountEmailField: p.Target, verifiedEmailField: p.Target}); err != nil {
			return err
		}
		if err := deleteProof(tx, p); err != nil {
			return err
		}
		return changed(tx, s, a, "email_changed")
	})
	if err == nil && rejected {
		return ErrInvalid
	}
	if err == nil {
		LogSecurity(ctx, "email_changed", "accepted")
	}
	return err
}

func BeginReauth(ctx context.Context, s Settings, a Account, password string) error {
	ref, ok, err := Authenticate(ctx, a.Email, password)
	if err != nil {
		return err
	}
	if !ok || !ref.sameSecurityState(a) {
		return ErrInvalid
	}
	f, err := ReadFactor(ctx, a.ID)
	if err != nil {
		return err
	}
	if !s.MFAOn() || f.Kind != FactorEmail || !s.EmailFactor {
		return ErrUnavailable
	}
	return IssueCode(ctx, s, a, ReauthID(a), "reauth", a.Email)
}

func BeginMFAChange(ctx context.Context, s Settings, a Account, pw, code string) (string, error) {
	var id string
	err := accountSecurityUpdate(ctx, a, func(tx context.Context) error {
		if err := RequireFresh(tx, a, pw, code, ReauthID(a), s); err != nil {
			return err
		}
		var err error
		id, err = BeginFactor(tx, a)
		return err
	})
	return id, err
}

func DisableFactor(ctx context.Context, s Settings, a Account, pw, code string) error {
	if s.MFA != Optional {
		return ErrUnavailable
	}
	ctx = WithOperation(ctx)
	err := accountSecurityUpdate(ctx, a, func(tx context.Context) error {
		if err := RequireFresh(tx, a, pw, code, ReauthID(a), s); err != nil {
			return err
		}
		if _, err := securityTableQuery(tx, AdminFactors).WhereEq(accountIDField, a.ID).Delete(tx); err != nil {
			return err
		}
		if _, err := securityTableQuery(tx, AdminCodes).WhereEq(accountIDField, a.ID).Delete(tx); err != nil {
			return err
		}
		if err := bumpVersion(tx, a, db.Values{}); err != nil {
			return err
		}
		return changed(tx, s, a, "factor_disabled")
	})
	if err == nil {
		LogSecurity(ctx, "factor_disabled", "accepted")
	}
	return err
}

func ValidateFactorKind(s Settings, kind string) error {
	if !s.MFAOn() || kind != FactorTOTP && (kind != FactorEmail || !s.EmailFactor) {
		return errors.New("select an enabled factor")
	}
	return nil
}

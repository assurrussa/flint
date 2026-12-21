package adminauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

type Proof struct {
	ID, Purpose, Digest, Target, DeliveryID string
	AccountID, Version, ExpiresAt, Attempts int64
	Sends, LastSentAt                       int64
}

func BeginFactor(ctx context.Context, account Account) (string, error) {
	id := rand.Text()
	return id, securityTableQuery(ctx, AdminProofs).Insert(ctx, db.Values{
		"id": id, purposeField: "factor", accountIDField: account.ID, versionField: account.SecurityVersion,
		expiryField: date.Now(ctx).Add(PendingLifetime).Unix(), attemptsField: 0, digestField: "", targetField: "", deliveryIDField: "",
	})
}

func liveProof(ctx context.Context, account Account, id, purpose string) (Proof, error) {
	if id == "" || len(id) > 64 {
		return Proof{}, ErrInvalid
	}
	p, err := securityTableQuery(ctx, AdminProofs).WhereEq("id", id).First[Proof](ctx)
	if err != nil {
		return Proof{}, err
	}
	if p.AccountID != account.ID || p.Version != account.SecurityVersion || p.Purpose != purpose {
		return Proof{}, ErrInvalid
	}
	if p.ExpiresAt <= date.Now(ctx).Unix() || p.Attempts >= MaxAttempts {
		return Proof{}, ErrExpired
	}
	return p, nil
}

func rejectProof(ctx context.Context, p Proof, action string) error {
	_, err := securityTableQuery(ctx, AdminProofs).WhereEq("id", p.ID).WhereEq(attemptsField, p.Attempts).
		Update(ctx, db.Values{attemptsField: p.Attempts + 1})
	if err != nil {
		return err
	}
	return Audit(ctx, p.AccountID, action, "denied")
}

func deleteProof(ctx context.Context, p Proof) error {
	if err := cancelMail(ctx, p.DeliveryID); err != nil {
		return err
	}
	_, err := securityTableQuery(ctx, AdminProofs).WhereEq("id", p.ID).Delete(ctx)
	return err
}

func stableProofID(account Account, purpose string) string {
	return purpose + ":" + strconv.FormatInt(account.ID, 10)
}

func ReauthID(account Account) string { return stableProofID(account, "reauth") }

// IssueCode replaces the prior code and queues its delivery in one transaction.
func IssueCode(ctx context.Context, s Settings, account Account, id, purpose, target string) error {
	if s.Mail == nil {
		return ErrUnavailable
	}
	ctx = WithOperation(ctx)
	return db.Transaction(ctx, func(tx context.Context) error {
		if err := lockAccount(tx, account); err != nil {
			return err
		}
		p, err := securityTableQuery(tx, AdminProofs).WhereEq("id", id).First[Proof](tx)
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		now := date.Now(tx)
		window, err := replacementWindow(p, account, purpose, now)
		if err != nil {
			return err
		}

		if err := reserveAdminCodeSend(tx, target, now); err != nil {
			return err
		}
		if err := cancelMail(tx, p.DeliveryID); err != nil {
			return err
		}
		code := emailOTP(s.EmailDigits)
		for p.Digest != "" && matches(tx, "mail-code", id, code, p.Digest) {
			code = emailOTP(s.EmailDigits)
		}
		d, err := digest(tx, "mail-code", id, code)
		if err != nil {
			return err
		}
		delivery, err := EnqueueTemplate(tx, s, target, purpose+"_code", "code",
			MailData{Name: account.DisplayName, Code: code, Purpose: purpose}, true, window.expires)
		if err != nil {
			return err
		}
		err = securityTableQuery(tx, AdminProofs).UpdateOrInsert(tx, db.Values{"id": id}, db.Values{
			purposeField: purpose, accountIDField: account.ID, versionField: account.SecurityVersion, expiryField: window.expires.Unix(),
			attemptsField: window.attempts, digestField: d, targetField: target, deliveryIDField: delivery,
			codeSendsField: window.sends + 1, codeLastSentField: now.UnixMilli(),
		})
		if err != nil {
			return err
		}
		if purpose == "email_change" {
			_, err := EnqueueTemplate(tx, s, account.Email, "email_change_requested", "email_change_requested",
				MailData{Name: account.DisplayName}, false, now.Add(24*time.Hour))
			if err != nil {
				return err
			}
		}
		return Audit(tx, account.ID, purpose+"_code", "queued")
	})
}

type mailCodeWindow struct {
	expires         time.Time
	attempts, sends int64
}

func replacementWindow(p Proof, a Account, purpose string, now time.Time) (mailCodeWindow, error) {
	if p.ID == "" || p.Version != a.SecurityVersion || p.ExpiresAt <= now.Unix() {
		if purpose == "factor" {
			return mailCodeWindow{}, ErrExpired
		}
		return mailCodeWindow{expires: now.Add(PendingLifetime)}, nil
	}
	if p.Purpose != purpose || p.AccountID != a.ID || p.Attempts >= MaxAttempts {
		return mailCodeWindow{}, ErrExpired
	}
	expires := time.Unix(p.ExpiresAt, 0)
	sends, lastSent := p.Sends, p.LastSentAt
	if sends == 0 && p.DeliveryID != "" {
		// A delivery queued before the upgrade already used the first send.
		sends, lastSent = 1, expires.Add(-PendingLifetime).UnixMilli()
	}
	if sends >= codeSendLimit || sends > 0 && now.Before(time.UnixMilli(lastSent).Add(codeResendDelay)) {
		return mailCodeWindow{}, ErrSendLimited
	}
	return mailCodeWindow{expires: expires, attempts: p.Attempts, sends: sends}, nil
}

func consumeMailCode(ctx context.Context, id, code string) (bool, error) {
	if (len(code) != 6 && len(code) != 8) || strings.Trim(code, "0123456789") != "" {
		return false, nil
	}
	p, err := securityTableQuery(ctx, AdminProofs).WhereEq("id", id).First[Proof](ctx)
	if db.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if p.Attempts >= MaxAttempts || p.ExpiresAt <= date.Now(ctx).Unix() || !matches(ctx, "mail-code", id, code, p.Digest) {
		return false, nil
	}
	query := securityTableQuery(ctx, AdminProofs).WhereEq("id", id).WhereEq(digestField, p.Digest)
	n, err := query.Update(ctx, db.Values{digestField: ""})
	return n == 1, err
}

func tokenDigest(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

func changed(ctx context.Context, s Settings, a Account, event string) error {
	outcome := "mail_disabled"
	if s.Mail != nil {
		_, err := EnqueueTemplate(ctx, s, a.Email, event, "security_changed",
			MailData{Name: a.DisplayName}, false, date.Now(ctx).Add(24*time.Hour))
		if err != nil {
			return err
		}
		outcome = "mail_queued"
	}
	return Audit(ctx, a.ID, event, outcome)
}

func FindEmail(ctx context.Context, raw string) (Account, error) {
	email, ok := canonicalEmail(raw)
	if !ok {
		return Account{}, ErrInvalid
	}
	account, err := securityTableQuery(ctx, "admin_accounts").WhereNull("deleted_at").WhereEq("email", email).First[Account](ctx)
	if err == nil && account.Email != email {
		return Account{}, ErrInvalid
	}
	return account, err
}

package adminauth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" // #nosec G505 -- RFC 6238 TOTP interoperability.
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

const (
	PendingLifetime = 5 * time.Minute
	MaxAttempts     = 5
)

type Factor struct {
	AccountID              int64
	Kind, Revision, Secret string
	LastUsedStep           int64
}

func ReadFactor(ctx context.Context, id int64) (Factor, error) {
	factor, err := securityTableQuery(ctx, AdminFactors).WhereEq(accountIDField, id).First[Factor](ctx)
	if db.IsNotFound(err) {
		return Factor{}, nil
	}
	return factor, err
}

func (f Factor) Allowed(s Settings) bool {
	return f.Kind == FactorTOTP || f.Kind == FactorEmail && s.EmailFactor
}

// RequiresSessionMFA reports if a local session needs a verified second factor.
func RequiresSessionMFA(ctx context.Context, settings Settings, accountID int64) (bool, error) {
	switch settings.MFA {
	case Required:
		return true, nil
	case Optional:
		factor, err := ReadFactor(ctx, accountID)
		return factor.NeedsVerification(settings), err
	default:
		return false, nil
	}
}

// NeedsVerification reports whether a password must be followed by a local factor.
func (f Factor) NeedsVerification(settings Settings) bool {
	return settings.MFAOn() && (settings.MFA == Required || f.Kind != "")
}

func (f Factor) canVerify(s Settings, code string) bool {
	return s.MFAOn() && (f.Allowed(s) || f.Kind == FactorEmail && len(code) == 32)
}

func NewTOTP() string {
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(randomBytes(20))
}

func TOTPURL(email, secret string) string {
	query := url.Values{secretField: {secret}, "issuer": {defaultBrand}}
	u := url.URL{
		Scheme: "otpauth", Host: FactorTOTP, Path: "/" + defaultBrand + ":" + email,
		RawPath: "/" + defaultBrand + ":" + url.PathEscape(email), RawQuery: query.Encode(),
	}
	return u.String()
}

func emailOTP(digits int) string {
	limit := int64(1_000_000)
	if digits == 8 {
		limit = 100_000_000
	} else {
		digits = 6
	}
	n, err := rand.Int(rand.Reader, big.NewInt(limit))
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%0*d", digits, n.Int64())
}

func validOTP(code string) bool {
	return len(code) == 6 && strings.Trim(code, "0123456789") == ""
}

func totpStep(secret, code string, now time.Time) (int64, bool) {
	if !validOTP(code) {
		return 0, false
	}
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil || len(key) != 20 {
		return 0, false
	}
	current := now.Unix() / 30
	for _, step := range []int64{current + 1, current, current - 1} {
		var msg [8]byte
		binary.BigEndian.PutUint64(msg[:], uint64(step))
		h := hmac.New(sha1.New, key) // #nosec G505 -- RFC 6238 interoperable HMAC-SHA1 TOTP.
		_, _ = h.Write(msg[:])
		output := h.Sum(nil)
		offset := int(output[19] & 15)
		hotp := binary.BigEndian.Uint32(output[offset:offset+4]) & 0x7fffffff
		if subtle.ConstantTimeCompare(fmt.Appendf(nil, "%06d", hotp%1000000), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}

func consumeFactor(ctx context.Context, factor Factor, proofID, code string) (bool, error) {
	owner := strconv.FormatInt(factor.AccountID, 10)
	if len(code) == 32 {
		records, err := securityTableQuery(ctx, AdminCodes).WhereEq(accountIDField, factor.AccountID).
			WhereNull("used_at").Get[CodeDigest](ctx)
		if err != nil {
			return false, err
		}
		for _, row := range records {
			if !matches(ctx, "recovery-code", owner, code, row.Digest) {
				continue
			}
			n, err := securityTableQuery(ctx, AdminCodes).WhereEq(digestField, row.Digest).WhereNull("used_at").
				Update(ctx, db.Values{"used_at": date.Now(ctx).Unix()})
			return n == 1, err
		}
		return false, nil
	}
	if factor.Kind == FactorEmail {
		return consumeMailCode(ctx, proofID, code)
	}
	if factor.Kind != FactorTOTP {
		return false, nil
	}
	secret, err := open[string](ctx, FactorTOTP, owner+":"+factor.Revision, factor.Secret)
	if err != nil {
		return false, err
	}
	step, ok := totpStep(secret, code, date.Now(ctx))
	if !ok {
		return false, nil
	}
	n, err := securityTableQuery(ctx, AdminFactors).WhereEq(accountIDField, factor.AccountID).
		WhereEq("revision", factor.Revision).WhereLt("last_used_step", step).Update(ctx, db.Values{"last_used_step": step})
	return n == 1, err
}

type CodeDigest struct{ Digest string }

func lockAccount(ctx context.Context, account Account) error {
	// Obtain the writer lock before reading mutable proofs and factors. An
	// unconditional UPDATE also obtains SQLite's write lock before its first read.
	q := securityTableQuery(ctx, "admin_accounts").WhereEq("id", account.ID)
	_, err := q.Update(ctx, db.Values{"security_version": db.Raw("security_version")})
	if err != nil {
		return err
	}
	current, err := Find(ctx, account.ID)
	if err != nil {
		return err
	}
	if current.SecurityVersion != account.SecurityVersion || current.Email != account.Email {
		return ErrInvalid
	}
	return nil
}

func newRecoveryCodes(ctx context.Context, accountID int64) ([]string, error) {
	_, err := securityTableQuery(ctx, AdminCodes).WhereEq(accountIDField, accountID).Delete(ctx)
	if err != nil {
		return nil, err
	}
	codes := make([]string, 8)
	for i := range codes {
		code := hex.EncodeToString(randomBytes(16))
		hash, err := digest(ctx, "recovery-code", strconv.FormatInt(accountID, 10), code)
		if err != nil {
			return nil, err
		}
		err = securityTableQuery(ctx, AdminCodes).Insert(ctx, db.Values{digestField: hash, accountIDField: accountID})
		if err != nil {
			return nil, err
		}
		codes[i] = code
	}
	return codes, nil
}

func configureFactor(ctx context.Context, account Account, kind, secret string, step int64) ([]string, error) {
	revision := rand.Text()
	ciphertext := ""
	if kind == FactorTOTP {
		var err error
		ciphertext, err = seal(ctx, FactorTOTP, strconv.FormatInt(account.ID, 10)+":"+revision, secret)
		if err != nil {
			return nil, err
		}
	}
	table := securityTableQuery(ctx, AdminFactors)
	err := table.UpdateOrInsert(ctx, db.Values{accountIDField: account.ID}, db.Values{
		"kind": kind, secretField: ciphertext, "revision": revision, "last_used_step": step,
	})
	if err != nil {
		return nil, err
	}
	return newRecoveryCodes(ctx, account.ID)
}

func bumpVersion(ctx context.Context, account Account, updates db.Values) error {
	updates["security_version"] = account.SecurityVersion + 1
	n, err := securityTableQuery(ctx, "admin_accounts").WhereEq("id", account.ID).
		WhereEq("security_version", account.SecurityVersion).Update(ctx, updates)
	if err == nil && n != 1 {
		return ErrInvalid
	}
	return err
}

func CompleteFactor(
	ctx context.Context, settings Settings, account Account, challengeID, kind, secret, code, recoveryDigest string,
) ([]string, error) {
	ctx = WithOperation(ctx)
	var codes []string
	var rejected bool
	err := db.Transaction(ctx, func(tx context.Context) error {
		if err := lockAccount(tx, account); err != nil {
			return err
		}
		p, err := liveProof(tx, account, challengeID, "factor")
		if err != nil {
			return err
		}
		step, valid, err := proveEnrollment(tx, settings, challengeID, kind, secret, code)
		if err != nil {
			return err
		}
		if !valid {
			rejected = true
			return rejectProof(tx, p, "factor_confirm")
		}
		if err := spendRecovery(tx, settings, account, recoveryDigest); err != nil {
			return err
		}

		codes, err = configureFactor(tx, account, kind, secret, step)
		if err != nil {
			return err
		}
		if err := deleteProof(tx, p); err != nil {
			return err
		}
		if err := bumpVersion(tx, account, db.Values{}); err != nil {
			return err
		}
		event := "factor_changed"
		if recoveryDigest != "" {
			event = "owner_recovery"
		}
		return changed(tx, settings, account, event)
	})
	if err == nil && rejected {
		err = ErrInvalid
	}
	if err == nil {
		LogSecurity(ctx, "factor_confirm", "accepted")
	}
	return codes, err
}

func proveEnrollment(ctx context.Context, s Settings, id, kind, secret, code string) (int64, bool, error) {
	switch kind {
	case FactorTOTP:
		step, valid := totpStep(secret, code, date.Now(ctx))
		return step, valid, nil
	case FactorEmail:
		if !s.EmailFactor {
			return -1, false, ErrUnavailable
		}
		valid, err := consumeMailCode(ctx, id, code)
		return -1, valid, err
	default:
		return -1, false, ErrInvalid
	}
}

func spendRecovery(ctx context.Context, s Settings, a Account, recoveryDigest string) error {
	if recoveryDigest == "" {
		return nil
	}
	actual, ok := RecoveryProof(s, a, s.RecoveryToken)
	if !ok || actual != recoveryDigest {
		return ErrInvalid
	}
	err := securityTableQuery(ctx, AdminSpent).Insert(ctx, db.Values{digestField: recoveryDigest, accountIDField: a.ID})
	if db.IsUniqueViolation(err) {
		return ErrInvalid
	}
	return err
}

func CompleteLogin(ctx context.Context, account Account, settings Settings, challengeID, code string) error {
	ctx = WithOperation(ctx)
	var rejected bool
	err := db.Transaction(ctx, func(tx context.Context) error {
		if err := lockAccount(tx, account); err != nil {
			return err
		}
		p, err := liveProof(tx, account, challengeID, "factor")
		if err != nil {
			return err
		}
		factor, err := ReadFactor(tx, account.ID)
		if err != nil {
			return err
		}
		if !factor.canVerify(settings, code) {
			rejected = true
			return rejectProof(tx, p, "login_mfa")
		}
		ok, err := consumeFactor(tx, factor, challengeID, code)
		if err != nil {
			return err
		}
		if !ok {
			rejected = true
			return rejectProof(tx, p, "login_mfa")
		}
		if err := deleteProof(tx, p); err != nil {
			return err
		}
		return Audit(tx, account.ID, "login_mfa", "accepted")
	})
	if err == nil && rejected {
		err = ErrInvalid
	}
	if err == nil || rejected {
		LogSecurity(ctx, "login_mfa", map[bool]string{true: "denied", false: "accepted"}[rejected])
	}
	return err
}

func RequireFresh(ctx context.Context, account Account, password, factorCode, emailProof string, settings Settings) error {
	ctx = WithOperation(ctx)
	ref, ok, err := Authenticate(ctx, account.Email, password)
	if err != nil {
		return err
	}
	if !ok || !ref.sameSecurityState(account) {
		return ErrInvalid
	}
	factor, err := ReadFactor(ctx, account.ID)
	if err != nil {
		return err
	}
	if !factor.NeedsVerification(settings) {
		return nil
	}
	if !factor.canVerify(settings, factorCode) {
		return ErrInvalid
	}
	if factor.Kind == FactorEmail && len(factorCode) != 32 {
		proof, err := liveProof(ctx, account, emailProof, "reauth")
		if err != nil {
			return err
		}
		valid, err := consumeMailCode(ctx, emailProof, factorCode)
		if err != nil {
			return err
		}
		if !valid {
			return &rejectedReauthError{proof: proof}
		}
		return nil
	}
	valid, err := consumeFactor(ctx, factor, emailProof, factorCode)
	if err != nil {
		return err
	}
	if !valid {
		return ErrInvalid
	}
	return nil
}

func RecoveryProof(settings Settings, account Account, token string) (string, bool) {
	configured, ok := canonicalEmail(settings.RecoveryEmail)
	if !ok || settings.RecoveryToken == "" || configured != account.Email ||
		subtle.ConstantTimeCompare([]byte(token), []byte(settings.RecoveryToken)) != 1 {
		return "", false
	}
	return tokenDigest(token), true
}

func RecoveryUsed(ctx context.Context, digest string) (bool, error) {
	return securityTableQuery(ctx, AdminSpent).WhereEq(digestField, digest).Exists(ctx)
}

func IsDenied(err error) bool {
	return errors.Is(err, ErrInvalid) || errors.Is(err, ErrExpired) || errors.Is(err, ErrUnavailable) ||
		db.IsNotFound(err) || db.IsUniqueViolation(err)
}

func ConfiguredRecoveryUsed(ctx context.Context, s Settings) (bool, error) {
	return RecoveryUsed(ctx, tokenDigest(s.RecoveryToken))
}

type rejectedReauthError struct{ proof Proof }

func (*rejectedReauthError) Error() string { return "flint: email reauthentication failed" }

// accountSecurityUpdate commits a failed email proof's attempt budget without
// running the protected mutation. Callers must require freshness before writes.
func accountSecurityUpdate(ctx context.Context, a Account, apply func(context.Context) error) error {
	return protectedUpdate(ctx, a, nil, apply)
}

// WithFreshAccount serializes an authenticated action with updates to both
// the access catalogue and account. Only an invalid email proof may commit
// its attempt counter without also committing the action.
func WithFreshAccount(ctx context.Context, a Account, s Settings, password, code string,
	lockAccess, apply func(context.Context) error,
) error {
	return protectedUpdate(ctx, a, lockAccess, func(tx context.Context) error {
		if err := RequireFresh(tx, a, password, code, ReauthID(a), s); err != nil {
			return err
		}
		return apply(tx)
	})
}

func protectedUpdate(ctx context.Context, a Account, before, apply func(context.Context) error) error {
	var rejected bool
	err := db.Transaction(ctx, func(tx context.Context) error {
		if before != nil {
			if err := before(tx); err != nil {
				return err
			}
		}
		if err := lockAccount(tx, a); err != nil {
			return err
		}
		err := apply(tx)
		var wrong *rejectedReauthError
		if !errors.As(err, &wrong) {
			return err
		}
		rejected = true
		return rejectProof(tx, wrong.proof, "reauth")
	})
	if err == nil && rejected {
		return ErrInvalid
	}
	return err
}

type FactorView struct {
	Status, CodeLabel                                   string
	Locked, CanConfigure, Replace, CanDisable, SendCode bool
}

func FactorControls(ctx context.Context, settings Settings, id int64) (FactorView, error) {
	if !settings.MFAOn() {
		return FactorView{Status: "Two-step verification is disabled for this project."}, nil
	}
	factor, err := ReadFactor(ctx, id)
	if err != nil {
		return FactorView{}, err
	}
	if !factor.NeedsVerification(settings) {
		return FactorView{Status: "Two-step verification is not set up.", CanConfigure: true}, nil
	}
	if factor.Kind == "" {
		return FactorView{Status: "Sign in with your password to set up two-step verification.", Locked: true}, nil
	}
	out := FactorView{
		Status: "Two-step verification is enabled.", CodeLabel: "Verification or recovery code",
		CanConfigure: true, Replace: true, CanDisable: settings.MFA == Optional,
		SendCode: factor.Kind == FactorEmail && settings.EmailFactor,
	}
	if factor.Kind == FactorEmail && !settings.EmailFactor {
		out.CodeLabel = "Recovery code"
		out.Status = "Email verification is unavailable. Use a recovery code to manage two-step verification."
	}
	return out, nil
}

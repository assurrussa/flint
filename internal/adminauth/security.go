package adminauth

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"math"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	AdminFactors = "admin_factor"
	AdminCodes   = "admin_codes"
	AdminProofs  = "admin_proofs"
	AdminSpent   = "admin_spent"
	AdminAudit   = "admin_audit"
	AdminOutbox  = "admin_outbox"

	defaultPasswordResetMinutes = 60
	maxPasswordResetMinutes     = math.MaxInt64 / int64(time.Minute)
)

type Policy string

const (
	Off      Policy = "off"
	Optional Policy = "optional"
	Required Policy = "required"
)

type EmailPolicy string

const (
	EmailOff      EmailPolicy = "off"
	EmailNew      EmailPolicy = "new"
	EmailRequired EmailPolicy = "required"
)

type Settings struct {
	// EmailVerification gates independent sign-in separately from local MFA.
	EmailVerification EmailPolicy
	// Templates overlays the built-in mail files using en/ and ru/ directories.
	Templates fs.FS
	// EmailDigits sets the length of new email codes. Zero defaults to six.
	EmailDigits int
	mailCatalog *mailCatalog
	// PasswordResetMinutes sets the lifetime of newly issued reset proofs. Zero defaults to 60 minutes.
	PasswordResetMinutes int
	// RememberDuration is the fixed lifetime of a remembered local login; zero uses seven days.
	RememberDuration time.Duration
	MFA              Policy
	EmailFactor      bool
	Mail             Sender
	RecoveryEmail    string
	RecoveryToken    string
}

type Delivery struct {
	ID, To, Event, Subject, Text, HTML string
	ExpiresAt                          time.Time
	Secret                             bool
}

type Sender interface {
	Validate() error
	Send(ctx context.Context, delivery Delivery) error
}

// Delivery errors carry classification only. Provider error text can contain secrets.
var (
	ErrRetryDelivery   = errors.New("flint auth mail: retryable failure")
	ErrUnknownDelivery = errors.New("flint auth mail: unknown outcome")
	ErrInvalid         = errors.New("flint: invalid authentication proof")
	ErrExpired         = errors.New("flint: authentication proof expired")
	ErrSendLimited     = errors.New("flint: confirmation code delivery limit reached")
	ErrUnavailable     = errors.New("flint: authentication operation unavailable")
)

func (s Settings) Validate(origin string) error {
	return s.validate(origin, false)
}

// ValidateIndependentSettings permits an explicitly local sender in a local app.
func ValidateIndependentSettings(s Settings, origin string, local bool) error {
	return s.validate(origin, local)
}

func (s Settings) validate(origin string, local bool) error {
	if s.EmailDigits != 0 && s.EmailDigits != 6 && s.EmailDigits != 8 {
		return errors.New("flint: email codes must use six or eight digits")
	}
	if s.PasswordResetMinutes < 0 || int64(s.PasswordResetMinutes) > maxPasswordResetMinutes {
		return errors.New("flint: password reset minutes must fit in a nonnegative duration")
	}
	if s.RememberDuration != 0 && s.RememberDuration < time.Second {
		return errors.New("flint: remember duration must be at least one second")
	}
	switch s.EmailVerification {
	case "", EmailOff:
	case EmailNew, EmailRequired:
		if s.Mail == nil {
			return errors.New("flint: email verification requires an auth mail transport")
		}
	default:
		return errors.New("flint: email verification must be off, new or required")
	}
	switch s.MFA {
	case "", Off, Optional, Required:
	default:
		return errors.New("flint: MFA mode must be off, optional or required")
	}
	if s.EmailFactor && (s.Mail == nil || s.MFA == "" || s.MFA == Off) {
		return errors.New("flint: email MFA requires an enabled MFA policy and an auth mail transport")
	}
	if s.RecoveryToken != "" || s.RecoveryEmail != "" {
		decoded, err := hex.DecodeString(s.RecoveryToken)
		if _, ok := canonicalEmail(s.RecoveryEmail); err != nil || len(decoded) != 32 || !ok {
			return errors.New("flint: recovery requires an administrator email and a 32-byte hex token")
		}
	}
	return validateMail(s.Mail, origin, local)
}

func validateMail(sender Sender, origin string, local bool) error {
	if sender == nil {
		return nil
	}
	_, localOnly := sender.(interface{ LocalPreviewOnly() })
	if localOnly && !local {
		return errors.New("flint: preview auth mail requires APP_ENV=local")
	}
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Path != "" && u.Path != "/") ||
		u.ForceQuery || u.RawQuery != "" || strings.Contains(origin, "#") ||
		(u.Scheme != "https" && (!localOnly || u.Scheme != "http")) {
		return errors.New("flint: auth mail requires an HTTPS APP_URL origin")
	}
	if localOnly {
		address, err := netip.ParseAddr(u.Hostname())
		if err != nil || address.Zone() != "" || !address.IsLoopback() {
			return errors.New("flint: preview auth mail requires a loopback APP_URL origin")
		}
	}
	return sender.Validate()
}

func (s Settings) MFAOn() bool { return s.MFA == Optional || s.MFA == Required }

func (s Settings) passwordResetMinutes() int {
	if s.PasswordResetMinutes == 0 {
		return defaultPasswordResetMinutes
	}
	return s.PasswordResetMinutes
}

func securityMigrations() []db.Migration {
	return []db.Migration{
		{Name: "2026_12_04_010001_flint_admin_security_version", Run: func(ctx context.Context) error {
			name := panelstore.Table(ctx, panelstore.AdminAccounts)
			exists, err := schema.HasColumn(ctx, name, "security_version")
			if err != nil || exists {
				return err
			}
			return schema.Alter(ctx, name, func(t *schema.Blueprint) { t.BigInteger("security_version").Default(0) })
		}},
		securityTable("010002", AdminFactors, func(t *schema.Blueprint) {
			t.BigInteger(accountIDField).Primary()
			t.String("kind").Length(24)
			t.String("revision").Length(64)
			t.LongText(secretField)
			t.BigInteger(lastUsedStepField).Default(-1)
		}),
		securityTable("010003", AdminCodes, func(t *schema.Blueprint) {
			t.String(digestField).Length(64).Primary()
			t.BigInteger(accountIDField)
			t.BigInteger("used_at").Nullable()
		}),
		securityTable("010004", AdminProofs, func(t *schema.Blueprint) {
			t.String("id").Length(64).Primary()
			t.BigInteger(accountIDField)
			t.String(purposeField).Length(32)
			t.BigInteger(versionField)
			t.BigInteger(expiryField)
			t.BigInteger(attemptsField)
			t.String(digestField).Length(64)
			t.String(targetField).Length(254)
			t.String(deliveryIDField).Length(64)
		}),
		securityTable("010005", AdminSpent, func(t *schema.Blueprint) {
			t.String(digestField).Length(64).Primary()
			t.BigInteger(accountIDField)
		}),
		securityTable("010006", AdminAudit, func(t *schema.Blueprint) {
			t.ID()
			t.String(operationField).Length(64)
			t.BigInteger(accountIDField)
			t.String("action").Length(48)
			t.String("outcome").Length(48)
			t.BigInteger("created_at")
		}),
		securityTable("010007", AdminOutbox, outboxColumns),
		{Name: "2026_12_04_010011_flint_admin_outbox_active", Run: indexActiveOutbox},
		{Name: "2026_12_04_010012_flint_admin_outbox_receipt", Run: addOutboxReceipt},
	}
}

func outboxColumns(t *schema.Blueprint) {
	t.String("id").Length(64).Primary()
	t.String(operationField).Length(64)
	t.String("event").Length(48)
	t.LongText(payloadField).Nullable()
	t.Boolean(secretField)
	t.String("status").Length(24)
	t.String(leaseField).Length(64)
	t.BigInteger("due_at")
	t.BigInteger(expiryField)
	t.BigInteger(attemptsField)
}

func securityTable(number, suffix string, columns func(*schema.Blueprint)) db.Migration {
	return db.Migration{Name: "2026_12_04_" + number + "_flint_" + suffix, Run: func(ctx context.Context) error {
		name := panelstore.Table(ctx, suffix)
		ok, err := schema.HasTable(ctx, name)
		if err != nil || ok {
			return err
		}
		return schema.Create(ctx, name, columns)
	}}
}

func securityTableQuery(ctx context.Context, name string) *db.Query {
	if name == AdminOutbox {
		return db.Table(outboxTable(ctx)).On(db.From(ctx).Writer())
	}
	return db.Table(panelstore.Table(ctx, name)).On(db.From(ctx).Writer())
}

type operationKey struct{}

func WithOperation(ctx context.Context) context.Context {
	if _, ok := ctx.Value(operationKey{}).(string); ok {
		return ctx
	}
	return context.WithValue(ctx, operationKey{}, hex.EncodeToString(randomBytes(16)))
}

func operationID(ctx context.Context) string {
	id, _ := WithOperation(ctx).Value(operationKey{}).(string)
	return id
}

func Audit(ctx context.Context, id int64, action, outcome string) error {
	return securityTableQuery(ctx, AdminAudit).Insert(ctx, db.Values{
		operationField: operationID(ctx), accountIDField: id, "action": action, "outcome": outcome, "created_at": date.Now(ctx).Unix(),
	})
}

// LogSecurity emits the same safe correlation ID after a committed operation.
func LogSecurity(ctx context.Context, action, outcome string, details ...slog.Attr) {
	attrs := make([]slog.Attr, 0, 3+len(details))
	attrs = append(attrs, slog.String("operation", operationID(ctx)), slog.String("action", action), slog.String("outcome", outcome))
	slog.LogAttrs(ctx, slog.LevelInfo, "Flint admin security", append(attrs, details...)...)
}

func derivedKey(key []byte, purpose string) []byte {
	h := hmac.New(sha256.New, key)
	_, _ = h.Write([]byte("flint/admin/" + purpose))
	return h.Sum(nil)
}

func seal(ctx context.Context, purpose, binding string, value any) (string, error) {
	enc, err := crypt.From(ctx)
	if err != nil {
		return "", err
	}
	plaintext, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return sealWithKey(enc.Keys()[0], purpose, binding, plaintext), nil
}

func sealWithKey(key []byte, purpose, binding string, plaintext []byte) string {
	aead := aeadFor(key, purpose)
	nonce := randomBytes(aead.NonceSize())
	return keyID(key) + "." + hex.EncodeToString(aead.Seal(nonce, nonce, plaintext, []byte(binding)))
}

func open[T any](ctx context.Context, purpose, binding, sealed string) (T, error) {
	var value T
	enc, err := crypt.From(ctx)
	if err != nil {
		return value, err
	}
	id, payload, ok := strings.Cut(sealed, ".")
	data, err := hex.DecodeString(payload)
	if !ok || err != nil {
		return value, ErrInvalid
	}
	for _, key := range enc.Keys() {
		if keyID(key) != id {
			continue
		}
		aead := aeadFor(key, purpose)
		size := aead.NonceSize()
		if len(data) <= size {
			return value, ErrInvalid
		}
		plaintext, err := aead.Open(nil, data[:size], data[size:], []byte(binding))
		if err != nil {
			return value, ErrInvalid
		}
		err = json.Unmarshal(plaintext, &value)
		return value, err
	}
	return value, ErrInvalid
}

func keyID(key []byte) string { return hex.EncodeToString(derivedKey(key, "key-id")[:8]) }

func aeadFor(key []byte, purpose string) cipher.AEAD {
	block, err := aes.NewCipher(derivedKey(key, purpose))
	if err != nil {
		panic(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	return aead
}

func digestWithKey(key []byte, purpose, binding, secret string) string {
	h := hmac.New(sha256.New, derivedKey(key, purpose))
	_, _ = h.Write([]byte(binding + "\x00" + secret))
	return hex.EncodeToString(h.Sum(nil))
}

func digest(ctx context.Context, purpose, binding, secret string) (string, error) {
	enc, err := crypt.From(ctx)
	if err != nil {
		return "", err
	}
	return digestWithKey(enc.Keys()[0], purpose, binding, secret), nil
}

func matches(ctx context.Context, purpose, binding, secret, expected string) bool {
	enc, err := crypt.From(ctx)
	if err != nil {
		return false
	}
	for _, key := range enc.Keys() {
		if hmac.Equal([]byte(digestWithKey(key, purpose, binding, secret)), []byte(expected)) {
			return true
		}
	}
	return false
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

func (s Settings) Configured() bool {
	return s.EmailVerification != "" || s.RememberDuration != 0 || s.MFA != "" || s.EmailFactor || s.Mail != nil ||
		s.RecoveryToken != "" || s.RecoveryEmail != "" || s.EmailDigits != 0 || s.Templates != nil
}

// WorkerSender resolves a deferred Laravel transport once, before claiming
// any mail. Host senders and ready clients pass through unchanged.
func WorkerSender(ctx context.Context, sender Sender) (Sender, error) {
	if deferred, ok := sender.(interface {
		PrepareAuthMail(ctx context.Context) (Sender, error)
	}); ok {
		return deferred.PrepareAuthMail(ctx)
	}
	return sender, nil
}

const (
	accountIDField = "account_id"
	attemptsField  = "attempts"
	payloadField   = "payload"
	secretField    = "secret"
	retryState     = "retry"

	// FactorTOTP selects an authenticator app.
	FactorTOTP = "totp"
	// FactorEmail selects a configured email factor.
	FactorEmail = "email"
)

const (
	digestField     = "digest"
	expiryField     = "expires_at"
	purposeField    = "purpose"
	deliveryIDField = "delivery_id"
	versionField    = "version"
	targetField     = "target"
	leaseField      = "lease"
)

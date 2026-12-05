// Package otp issues and consumes short-lived codes for host-owned actions.
package otp

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/mail"
	"strconv"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	lifetime      = 5 * time.Minute
	resendDelay   = time.Minute
	attemptLimit  = 5
	deliveryLimit = 3
)

var (
	// ErrInvalid means the submitted proof is unavailable for this action.
	ErrInvalid = errors.New("flint otp: invalid confirmation")
	// ErrLimited means a send budget or the resend cooldown is active.
	ErrLimited = errors.New("flint otp: delivery limit reached")
	// ErrTransaction means the caller used the wrong transaction or connection.
	ErrTransaction = errors.New("flint otp: incorrect transaction context")
)

// Outbox adds and supersedes deliveries inside the supplied database transaction.
// Implementations must persist encrypted messages and deliver only after commit.
type Outbox interface {
	Enqueue(ctx context.Context, message Message) (string, error)
	Cancel(ctx context.Context, deliveryID string) error
}

// Message is a transient confidential payload for the transactional outbox.
type Message struct {
	Channel, Recipient, Purpose, Code, Locale string
	ExpiresAt                                 time.Time
}

// Config identifies a host-owned namespace and storage installation.
type Config struct {
	Namespace, TablePrefix string
	Digits                 int
	Outbox                 Outbox
}

// Binding identifies the authenticated subject and the exact authorized action.
// The host computes ActionDigest from a canonical representation of all material
// action parameters, including the operation identity. Locale controls presentation.
type Binding struct {
	Subject, Recipient, Purpose, Locale string
	ActionDigest                        [sha256.Size]byte
}

// Challenge is the public metadata returned to the host after issuance.
type Challenge struct {
	ID        string
	Digits    int
	ExpiresAt time.Time
}

// Checked is an in-process verification result for a particular code generation.
// Pass it directly to Consume. Its zero value cannot authorize an action.
type Checked struct {
	service    *Service
	writer     *sql.DB
	id, slot   string
	generation int64
}

// Service owns one host namespace. Register it as a Laravel package once per
// table prefix to install the shared schema. Other namespaces that use the
// same prefix need a Service instance, but do not need package registration.
type Service struct {
	namespace, prefix string
	digits            int
	outbox            Outbox
	now               func() time.Time
}

// New constructs an OTP service. Digits defaults to six and also accepts eight.
// An empty TablePrefix uses the Flint default. For custom tables supply the
// same explicit prefix as the host's outbox installation.
func New(cfg Config) (*Service, error) {
	if !label(cfg.Namespace) || cfg.Outbox == nil {
		return nil, errors.New("flint otp: namespace and transactional outbox required")
	}
	if cfg.Digits == 0 {
		cfg.Digits = 6
	}
	if cfg.Digits != 6 && cfg.Digits != 8 {
		return nil, errors.New("flint otp: digits must be six or eight")
	}
	if cfg.TablePrefix == "" {
		cfg.TablePrefix = panelstore.DefaultPrefix
	}
	if err := panelstore.ValidatePrefix(cfg.TablePrefix); err != nil {
		return nil, err
	}
	return &Service{
		namespace: cfg.Namespace, prefix: cfg.TablePrefix, digits: cfg.Digits,
		outbox: cfg.Outbox, now: time.Now,
	}, nil
}

// Register installs the shared challenge and recipient-budget migrations in
// Laravel. Register exactly one Service for each table prefix in an application.
func (s *Service) Register(registrar *laravel.Registrar) error {
	registrar.Migrations(s.migrations()...)
	return nil
}

func label(value string) bool {
	return value != "" && len(value) <= 255 && strings.TrimSpace(value) == value && !strings.ContainsAny(value, "\r\n\x00")
}

func (s *Service) normalize(b Binding) (Binding, string, error) {
	b.Recipient = strings.ToLower(strings.TrimSpace(b.Recipient))
	parsed, err := mail.ParseAddress(b.Recipient)
	if err != nil || parsed.Name != "" || len(b.Recipient) > 254 || parsed.Address != b.Recipient ||
		strings.ContainsAny(b.Recipient, "\r\n\x00") ||
		!label(b.Subject) || !label(b.Purpose) || b.ActionDigest == ([sha256.Size]byte{}) {
		return Binding{}, "", ErrInvalid
	}
	sum := sha256.New()
	// All variable-length text fields exclude the separator. ActionDigest is fixed-width.
	for _, part := range []string{"flint/otp/binding/v1", s.namespace, b.Subject, "email", b.Recipient, b.Purpose} {
		_, _ = sum.Write([]byte(part + "\x00"))
	}
	_, _ = sum.Write(b.ActionDigest[:])
	return b, hex.EncodeToString(sum.Sum(nil)), nil
}

func generate(digits int) (string, error) {
	limit := int64(1_000_000)
	if digits == 8 {
		limit = 100_000_000
	}
	n, err := rand.Int(rand.Reader, big.NewInt(limit))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%0*d", digits, n.Int64()), nil
}

func codeDigest(key []byte, slot, challenge string, generation int64, code string) string {
	mac := hmac.New(sha256.New, key)
	value := strings.Join([]string{"flint/otp/code/v1", slot, challenge, strconv.FormatInt(generation, 10), code}, "\x00")
	_, _ = mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil))
}

func matches(keys [][]byte, slot string, row challengeRow, code string) bool {
	if len(code) != row.Digits || strings.Trim(code, "0123456789") != "" {
		return false
	}
	for _, key := range keys {
		digest := codeDigest(key, slot, row.ChallengeID, row.Generation, code)
		if hmac.Equal([]byte(digest), []byte(row.Digest)) {
			return true
		}
	}
	return false
}

// Verify checks the submitted code before the host's transaction begins.
// An incorrect guess is committed independently before ErrInvalid is returned.
func (s *Service) Verify(ctx context.Context, id string, binding Binding, code string) (Checked, error) {
	if db.InTransaction(ctx) {
		return Checked{}, ErrTransaction
	}
	_, slot, err := s.normalize(binding)
	if err != nil {
		return Checked{}, err
	}
	checked, err := db.TransactionValue(ctx, func(tx context.Context) (Checked, error) {
		row, err := s.live(tx, slot, id)
		if err != nil {
			return Checked{}, err
		}
		keys, err := crypt.From(tx)
		if err != nil {
			return Checked{}, err
		}
		if !matches(keys.Keys(), slot, row, code) {
			_, err = s.rows(tx).WhereEq("id", slot).Update(tx, db.Values{attemptsColumn: row.Attempts + 1})
			// A denial is returned only after this attempt commits.
			return Checked{}, err
		}
		return Checked{service: s, writer: db.From(tx).Pool(), id: id, slot: slot, generation: row.Generation}, nil
	})
	if err != nil {
		return Checked{}, err
	}
	if checked.service == nil {
		return Checked{}, ErrInvalid
	}
	return checked, nil
}

// Consume marks the checked generation used within the host's existing
// transaction. Rebuild binding from the authorized action's current data, then
// make the business change using the same tx. Rolling it back restores the code.
func (s *Service) Consume(tx context.Context, checked Checked, binding Binding) error {
	if !db.InTransaction(tx) {
		return ErrTransaction
	}
	if checked.service != s {
		return ErrInvalid
	}
	if checked.writer != db.From(tx).Pool() {
		return ErrTransaction
	}
	_, slot, err := s.normalize(binding)
	if err != nil || slot != checked.slot {
		return ErrInvalid
	}
	row, err := s.live(tx, slot, checked.id)
	if err != nil {
		return err
	}
	if row.Generation != checked.generation {
		return ErrInvalid
	}
	// A savepoint leaves the host's transaction consistent if its outbox adapter
	// fails after the proof update. Both writes use the existing writer.
	return db.Transaction(tx, func(inner context.Context) error {
		n, err := s.rows(inner).WhereEq("id", slot).WhereEq("generation", checked.generation).
			WhereEq("consumed", false).Update(inner, db.Values{"consumed": true, "digest": ""})
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrInvalid
		}
		return s.outbox.Cancel(panelstore.WithPrefix(inner, s.prefix), row.DeliveryID)
	})
}

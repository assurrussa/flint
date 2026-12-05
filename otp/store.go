package otp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	challengeTable = "otp_challenges"
	budgetTable    = "otp_budgets"
	expiryColumn   = "expires_at"
	attemptsColumn = "attempts"
)

type challengeRow struct {
	ChallengeID, Digest, DeliveryID string
	Attempts, Generation            int64
	Digits                          int
	ExpiresAt, LastSentAt           int64
	Consumed                        bool
}

func (row challengeRow) public() Challenge {
	return Challenge{ID: row.ChallengeID, Digits: row.Digits, ExpiresAt: time.UnixMilli(row.ExpiresAt).UTC()}
}

func (s *Service) migrations() []db.Migration {
	return []db.Migration{
		s.tableMigration("010200", challengeTable, "otp_chal_exp", func(t *schema.Blueprint) {
			t.String("id").Length(64).Primary()
			t.String("challenge_id").Length(64).Default("")
			t.String("digest").Length(64).Default("")
			t.String("delivery_id").Length(64).Default("")
			t.BigInteger("generation").Default(0)
			t.BigInteger(attemptsColumn).Default(0)
			t.Integer("digits").Default(0)
			t.BigInteger("last_sent_at").Default(0)
			t.BigInteger(expiryColumn).Default(0)
			t.Boolean("consumed").Default(false)
		}),
		s.tableMigration("010201", budgetTable, "otp_budget_exp", func(t *schema.Blueprint) {
			t.String("id").Length(64).Primary()
			t.BigInteger("sends").Default(0)
			t.BigInteger(expiryColumn).Default(0)
		}),
	}
}

func (s *Service) tableMigration(sequence, suffix, expiryIndex string, columns func(*schema.Blueprint)) db.Migration {
	table, index := s.prefix+suffix, s.prefix+expiryIndex
	return db.Migration{Name: "2026_12_05_" + sequence + "_" + table, Run: func(ctx context.Context) error {
		exists, err := schema.HasTable(ctx, table)
		if err != nil {
			return err
		}
		if !exists {
			if err := schema.Create(ctx, table, columns); err != nil {
				return err
			}
		}
		// MySQL can commit the table before creating its secondary index or
		// recording the migration. Resume either interrupted step.
		indexed, err := schema.HasIndex(ctx, table, index)
		if err != nil || indexed {
			return err
		}
		return schema.Alter(ctx, table, func(b *schema.Blueprint) {
			b.Index(expiryColumn).Name(index)
		})
	}}
}

func (s *Service) table(ctx context.Context, suffix string) *db.Query {
	return db.Table(s.prefix + suffix).On(db.From(ctx).Writer())
}

func (s *Service) rows(ctx context.Context) *db.Query { return s.table(ctx, challengeTable) }

func (s *Service) locked(ctx context.Context, slot string) (challengeRow, error) {
	row, err := s.rows(ctx).WhereEq("id", slot).LockForUpdate().First[challengeRow](ctx)
	if db.IsNotFound(err) {
		return challengeRow{}, ErrInvalid
	}
	return row, err
}

func (s *Service) live(ctx context.Context, slot, id string) (challengeRow, error) {
	row, err := s.locked(ctx, slot)
	if err != nil {
		return challengeRow{}, err
	}
	if id == "" || row.ChallengeID != id || row.Consumed || row.Attempts >= attemptLimit || row.ExpiresAt <= s.now().UnixMilli() {
		return challengeRow{}, ErrInvalid
	}
	return row, nil
}

// Issue queues the first delivery for an action. Repeating it within the
// original window returns the active challenge without sending another code.
func (s *Service) Issue(ctx context.Context, binding Binding) (Challenge, error) {
	binding, slot, err := s.normalize(binding)
	if err != nil {
		return Challenge{}, err
	}
	if err := s.Prune(ctx); err != nil {
		return Challenge{}, err
	}
	return db.TransactionValueWithAttempts(ctx, 3, func(tx context.Context) (Challenge, error) {
		_, err := s.rows(tx).InsertOrIgnore(tx, db.Values{"id": slot})
		if err != nil {
			return Challenge{}, err
		}
		row, err := s.locked(tx, slot)
		if err != nil {
			return Challenge{}, err
		}
		now := s.now()
		if row.ExpiresAt > now.UnixMilli() {
			if row.Consumed || row.Attempts >= attemptLimit {
				return Challenge{}, ErrInvalid
			}
			return row.public(), nil
		}
		row = challengeRow{ChallengeID: rand.Text(), Digits: s.digits, ExpiresAt: now.Add(lifetime).UnixMilli()}
		return s.deliver(tx, binding, slot, row)
	})
}

// Resend replaces the previous code, preserving its deadline, length and
// accumulated attempts. At most three deliveries are allowed within a window.
func (s *Service) Resend(ctx context.Context, id string, binding Binding) (Challenge, error) {
	binding, slot, err := s.normalize(binding)
	if err != nil {
		return Challenge{}, err
	}
	return db.TransactionValueWithAttempts(ctx, 3, func(tx context.Context) (Challenge, error) {
		row, err := s.live(tx, slot, id)
		if err != nil {
			return Challenge{}, err
		}
		now := s.now()
		if row.Generation >= deliveryLimit || now.Before(time.UnixMilli(row.LastSentAt).Add(resendDelay)) {
			return Challenge{}, ErrLimited
		}
		return s.deliver(tx, binding, slot, row)
	})
}

func (s *Service) deliver(tx context.Context, b Binding, slot string, row challengeRow) (Challenge, error) {
	if err := s.reserve(tx, b.Recipient); err != nil {
		return Challenge{}, err
	}
	now := s.now()
	if now.UnixMilli() >= row.ExpiresAt {
		return Challenge{}, ErrInvalid
	}
	keys, err := crypt.From(tx)
	if err != nil {
		return Challenge{}, err
	}
	code, err := generate(row.Digits)
	for err == nil && row.Generation != 0 && matches(keys.Keys(), slot, row, code) {
		code, err = generate(row.Digits)
	}
	if err != nil {
		return Challenge{}, err
	}
	tx = panelstore.WithPrefix(tx, s.prefix)
	if row.DeliveryID != "" {
		if err := s.outbox.Cancel(tx, row.DeliveryID); err != nil {
			return Challenge{}, err
		}
	}
	id, err := s.outbox.Enqueue(tx, Message{
		Channel: "email", Recipient: b.Recipient, Purpose: b.Purpose, Code: code, Locale: b.Locale, ExpiresAt: row.public().ExpiresAt,
	})
	if err != nil {
		return Challenge{}, err
	}
	if id == "" || len(id) > 64 {
		return Challenge{}, errors.New("flint otp: outbox returned an invalid delivery ID")
	}
	row.Generation++
	_, err = s.rows(tx).WhereEq("id", slot).Update(tx, db.Values{
		"challenge_id": row.ChallengeID, "generation": row.Generation, "digits": row.Digits, "last_sent_at": now.UnixMilli(),
		attemptsColumn: row.Attempts, expiryColumn: row.ExpiresAt, "consumed": false, "delivery_id": id,
		"digest": codeDigest(keys.Keys()[0], slot, row.ChallengeID, row.Generation, code),
	})
	return row.public(), err
}

func (s *Service) reserve(tx context.Context, recipient string) error {
	// All purposes and host subjects in this installation share one budget for the recipient.
	sum := sha256.Sum256([]byte("flint/otp/email/v1\x00" + recipient))
	id := hex.EncodeToString(sum[:])
	table := s.table(tx, budgetTable)
	if _, err := table.InsertOrIgnore(tx, db.Values{"id": id}); err != nil {
		return err
	}
	budget, err := table.WhereEq("id", id).LockForUpdate().First[struct{ Sends, ExpiresAt int64 }](tx)
	if err != nil {
		return err
	}
	now := s.now()
	if budget.ExpiresAt <= now.UnixMilli() {
		budget.Sends, budget.ExpiresAt = 0, now.Add(lifetime).UnixMilli()
	}
	if budget.Sends >= deliveryLimit {
		return ErrLimited
	}
	_, err = table.WhereEq("id", id).Update(tx, db.Values{"sends": budget.Sends + 1, expiryColumn: budget.ExpiresAt})
	return err
}

// Prune removes one bounded batch of expired challenges and recipient budgets.
// Issue calls it automatically. Hosts can also schedule it during idle periods.
func (s *Service) Prune(ctx context.Context) error {
	now := s.now().UnixMilli()
	for _, suffix := range []string{challengeTable, budgetTable} {
		table := s.table(ctx, suffix)
		rows, err := table.Select("id").WhereLe(expiryColumn, now).OrderBy(expiryColumn).OrderBy("id").
			Limit(100).Get[struct{ ID string }](ctx)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			continue
		}
		ids := make([]string, len(rows))
		for i, row := range rows {
			ids[i] = row.ID
		}
		if _, err := table.WhereIn("id", ids).WhereLe(expiryColumn, now).Delete(ctx); err != nil {
			return err
		}
	}
	return nil
}

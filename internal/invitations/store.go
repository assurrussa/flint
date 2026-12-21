// Package invitations stores the independent panel's invitation lifecycle.
package invitations

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/internal/rbacsql"
	"github.com/assurrussa/flint/workflows/admininvite"
)

const (
	deliveryID = "delivery_id"
	table      = "admin_invites"
	lifetime   = 24 * time.Hour
)

var (
	ErrUnavailable = errors.New("flint: invitation is unavailable")
	ErrDuplicate   = errors.New("flint: that address already has an account or pending invitation")
	ErrPassword    = errors.New("flint: invalid invitation password")
	ErrEmail       = errors.New("flint: enter a valid email address")
)

type Service struct {
	Prefix    string
	AcceptURL url.URL
	Mail      adminauth.Settings
}

type Record struct {
	ID, Email, Language, Brand, DeliveryID string
	OwnerID, ExpiresAt                     int64
	Status                                 admininvite.Status
	Started                                bool
}

func Migration() db.Migration {
	return db.Migration{Name: "2026_12_06_010001_flint_admin_invites", Run: func(ctx context.Context) error {
		name := panelstore.Table(ctx, table)
		exists, err := schema.HasTable(ctx, name)
		if err != nil || exists {
			return err
		}
		return schema.Create(ctx, name, func(t *schema.Blueprint) {
			t.String("id").Length(32).Primary()
			t.String("email").Length(254)
			t.String("language").Length(8)
			t.String("brand")
			t.BigInteger("owner_id")
			t.BigInteger("expires_at")
			t.String("status").Length(16)
			t.String(deliveryID).Length(64)
			t.Boolean("started")
		})
	}}
}

func terminal(status admininvite.Status) db.Values {
	return db.Values{"status": string(status), "email": "", "brand": "", "language": ""}
}

func rows(ctx context.Context) *db.Query {
	return db.Table(panelstore.Table(ctx, table)).On(db.From(ctx).Writer())
}

func record(ctx context.Context, id string) (Record, error) {
	return rows(ctx).WhereEq("id", id).First[Record](ctx)
}

func validID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for _, c := range id {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func (s *Service) Issue(ctx context.Context, owner int64, rawEmail, language, brand string) (admininvite.Invitation, error) {
	email, valid := adminauth.NormalizeAdminEmail(rawEmail)
	if !valid {
		return admininvite.Invitation{}, ErrEmail
	}
	ctx = adminauth.WithOperation(panelstore.WithPrefix(ctx, s.Prefix))
	return db.TransactionValue(ctx, func(ctx context.Context) (admininvite.Invitation, error) {
		if err := rbacsql.LockInvitationOwner(ctx, owner); err != nil {
			return admininvite.Invitation{}, err
		}
		now := date.Now(ctx)
		exists, err := rbacsql.AdminEmailExists(ctx, email)
		if err != nil {
			return admininvite.Invitation{}, err
		}
		if exists {
			return admininvite.Invitation{}, ErrDuplicate
		}
		exists, err = rows(ctx).WhereEq("email", email).WhereEq("status", string(admininvite.Pending)).
			WhereGt("expires_at", now.Unix()).Exists(ctx)
		if err != nil {
			return admininvite.Invitation{}, err
		}
		if exists {
			return admininvite.Invitation{}, ErrDuplicate
		}
		var entropy [16]byte
		if _, err := rand.Read(entropy[:]); err != nil {
			return admininvite.Invitation{}, err
		}
		invite := admininvite.Invitation{ID: hex.EncodeToString(entropy[:]), ExpiresAt: now.Add(lifetime).Truncate(time.Second)}
		err = rows(ctx).Insert(ctx, db.Values{
			"id": invite.ID, "email": email, "owner_id": owner, "language": language, "brand": brand,
			"expires_at": invite.ExpiresAt.Unix(), "status": string(admininvite.Pending), deliveryID: "", "started": false,
		})
		if err == nil {
			err = adminauth.Audit(ctx, owner, "admin.invite.issue", "succeeded")
		}
		return invite, err
	})
}

// Start keeps the durable application row recoverable if workflow dispatch fails.
func (s *Service) Start(ctx context.Context, invite admininvite.Invitation) error {
	ctx = panelstore.WithPrefix(ctx, s.Prefix)
	started, err := admininvite.Start(ctx, invite)
	if started.ID == "" {
		return err
	}
	// A queue error after Create still leaves a real native run. Never start
	// another one to repair a missing advance.
	return errors.Join(err, s.markStarted(ctx, invite.ID))
}

func (s *Service) markStarted(ctx context.Context, id string) error {
	_, err := rows(ctx).WhereEq("id", id).WhereEq("started", false).Update(ctx, db.Values{"started": true})
	return err
}

func (s *Service) Recover(ctx context.Context) error {
	ctx = panelstore.WithPrefix(ctx, s.Prefix)
	now := date.Now(ctx).Unix()
	if _, err := rows(ctx).WhereEq("status", string(admininvite.Pending)).
		WhereLe("expires_at", now).Update(ctx, terminal(admininvite.Expired)); err != nil {
		return err
	}
	pending, err := recoverable(ctx).Exists(ctx)
	if err != nil || !pending {
		return err
	}
	history, err := loadRecoveryHistory(ctx)
	if err != nil {
		return err
	}
	batch, err := history.candidates(ctx).Select("id").OrderBy("expires_at").OrderBy("id").Limit(50).Get[Record](ctx)
	if err != nil {
		return err
	}
	var failed error
	for _, row := range batch {
		if err := s.dispatchMissing(ctx, row.ID, history, true); !errors.Is(err, ErrUnavailable) {
			failed = errors.Join(failed, err)
		}
	}
	// A labelled run can exist even when the legacy history no longer goes
	// back as far as the invitation. Try exact reconciliation for a separate
	// bounded slice; these rows cannot start a new run or block newer ones.
	if !history.cutoff.IsZero() {
		older, err := recoverable(ctx).WhereLe("expires_at", history.cutoff.Add(lifetime).Unix()).
			Select("id").OrderByDesc("expires_at").OrderBy("id").Limit(50).Get[Record](ctx)
		if err != nil {
			return errors.Join(failed, err)
		}
		for _, row := range older {
			if err := s.dispatchMissing(ctx, row.ID, history, true); !errors.Is(err, ErrUnavailable) {
				failed = errors.Join(failed, err)
			}
		}
	}
	return failed
}

func (s *Service) pending(ctx context.Context, id, proof string) (Record, error) {
	if !validID(id) || !adminauth.ValidInvitationProof(ctx, s.Prefix, id, proof) {
		return Record{}, ErrUnavailable
	}
	row, err := record(ctx, id)
	if db.IsNotFound(err) || err == nil && (row.Status != admininvite.Pending || date.Now(ctx).Unix() >= row.ExpiresAt) {
		return Record{}, ErrUnavailable
	}
	return row, err
}

func (s *Service) Accept(ctx context.Context, id, proof, password string) (uint64, error) {
	ctx = adminauth.WithOperation(panelstore.WithPrefix(ctx, s.Prefix))
	row, err := s.pending(ctx, id, proof)
	if err != nil {
		return 0, err
	}
	if err := adminauth.CheckProvisioningPassword(password); err != nil {
		return 0, ErrPassword
	}
	_, digest, err := adminauth.PrepareAdminCredentials(ctx, row.Email, password)
	if err != nil {
		return 0, err
	}
	return db.TransactionValue(ctx, func(ctx context.Context) (uint64, error) {
		if err := rbacsql.LockInvitationOwner(ctx, row.OwnerID); err != nil {
			return 0, err
		}
		n, err := rows(ctx).WhereEq("id", id).WhereEq("status", string(admininvite.Pending)).
			WhereGt("expires_at", date.Now(ctx).Unix()).Update(ctx, terminal(admininvite.Accepted))
		if err != nil {
			return 0, err
		}
		if n != 1 {
			return 0, ErrUnavailable
		}
		generation, err := rbacsql.InsertInvitedAdmin(ctx, row.Email, digest, func(ctx context.Context, id int64) error {
			if err := adminauth.RecordEmailPolicy(ctx, id, s.Mail.EmailVerification, row.Email); err != nil {
				return err
			}
			return adminauth.Audit(ctx, id, "admin.invite.accept", "succeeded")
		})
		if rbacsql.AdminEmailInUse(err) {
			return 0, ErrUnavailable
		}
		if err != nil {
			return 0, err
		}
		current, err := record(ctx, row.ID)
		if err != nil {
			return 0, err
		}
		return generation, adminauth.CancelDelivery(ctx, current.DeliveryID)
	})
}

func (s *Service) QueueDelivery(ctx context.Context, delivery admininvite.Delivery) error {
	ctx = adminauth.WithOperation(panelstore.WithPrefix(ctx, s.Prefix))
	id := delivery.ID
	observed, err := record(ctx, id)
	if err != nil || observed.Status != admininvite.Pending || observed.DeliveryID != "" {
		return err
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := rbacsql.LockInvitationOwner(ctx, observed.OwnerID); errors.Is(err, rbac.ErrDenied) {
			_, err = rows(ctx).WhereEq("id", id).WhereEq("status", string(admininvite.Pending)).
				Update(ctx, terminal(admininvite.Revoked))
			return err
		} else if err != nil {
			return err
		}
		// The catalog lock fences its membership mutations. The invitation
		// claim and the encrypted outbox row commit together.
		claim := rows(ctx).WhereEq("id", id).WhereEq("status", string(admininvite.Pending)).
			WhereEq(deliveryID, "").WhereGt("expires_at", date.Now(ctx).Unix())
		n, err := claim.Update(ctx, db.Values{deliveryID: "claim"})
		if err != nil || n == 0 {
			return err
		}
		proof, err := adminauth.InvitationProof(ctx, s.Prefix, id)
		if err != nil {
			return err
		}
		link := s.AcceptURL
		link.Path += "/" + id
		link.Fragment = "proof=" + proof
		ctx = adminauth.WithMailPresentation(ctx, observed.Language, observed.Brand)
		messageID, err := adminauth.EnqueueTemplate(ctx, s.Mail, observed.Email, adminauth.InvitationMailEvent, "admin_invite",
			adminauth.MailData{Link: link.String()}, true, time.Unix(observed.ExpiresAt, 0))
		if err != nil {
			return err
		}
		if messageID == "" {
			return errors.New("flint: invitation delivery was not queued")
		}
		_, err = rows(ctx).WhereEq("id", id).Update(ctx, db.Values{deliveryID: messageID})
		return err
	})
}

func (s *Service) Settle(ctx context.Context, invite admininvite.Invitation) (admininvite.Status, error) {
	ctx = panelstore.WithPrefix(ctx, s.Prefix)
	if _, err := rows(ctx).WhereEq("id", invite.ID).WhereEq("status", string(admininvite.Pending)).
		WhereLe("expires_at", date.Now(ctx).Unix()).Update(ctx, terminal(admininvite.Expired)); err != nil {
		return "", err
	}
	row, err := record(ctx, invite.ID)
	return row.Status, err
}

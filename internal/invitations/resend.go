package invitations

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/internal/rbacsql"
	"github.com/assurrussa/flint/workflows/admininvite"
)

const (
	resendAuditAction  = "admin.invite.resend"
	resendAuditOutcome = "queued"
)

// ErrResendPending means another delivery is still pending or recently claimed.
var ErrResendPending = errors.New("flint: invitation delivery is still pending or cooling down")

func resendable(ctx context.Context) *db.Query {
	return rows(ctx).WhereEq("status", string(admininvite.Pending)).
		WhereGt("expires_at", date.Now(ctx).Unix()).WhereNe(deliveryID, "")
}

// ResendCandidates lists active invitations that already entered the mail
// outbox. The owner-only mutation separately checks live delivery state.
func (s *Service) ResendCandidates(ctx context.Context) ([]RecoveryCandidate, error) {
	ctx = panelstore.WithPrefix(ctx, s.Prefix)
	return resendable(ctx).Select("id", "email", "expires_at").
		OrderBy("expires_at").OrderBy("id").Limit(recoveryCandidatesLimit).Get[RecoveryCandidate](ctx)
}

// Resend queues the existing link without creating another invitation or
// workflow, and keeps the automatic delivery guard set.
func (s *Service) Resend(ctx context.Context, actor int64, id string) error {
	if actor <= 0 || !validID(id) {
		return ErrUnavailable
	}
	ctx = adminauth.WithOperation(panelstore.WithPrefix(ctx, s.Prefix))
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := rbacsql.LockInvitationOwner(ctx, actor); err != nil {
			return unavailableResend(err)
		}
		row, err := resendable(ctx).WhereEq("id", id).LockForUpdate().First[Record](ctx)
		if db.IsNotFound(err) {
			return ErrUnavailable
		}
		if err != nil {
			return err
		}
		if row.OwnerID != actor {
			if err := rbacsql.LockInvitationOwner(ctx, row.OwnerID); err != nil {
				return unavailableResend(err)
			}
		}
		return s.resendDelivery(ctx, actor, row)
	})
	if err == nil {
		adminauth.LogSecurity(ctx, resendAuditAction, resendAuditOutcome, slog.String("invitation_id", id))
	}
	return err
}

func unavailableResend(err error) error {
	if errors.Is(err, rbac.ErrDenied) {
		return ErrUnavailable
	}
	return err
}

func (s *Service) resendDelivery(ctx context.Context, actor int64, row Record) error {
	pending, err := adminauth.DeliveryPendingOrCooling(ctx, row.DeliveryID)
	if err != nil {
		return err
	}
	if pending {
		return ErrResendPending
	}
	proof, err := adminauth.InvitationProof(ctx, s.Prefix, row.ID)
	if err != nil {
		return err
	}
	link := s.AcceptURL
	link.Path += "/" + row.ID
	link.Fragment = "proof=" + proof
	ctx = adminauth.WithMailPresentation(ctx, row.Language, row.Brand)
	id, err := adminauth.EnqueueTemplate(ctx, s.Mail, row.Email, adminauth.InvitationMailEvent, "admin_invite",
		adminauth.MailData{Link: link.String()}, true, time.Unix(row.ExpiresAt, 0))
	if err != nil {
		return err
	}
	if id == "" {
		return errors.New("flint: invitation delivery was not queued")
	}
	// Only one pending Flint outbox entry can be live. Keep its ID on the invitation
	// so acceptance cancels it and automatic recovery cannot enqueue another.
	n, err := resendable(ctx).WhereEq("id", row.ID).WhereEq(deliveryID, row.DeliveryID).
		Update(ctx, db.Values{deliveryID: id})
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrUnavailable
	}
	return adminauth.Audit(ctx, actor, resendAuditAction, resendAuditOutcome)
}

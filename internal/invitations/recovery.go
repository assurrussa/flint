package invitations

import (
	"context"
	"log/slog"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/workflows/admininvite"
)

const (
	recoveryAuditAction     = "admin.invite.recover"
	recoveryAuditOutcome    = "requested"
	recoveryCandidatesLimit = 20
	recoveryHistoryLimit    = 500
)

type RecoveryCandidate struct {
	ID, Email string
	ExpiresAt int64
}

func recoverable(ctx context.Context) *db.Query {
	return rows(ctx).WhereEq("status", string(admininvite.Pending)).WhereEq("started", false).
		WhereGt("expires_at", date.Now(ctx).Unix())
}

type recoveryHistory struct {
	existing map[string]bool
	cutoff   time.Time
}

func loadRecoveryHistory(ctx context.Context) (recoveryHistory, error) {
	existing, cutoff, err := admininvite.RecentInvitations(ctx, recoveryHistoryLimit)
	return recoveryHistory{existing: existing, cutoff: cutoff}, err
}

// candidates prioritizes rows for which bounded legacy history can prove a
// run is absent. Older rows are handled separately by the scheduler and
// are never allowed to fill the dispatchable batch or the UI list.
func (h recoveryHistory) candidates(ctx context.Context) *db.Query {
	query := recoverable(ctx)
	if !h.cutoff.IsZero() {
		query = query.WhereGt("expires_at", h.cutoff.Add(lifetime).Unix())
	}
	return query
}

func (h recoveryHistory) lookup(ctx context.Context, candidate RecoveryCandidate) (present, safe bool, err error) {
	if h.existing[candidate.ID] {
		return true, false, nil
	}
	present, err = admininvite.HasInvitationRun(ctx, candidate.ID)
	// The invitation expiry is immutable and captured when issued.
	issued := time.Unix(candidate.ExpiresAt, 0).Add(-lifetime)
	return present, !present && err == nil && (h.cutoff.IsZero() || issued.After(h.cutoff)), err
}

func (s *Service) RecoveryCandidates(ctx context.Context) ([]RecoveryCandidate, error) {
	ctx = panelstore.WithPrefix(ctx, s.Prefix)
	history, err := loadRecoveryHistory(ctx)
	if err != nil {
		return nil, err
	}
	candidates, err := history.candidates(ctx).Select("id", "email", "expires_at").
		OrderBy("expires_at").OrderBy("id").Limit(recoveryCandidatesLimit * 5).Get[RecoveryCandidate](ctx)
	if err != nil {
		return nil, err
	}
	eligible := candidates[:0]
	for _, candidate := range candidates {
		_, safe, err := history.lookup(ctx, candidate)
		if err != nil {
			return nil, err
		}
		if safe {
			eligible = append(eligible, candidate)
			if len(eligible) == recoveryCandidatesLimit {
				break
			}
		}
	}
	return eligible, nil
}

// RecoverOne audits the authorized manual request before dispatching. Laravel
// creates and schedules the run after commit; the scheduler reconciles failed
// dispatches and interrupted native scheduling.
func (s *Service) RecoverOne(ctx context.Context, actor int64, id string) error {
	if actor <= 0 || !validID(id) {
		return ErrUnavailable
	}
	ctx = adminauth.WithOperation(panelstore.WithPrefix(ctx, s.Prefix))
	// The native workflow store reads through its own writer handle. Do not
	// hold the invitation transaction while it acquires a pool connection.
	query := recoverable(ctx).WhereEq("id", id).Select("id", "expires_at")
	candidate, err := query.First[RecoveryCandidate](ctx)
	if db.IsNotFound(err) {
		return ErrUnavailable
	}
	if err != nil {
		return err
	}
	history, err := loadRecoveryHistory(ctx)
	if err != nil {
		return err
	}
	_, safe, err := history.lookup(ctx, candidate)
	if err != nil {
		return err
	}
	if !safe {
		return ErrUnavailable
	}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		_, err := recoverable(ctx).WhereEq("id", candidate.ID).Select("id").
			LockForUpdate().First[RecoveryCandidate](ctx)
		if db.IsNotFound(err) {
			return ErrUnavailable
		}
		if err != nil {
			return err
		}
		return adminauth.Audit(ctx, actor, recoveryAuditAction, recoveryAuditOutcome)
	})
	if err != nil {
		return err
	}
	adminauth.LogSecurity(ctx, recoveryAuditAction, recoveryAuditOutcome, slog.String("invitation_id", id))
	history, err = loadRecoveryHistory(ctx)
	if err != nil {
		return err
	}
	return s.dispatchMissing(ctx, id, history, false)
}

func (s *Service) dispatchMissing(ctx context.Context, id string, history recoveryHistory, scheduled bool) error {
	current, err := recoverable(ctx).WhereEq("id", id).Select("id", "expires_at").First[RecoveryCandidate](ctx)
	if db.IsNotFound(err) {
		return ErrUnavailable
	}
	if err != nil {
		return err
	}
	present, safe, err := history.lookup(ctx, current)
	if err != nil {
		return err
	}
	if present && scheduled {
		// Laravel owns the existing run. Its ordinary workflow:recover command
		// addresses the case where the first queue dispatch did not occur.
		return s.markStarted(ctx, current.ID)
	}
	if !safe {
		return ErrUnavailable
	}
	return s.Start(ctx, admininvite.Invitation{ID: current.ID, ExpiresAt: time.Unix(current.ExpiresAt, 0)})
}

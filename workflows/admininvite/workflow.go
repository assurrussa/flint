// Package admininvite connects a host-owned administrator invitation to the
// native Laravel Go workflow engine. It owns no routes, accounts, access
// rules, or notification transport.
package admininvite

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/workflow"
)

const (
	workflowName        = "flint.admin-invitation.v1"
	invitationAttribute = "flint_invitation"
)

var (
	invitationID = regexp.MustCompile(`^[A-Za-z0-9_-]{16,96}$`)

	// ErrInvalidInvitation means a run cannot start with the given ID or deadline.
	ErrInvalidInvitation = errors.New("administrator invitation requires a valid ID and future deadline")
	// ErrInvalidStatus protects the workflow boundary from a nonterminal domain result.
	ErrInvalidStatus = errors.New("administrator invitation did not reach a terminal state")
)

// Status is the state confirmed by the host's invitation store.
type Status string

const (
	Pending  Status = "pending"
	Accepted Status = "accepted"
	Expired  Status = "expired"
	Revoked  Status = "revoked"
)

// Invitation identifies an already committed invitation. ID is an opaque,
// globally unique identifier, not a password, proof, or email address. The
// persisted expiry must be immutable and use the application clock.
type Invitation struct {
	ID        string    `json:"id"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// Delivery identifies a durable notification handoff. DeduplicationKey
// remains stable across retries and separate runs for this invitation.
type Delivery struct {
	Invitation
	DeduplicationKey string
}

// Lifecycle is the application's invitation domain. The workflow never trusts
// its resume signal as proof or creates an account on its own.
type Lifecycle interface {
	// QueueDelivery must durably enqueue delivery at most once per key and
	// do nothing for a revoked, accepted, or expired invitation.
	QueueDelivery(ctx context.Context, delivery Delivery) error
	// Settle re-reads the committed domain state and atomically expires a
	// pending invitation only when its deadline is reached. It must return
	// the canonical state (including Pending before the deadline) and be idempotent.
	Settle(ctx context.Context, invitation Invitation) (Status, error)
}

// Package registers the optional workflow and its host-provided lifecycle.
type Package struct{ lifecycle Lifecycle }

// New creates an optional package. Add it to laravel.Options.Packages.
func New(lifecycle Lifecycle) *Package { return &Package{lifecycle: lifecycle} }

// Register binds the lifecycle and workflow through the native registrar.
func (p *Package) Register(app *laravel.Registrar) error {
	if p == nil || p.lifecycle == nil {
		return errors.New("administrator invitations require a lifecycle")
	}
	cfg := app.Config()
	driver := cfg.Queue.Connections[cfg.Queue.Default].Driver
	if driver == "sync" || driver == "discard" {
		return errors.New("administrator invitations require a queue that can delay jobs")
	}
	app.Services(p)
	app.Workflows(invitationRun{})
	return nil
}

// Start schedules a run for a persisted invitation. The application controls
// who may issue an invitation and must not treat a run as an access grant.
func Start(ctx context.Context, invitation Invitation) (workflow.Started, error) {
	if !invitationID.MatchString(invitation.ID) || !invitation.ExpiresAt.After(date.Now(ctx)) {
		return workflow.Started{}, ErrInvalidInvitation
	}
	return workflow.ClaimToken(resumeToken(invitation.ID)).
		Attribute(invitationAttribute, workflowKey(invitation.ID)).
		StartOnce(ctx, workflowKey(invitation.ID), invitationRun{Invitation: invitation})
}

// HasInvitationRun looks up a run carrying the current opaque identity label,
// including terminal runs. Legacy runs require RecentInvitations as a fallback.
func HasInvitationRun(ctx context.Context, id string) (bool, error) {
	runs, err := workflow.From(ctx).Store().List(ctx, workflow.Filter{
		Workflow: workflowName, Attributes: map[string]string{invitationAttribute: workflowKey(id)}, Limit: 1,
	})
	return len(runs) != 0, err
}

// RecentInvitations returns identities from the newest native invitation runs.
// Its caller must fail closed when this bounded history does not cover a candidate.
func RecentInvitations(ctx context.Context, limit int) (map[string]bool, time.Time, error) {
	runs, err := workflow.From(ctx).Store().List(ctx, workflow.Filter{Workflow: workflowName, Limit: limit})
	if err != nil {
		return nil, time.Time{}, err
	}
	ids := make(map[string]bool, len(runs))
	for _, run := range runs {
		var input invitationRun
		if err := json.Unmarshal([]byte(run.Input), &input); err != nil || !invitationID.MatchString(input.ID) {
			return nil, time.Time{}, errors.New("administrator invitation workflow history is unavailable")
		}
		ids[input.ID] = true
	}
	var cutoff time.Time
	if len(runs) == limit {
		cutoff = runs[len(runs)-1].CreatedAt
	}
	return ids, cutoff, nil
}

// NotifyDecided wakes a workflow after the application commits verified
// acceptance or revocation. This is a trusted server hook, not a browser
// credential or an HTTP handler. The run reads the authoritative state again.
func NotifyDecided(ctx context.Context, id string) (workflow.Resumed, error) {
	if !invitationID.MatchString(id) {
		return "", ErrInvalidInvitation
	}
	return workflow.Resume(ctx, resumeToken(id), true)
}

func workflowKey(id string) string {
	// Exact identity even when native workflow tables use case-insensitive collation.
	digest := sha256.Sum256([]byte(id))
	return workflowName + ":" + hex.EncodeToString(digest[:])
}

func resumeToken(id string) workflow.Token[bool] {
	return workflow.Token[bool](workflowKey(id) + ":decided")
}

type invitationRun struct{ Invitation }

func (invitationRun) WorkflowName() string { return workflowName }

func (i invitationRun) Handle(run *workflow.Run) (Status, error) {
	if err := run.Do("queue delivery", i.queueDelivery); err != nil {
		return "", err
	}
	inbox := run.Inbox(resumeToken(i.ID))
	for check := 1; ; check++ {
		// Laravel journals the absolute wake time when it first enters the
		// wait. Recompute this argument on restart so a crash before that
		// journal write cannot extend the invitation's deadline.
		remaining := i.ExpiresAt.Sub(date.Now(run.Context))
		_, signalled, err := inbox.NextWithin(remaining)
		if err != nil {
			return "", err
		}

		status, err := run.Step(fmt.Sprintf("settle invitation %d", check), i.settle)
		if err != nil || status != Pending {
			return status, err
		}
		if !signalled {
			return "", ErrInvalidStatus
		}
		// An early or redundant wake cannot approve an invitation. Wait
		// again using the remaining time read from the application clock.
	}
}

func (i invitationRun) queueDelivery(ctx context.Context) error {
	if i.remainingNow(ctx) <= 0 {
		return nil
	}
	return laravel.ServicesOf[*Package](ctx).lifecycle.QueueDelivery(ctx, Delivery{
		Invitation: i.Invitation, DeduplicationKey: workflowKey(i.ID) + ":deliver",
	})
}

func (i invitationRun) remainingNow(ctx context.Context) time.Duration {
	return i.ExpiresAt.Sub(date.Now(ctx))
}

func (i invitationRun) settle(ctx context.Context) (Status, error) {
	status, err := laravel.ServicesOf[*Package](ctx).lifecycle.Settle(ctx, i.Invitation)
	if err != nil {
		return "", err
	}
	switch status {
	case Pending, Accepted, Expired, Revoked:
		return status, nil
	default:
		return "", ErrInvalidStatus
	}
}

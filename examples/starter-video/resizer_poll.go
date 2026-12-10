package main

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	clientresizer "github.com/assurrussa/gouploads/domain/files/service/client_resizer"
	"github.com/assurrussa/outbox/outbox"
)

const resizePollJob = "starter.media.poll"

type resizePollTicket struct {
	resizeTicket
	ReadyAt  time.Time `json:"readyAt"`
	Deadline time.Time `json:"deadline"`
}

// Persist the continuation before acknowledging admission. The deduplication
// key lets the same remote admission be replayed after an uncertain SQL result.
func enqueueResizePoll(ctx context.Context, worker *outbox.Service, ticket resizePollTicket) error {
	if ticket.ReadyAt.IsZero() || !ticket.ReadyAt.Before(ticket.Deadline) {
		return errors.New("invalid media poll schedule")
	}
	ticket.ReadyAt = ticket.ReadyAt.UTC()
	ticket.Deadline = ticket.Deadline.UTC()
	payload, err := json.Marshal(ticket)
	if err != nil {
		return err
	}
	_, err = worker.PutVersionedUnique(ctx, resizePollJob+":"+ticket.IdempotencyKey,
		resizePollJob, outbox.DefaultSchemaVersion, string(payload), ticket.ReadyAt)
	return err
}

type resizePoll struct {
	outbox.DefaultJob
	client *clientresizer.Service
	save   func(context.Context, resizeTicket, clientresizer.JobArtifact) error
	failed func(context.Context, resizeTicket) error
}

func (*resizePoll) Name() string { return resizePollJob }

// Leave room for the bounded artifact transfer plus the Laravel disk write.
func (*resizePoll) ExecutionTimeout() time.Duration { return 2 * time.Minute }

// Handle does one bounded status GET; a queued or running job releases its lease
// without consuming a retry. The upload worker can continue finalizing other
// files while the external processor works.
func (p *resizePoll) Handle(ctx context.Context, payload string) error {
	var ticket resizePollTicket
	if err := json.Unmarshal([]byte(payload), &ticket); err != nil || ticket.FileID <= 0 ||
		ticket.Job.IsZero() || ticket.Deadline.IsZero() || ticket.IdempotencyKey == "" || ticket.Profile == "" {
		return errors.New("invalid media poll ticket")
	}
	now := time.Now()
	if !now.Before(ticket.Deadline) {
		return p.failed(ctx, ticket.resizeTicket)
	}
	result, err := p.client.GetJob(ctx, clientresizer.JobRequest{TypeMedia: ticket.MediaType, JobID: ticket.Job})
	if err != nil {
		return err
	}
	if result.JobID != ticket.Job || result.IdempotencyKey != ticket.IdempotencyKey {
		return errors.New("media processing response identity mismatch")
	}
	switch result.Status {
	case "done":
		for _, artifact := range result.Artifacts {
			if artifact.Preset == ticket.Profile && artifact.URL != "" {
				return p.save(ctx, ticket.resizeTicket, artifact)
			}
		}
		return p.failed(ctx, ticket.resizeTicket)
	case "failed", "cancelled":
		return p.failed(ctx, ticket.resizeTicket)
	case "queued", "processing", "running":
		return outbox.DeferAt(errors.New("media job is not ready"), earlierTime(now.Add(2*time.Second), ticket.Deadline))
	default:
		return errors.New("unknown media processing status")
	}
}

func earlierTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

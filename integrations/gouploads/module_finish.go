package gouploads

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/assurrussa/gouploads/host"
	"github.com/assurrussa/outbox/outbox"
	"github.com/google/uuid"
	"go.laravel.com/db"
)

// Last-byte acknowledgement and the SQL outbox cannot be committed together.
// Queue the recovery intent first. A worker observing an incomplete PATCH
// postpones the job; an accepted final PATCH always has a durable consumer.
const (
	finishJobName    = "flint.gouploads.finish"
	finishTimeFormat = "2006-01-02T15:04:05.000000000Z"
)

type finishTicket struct {
	// Fixed-width UTC timestamp first. The spool cleaner can find the oldest
	// outstanding session using the same ordering on all three databases.
	Created string `json:"created"`
	Session string `json:"session"`
}

type finishingStore struct {
	verifiedTusStore
	jobs    outbox.UniqueVersionedPutter
	runtime *moduleRuntime
}

func (s finishingStore) Create(ctx context.Context, in host.TusCreateRequest) (host.TusSession, error) {
	metadata := make(map[string]string, len(in.Metadata))
	maps.Copy(metadata, in.Metadata)
	in.Metadata = metadata
	delete(in.Metadata, ownedDestination)
	v := s.runtime
	v.configureProcessingChoice(ctx, in)
	if v.owner.options.OwnUnclaimedOriginals && in.Metadata[metadataContext] == v.owner.strategy() {
		kind := host.ObjectType(in.Metadata["entity_type"])
		if _, ok := v.targets[kind]; ok {
			in.Metadata[ownedDestination] = v.final.finals[kind].identity
		}
	}
	return s.verifiedTusStore.Create(ctx, in)
}

func (s finishingStore) Complete(ctx context.Context, id string) (host.TusCompleteResult, error) {
	session, err := s.Get(ctx, id)
	if err != nil {
		return host.TusCompleteResult{}, err
	}
	return s.complete(ctx, session)
}

func (s finishingStore) complete(ctx context.Context, session host.TusSession) (host.TusCompleteResult, error) {
	result, err := s.verifiedTusStore.Complete(ctx, session.ID)
	if err != nil || session.Metadata[processingChoiceMetadata] != processingSelected || result.MimeType != mimeMP4 {
		return result, err
	}
	// Both the native HTTP completion and the worker persist the choice
	// before UploadReader can return a committed file ID or publish its job.
	if err := s.runtime.recordProcessingChoice(ctx, result.FinalizationKey); err != nil {
		return host.TusCompleteResult{}, errors.Join(err, result.Reader.Close())
	}
	return result, nil
}

func (s finishingStore) Append(ctx context.Context, id string, offset int64, chunk []byte, mime string) (int64, error) {
	session, err := s.Get(ctx, id)
	if err != nil {
		return 0, err
	}
	if session.Offset == offset && len(chunk) > 0 && int64(len(chunk)) == session.UploadLength-offset {
		data, err := json.Marshal(finishTicket{session.CreatedAt.UTC().Format(finishTimeFormat), session.ID})
		if err != nil {
			return offset, err
		}
		// Use the same ready time on replay to match the Outbox's strict
		// immutable binding and keep worker restarts independent of HTTP.
		_, err = s.jobs.PutVersionedUnique(ctx, finishJobName+":"+session.ID, finishJobName,
			outbox.DefaultSchemaVersion, string(data), session.CreatedAt)
		if err != nil {
			return offset, fmt.Errorf("gouploads: queue final chunk: %w", err)
		}
	}
	return s.TusStore.Append(ctx, id, offset, chunk, mime)
}

func decodeFinish(payload string) (finishTicket, time.Time, error) {
	var ticket finishTicket
	if err := json.Unmarshal([]byte(payload), &ticket); err != nil {
		return ticket, time.Time{}, err
	}
	id, err := uuid.Parse(ticket.Session)
	if err != nil || id == uuid.Nil || id.String() != ticket.Session {
		return ticket, time.Time{}, errors.New("invalid TUS finalization ticket")
	}
	created, err := time.Parse(finishTimeFormat, ticket.Created)
	return ticket, created, err
}

// Do not reap a completely received original awaiting durable handoff, even
// after an offline worker returns past the ordinary abandoned-session TTL.
func (v *moduleRuntime) cleanSpool(ctx context.Context) error {
	before := time.Now().UTC().Add(-v.owner.options.SessionTTL)
	before, err := v.safeCleanupCutoff(ctx, before)
	if err != nil {
		return err
	}
	_, err = v.cleaner.Handle(ctx, host.NewCleanTusRequest(before))
	return err
}

func (v *moduleRuntime) safeCleanupCutoff(ctx context.Context, before time.Time) (time.Time, error) {
	const batch = 100
	var cursor string
	for {
		rows, err := db.Table(uploadJobs).On(v.writer).WhereEq("name", finishJobName).
			WhereGt("payload", cursor).OrderBy("payload").Limit(batch).Pluck[string](ctx, "payload")
		if err != nil {
			return time.Time{}, err
		}
		for _, payload := range rows {
			ticket, created, err := decodeFinish(payload)
			if err != nil || !created.Before(before) {
				return before, err
			}
			session, err := v.spool.Get(ctx, ticket.Session)
			if err != nil && !errors.Is(err, host.ErrTusNotFound) {
				return time.Time{}, err
			}
			if err == nil && session.UploadLength > 0 && session.Offset == session.UploadLength {
				return created, nil
			}
		}
		if len(rows) < batch {
			return before, nil
		}
		cursor = rows[len(rows)-1]
	}
}

type finishJob struct {
	outbox.DefaultJob
	runtime  *moduleRuntime
	store    finishingStore
	uploader host.TaskUploader
}

func (finishJob) Name() string                      { return finishJobName }
func (j finishJob) ExecutionTimeout() time.Duration { return j.runtime.owner.options.CopyTimeout }

func (j finishJob) Handle(ctx context.Context, payload string) error {
	ticket, _, err := decodeFinish(payload)
	if err != nil {
		return outbox.Permanent(err)
	}
	session, err := j.store.Get(ctx, ticket.Session)
	if errors.Is(err, host.ErrTusNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if session.Offset != session.UploadLength {
		// Only the locked TUS cleaner can expire a partial session. Keep the
		// intent until deletion, so a racing retry cannot lose finalization.
		return outbox.DeferAt(errors.New("waiting for final TUS chunk"), time.Now().Add(2*time.Second))
	}
	row, err := j.runtime.handoffRequest(ctx, session)
	if err != nil {
		return err
	}
	final, err := j.store.complete(ctx, session)
	if errors.Is(err, errInvalidUploadContent) {
		return outbox.Permanent(err)
	}
	if err != nil {
		return err
	}
	defer final.Reader.Close()
	row.FinalizationKey = final.FinalizationKey
	_, err = j.uploader.UploadReader(ctx, row, host.ReaderUploadInput{
		OriginalName: final.OriginalName, Size: final.Size, Reader: final.Reader,
	})
	if errors.Is(err, host.ErrFinalizationGone) || errors.Is(err, host.ErrFinalizationConflict) {
		return outbox.Permanent(err)
	}
	return err
}

func (v *moduleRuntime) handoffRequest(ctx context.Context, session host.TusSession) (host.ReaderRequest, error) {
	kind := host.ObjectType(session.Metadata["entity_type"])
	id, err := numericID(session.Metadata["entity_id"])
	field, ok := v.targets[kind]
	if err != nil || !ok || session.OwnerID <= 0 || session.OwnerUUID != v.actorUUID(session.OwnerID) {
		return host.ReaderRequest{}, outbox.Permanent(errors.New("gouploads: original no longer matches its field or actor"))
	}
	if _, err = v.target(ctx, kind, id); err != nil {
		return host.ReaderRequest{}, err
	}
	if _, err = v.principal(ctx, session.OwnerID); err != nil {
		return host.ReaderRequest{}, err
	}
	cfg := videoFileConfig(field.Settings)
	cfg.SkipResizer = true
	if session.UploadLength <= 0 || session.UploadLength > cfg.MaxFileSize {
		return host.ReaderRequest{}, outbox.Permanent(errors.New("gouploads: stored original exceeds current field limit"))
	}
	actor := host.UploadContext{UserID: session.OwnerID, UserUUID: session.OwnerUUID, Metadata: session.Metadata}
	s := videoStrategy{runtime: v}
	if name := session.Metadata[metadataContext]; name != v.owner.strategy() {
		p := v.owner.legacyProcessor()
		s.processing = p != nil && p.Strategy() == name
	}
	jobs, err := s.GetAfterJobs(ctx, actor)
	// This is storage handoff for bytes admitted by an authorized final PATCH.
	// Receipt consumption and attachment creation authorize independently.
	return host.ReaderRequest{
		UploaderUUID: actor.UserUUID, UserID: actor.UserID, ObjectType: kind, ObjectID: host.ObjectID(id),
		AfterJobs: jobs, Config: cfg,
	}, err
}

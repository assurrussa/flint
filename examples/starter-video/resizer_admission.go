package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	clientresizer "github.com/assurrussa/gouploads/domain/files/service/client_resizer"
	sendresizefile "github.com/assurrussa/gouploads/domain/files/usecases/command/send_resize_file"
	"github.com/assurrussa/gouploads/host"
	"github.com/assurrussa/outbox/outbox"
)

const resizeAdmissionJob = "starter.media.admit"

var errResizeOriginalGone = errors.New("media processing source is no longer available")

// resizeAdmission consumes a native GoUploads after-job. The source and actor
// come from the committed file; Meta must not be used to resolve a URL or disk.
type resizeAdmission struct {
	outbox.DefaultJob
	namespace      string
	profileVersion string
	profile        sendresizefile.Preset
	files          host.FileRepository
	storage        *videoStorage
	client         *clientresizer.Service
	onQueued       func(context.Context, resizeTicket, time.Time) error
}

// resizeTicket is safe to persist in Outbox. It intentionally excludes signed
// URLs and credentials. GET retries do not need to submit the remote job again.
type resizeTicket struct {
	FileID         int64        `json:"fileId"`
	Job            outbox.JobID `json:"jobId"`
	IdempotencyKey string       `json:"idempotencyKey"`
	MediaType      string       `json:"mediaType"`
	Profile        string       `json:"profile"`
	SourceKey      string       `json:"sourceKey"`
	OutputFormat   string       `json:"outputFormat"`
}

func (*resizeAdmission) Name() string { return resizeAdmissionJob }

func (a *resizeAdmission) Handle(ctx context.Context, payload string) error {
	event, err := host.UnmarshalAfterProcessPayload(payload)
	if err != nil || event.FileID <= 0 || event.UserID.IsZero() || event.EventType != resizeAdmissionJob {
		return errors.New("invalid media after-job")
	}
	if a.profileVersion != "" && event.Meta["profileVersion"] != a.profileVersion {
		return errors.New("media processing profile is no longer configured")
	}
	file, err := a.files.GetByID(ctx, event.FileID)
	if err != nil {
		return err
	}
	if file.ID == 0 {
		return nil
	}
	if file.ID != event.FileID || file.UserID == nil || *file.UserID <= 0 || uploadActorID(*file.UserID) != event.UserID {
		return errors.New("media after-job is not bound to the committed file")
	}
	ticket, err := a.admit(ctx, file)
	if errors.Is(err, errResizeOriginalGone) {
		return nil
	}
	if err != nil {
		return err
	}
	return a.onQueued(ctx, ticket, file.CreatedAt)
}

func (a *resizeAdmission) admit(ctx context.Context, file host.File) (resizeTicket, error) {
	disk, key, ok := a.storage.originalForResize(file)
	if !ok {
		return resizeTicket{}, errResizeOriginalGone
	}
	kind := host.GetFileType(file.FileType)
	if a.namespace == "" || a.profile.Name == "" || (kind != "video" && kind != "image") {
		return resizeTicket{}, errors.New("invalid media processing configuration")
	}
	// Stable identity includes the host, original key, and exact server-owned
	// preset. Rotating the signed URL does not change remote job identity.
	request := sendresizefile.NewPayload("", kind, false, "", []sendresizefile.Preset{a.profile}, sendresizefile.Source{})
	spec, err := sendresizefile.MarshalPayload(request)
	if err != nil {
		return resizeTicket{}, err
	}
	identity := sha256.New()
	_, _ = fmt.Fprintf(identity, "%s\x00%d\x00%s\x00", a.namespace, file.ID, key)
	_, _ = identity.Write(spec)
	request.IdempotencyKey = fmt.Sprintf("flint-%x", identity.Sum(nil))
	request.Source.URL, err = disk.TemporaryURL(ctx, key, 15*time.Minute)
	if err != nil {
		return resizeTicket{}, errors.New("sign private media source")
	}
	data, err := sendresizefile.MarshalPayload(request)
	if err != nil {
		return resizeTicket{}, err
	}
	response, err := a.client.SendResize(ctx, clientresizer.Request{TypeMedia: kind, Data: data})
	if err != nil {
		return resizeTicket{}, err
	}
	return resizeTicket{
		FileID: file.ID, Job: response.JobID, IdempotencyKey: request.IdempotencyKey,
		MediaType: kind, Profile: a.profile.Name, SourceKey: key, OutputFormat: a.profile.Format,
	}, nil
}

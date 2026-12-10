package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"time"

	clientresizer "github.com/assurrussa/gouploads/domain/files/service/client_resizer"
	sendresizefile "github.com/assurrussa/gouploads/domain/files/usecases/command/send_resize_file"
	"github.com/assurrussa/gouploads/host"
	"github.com/assurrussa/outbox/outbox"
)

// videoProcessing is owned by the starter host. Browser metadata selects
// only the exact registered strategy, never a URL, preset, disk or job name.
type videoProcessing struct {
	namespace    string
	endpoint     string
	slots        map[host.ObjectType]struct{}
	profile      sendresizefile.Preset
	client       *clientresizer.Service
	maximumBytes int64
	window       time.Duration
}

func (p *videoProcessing) allows(slot host.ObjectType) bool {
	_, ok := p.slots[slot]
	return ok
}

func (p *videoProcessing) strategy() (string, error) {
	if p.client == nil || p.namespace == "" || p.profile.Name == "" || p.profile.Format != "mp4" ||
		p.maximumBytes <= 0 || p.maximumBytes == math.MaxInt64 || p.window <= 0 || len(p.slots) == 0 {
		return "", errors.New("incomplete starter video processing configuration")
	}
	spec, err := sendresizefile.MarshalPayload(sendresizefile.NewPayload("", "video", false, "",
		[]sendresizefile.Preset{p.profile}, sendresizefile.Source{}))
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	_, _ = fmt.Fprintf(hash, "%s\x00%s\x00%d\x00%d\x00", p.namespace, p.endpoint, p.maximumBytes, p.window)
	_, _ = hash.Write(spec)
	return fmt.Sprintf("starter-video-process-%x", hash.Sum(nil)[:16]), nil
}

func (p *videoProcessing) register(runtime *host.PersistentOriginalRuntime, worker *outbox.Service, storage *videoStorage, realtime *uploadRealtime) error {
	version, err := p.strategy()
	if err != nil {
		return err
	}
	transaction, ok := runtime.Files.(host.TransactionRunner)
	if !ok {
		return errors.New("media processing requires the upload repository transaction")
	}
	artifacts := &resizeArtifacts{
		files: runtime.Files, storage: storage, transaction: transaction, client: p.client, maximumBytes: p.maximumBytes,
	}
	return worker.RegisterJobs(&resizeAdmission{
		namespace: p.namespace, profileVersion: version, profile: p.profile,
		files: runtime.Files, storage: storage, client: p.client,
		onQueued: func(ctx context.Context, ticket resizeTicket, created time.Time) error {
			return enqueueResizePoll(ctx, worker, resizePollTicket{
				resizeTicket: ticket, ReadyAt: created, Deadline: created.Add(p.window),
			})
		},
	}, &resizePoll{
		client: p.client,
		save: func(ctx context.Context, ticket resizeTicket, artifact clientresizer.JobArtifact) error {
			if err := artifacts.save(ctx, ticket, artifact); err != nil {
				return err
			}
			if realtime != nil {
				if file, err := runtime.Files.GetByID(ctx, ticket.FileID); err == nil && file.UserID != nil && *file.UserID > 0 {
					_ = realtime.wake(ctx, uploadActorID(*file.UserID))
				}
			}
			return nil
		},
		failed: func(context.Context, resizeTicket) error {
			return outbox.Permanent(errors.New("media processing did not produce the configured output"))
		},
	})
}

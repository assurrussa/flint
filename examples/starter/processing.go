package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/assurrussa/gouploads/host"
	"github.com/assurrussa/laravel-go-uploads/integrations/mediaresizer"
	"github.com/assurrussa/outbox/outbox"
	"go.laravel.com/config"
	"go.laravel.com/storage"

	"github.com/assurrussa/flint/resource"
)

// The starter selects fields and the private Laravel disk. The media module
// owns admission, retries, derivative storage and Outbox job handlers.
type videoProcessing struct {
	config   mediaresizer.Config
	client   mediaresizer.Client
	slots    map[host.ObjectType]struct{}
	strategy string
	pipeline *mediaresizer.Pipeline
}

func configuredVideoProcessing(env *config.Env) (*videoProcessing, error) {
	if !env.Bool("FLINT_VIDEO_PROCESSING", false) {
		return nil, env.Err()
	}
	endpoint := strings.TrimSpace(env.Require("FLINT_VIDEO_RESIZER_URL"))
	token := strings.TrimSpace(env.Require("FLINT_VIDEO_RESIZER_TOKEN"))
	cfg := mediaresizer.Config{
		Namespace:         strings.TrimSpace(env.Require("FLINT_VIDEO_PROCESSING_NAMESPACE")),
		ProcessorIdentity: endpoint, MediaType: "video", Window: time.Hour,
		MaxArtifactBytes: int64(env.Int("FLINT_VIDEO_PROCESSING_MAX_BYTES", videoLimit)),
		Preset: mediaresizer.Preset{
			Name: "compressed", Format: "mp4", Quality: 82,
			Width: env.Int("FLINT_VIDEO_PROCESSING_WIDTH", 1280), Height: env.Int("FLINT_VIDEO_PROCESSING_HEIGHT", 720),
		},
	}
	fields := env.List("FLINT_VIDEO_PROCESSING_FIELDS")
	if err := env.Err(); err != nil {
		return nil, err
	}
	if len(fields) == 0 || token == "" {
		return nil, errors.New("starter video processing requires a token and at least one field")
	}
	client, err := mediaresizer.NewGoUploadsClient(endpoint, token)
	if err != nil {
		return nil, errors.New("cannot configure starter Media Resizer client")
	}
	strategy, err := cfg.ProfileVersion(client)
	if err != nil {
		return nil, err
	}
	p := &videoProcessing{config: cfg, client: client, strategy: strategy, slots: make(map[host.ObjectType]struct{}, len(fields))}
	for _, field := range fields {
		res, key, found := strings.Cut(field, ".")
		if !found || res == "" || key == "" || strings.Contains(key, ".") {
			return nil, fmt.Errorf("invalid starter processing field %q (want resource.field)", field)
		}
		p.slots[slotType(resource.UploadTarget{Resource: res, Field: key})] = struct{}{}
	}
	return p, nil
}

func (p *videoProcessing) allows(slot host.ObjectType) bool {
	_, ok := p.slots[slot]
	return ok
}

func (p *videoProcessing) register(
	runtime *host.PersistentOriginalRuntime, worker *outbox.Service, files *videoStorage, live *uploadRealtime,
) error {
	transaction, ok := runtime.Files.(host.TransactionRunner)
	if !ok {
		return errors.New("media processing requires the upload repository transaction")
	}
	pipeline, err := mediaresizer.New(p.config, mediaresizer.Dependencies{
		Client: p.client, Files: runtime.Files, Transaction: transaction, ActorID: uploadActorID,
		ResolveDisk: func(_ context.Context, file host.File) (*storage.Disk, error) {
			disk, _, ok := files.originalForResize(file)
			if !ok || !p.allows(file.ObjectType) {
				return nil, nil //nolint:nilnil // The adapter interprets an absent disk as no eligible original.
			}
			return disk, nil
		},
		OnReady: func(ctx context.Context, file host.File) {
			if live != nil && file.UserID != nil && *file.UserID > 0 {
				_ = live.wake(ctx, uploadActorID(*file.UserID))
			}
		},
	})
	if err != nil {
		return err
	}
	if err := pipeline.Register(worker); err != nil {
		return err
	}
	p.pipeline = pipeline
	return nil
}

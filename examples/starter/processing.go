package main

import (
	"context"
	"errors"

	"github.com/assurrussa/gouploads/host"
	"go.laravel.com/config"

	"github.com/assurrussa/flint/integrations/mediaresizer"
)

type videoProcessing struct {
	*mediaresizer.Processor
	live *uploadRealtime
	all  bool
}

func configuredVideoProcessing(env *config.Env) (*videoProcessing, error) {
	all := env.Bool("FLINT_VIDEO_PROCESSING_ALL", false)
	enabled := env.Bool("FLINT_VIDEO_PROCESSING", false)
	if err := env.Err(); err != nil || !enabled {
		if err == nil && all {
			err = errors.New("FLINT_VIDEO_PROCESSING_ALL requires FLINT_VIDEO_PROCESSING=true")
		}
		return nil, err
	}
	p := &videoProcessing{all: all}
	cfg := mediaresizer.Config{
		Namespace: env.Require("FLINT_VIDEO_PROCESSING_NAMESPACE"),
		Endpoint:  env.Require("FLINT_VIDEO_RESIZER_URL"), Token: env.Require("FLINT_VIDEO_RESIZER_TOKEN"),
		PublicURL: env.String("FLINT_VIDEO_PROCESSING_BASE_URL", ""), WebhookSecret: env.String("FLINT_VIDEO_WEBHOOK_SECRET", ""),
		Width: env.Int("FLINT_VIDEO_PROCESSING_WIDTH", 1280), Height: env.Int("FLINT_VIDEO_PROCESSING_HEIGHT", 720),
		MaxBytes: int64(env.Int("FLINT_VIDEO_PROCESSING_MAX_BYTES", videoLimit)),
		OnReady: func(ctx context.Context, actor host.UserID) {
			if p.live != nil {
				_ = p.live.wake(ctx, actor)
			}
		},
	}
	if err := env.Err(); err != nil {
		return nil, err
	}
	processor, err := mediaresizer.New(cfg)
	if err != nil {
		return nil, err
	}
	p.Processor = processor
	return p, nil
}

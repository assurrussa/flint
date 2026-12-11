package main

import (
	"context"
	"errors"

	"github.com/assurrussa/gouploads/host"
	media "github.com/assurrussa/laravel-go-uploads/integrations/mediaresizer"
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
	endpoint := env.String("FLINT_MEDIA_RESIZER_URL", "")
	token := env.String("FLINT_MEDIA_RESIZER_TOKEN", "")
	configured := endpoint != "" || token != ""
	enabled := env.Bool("FLINT_VIDEO_PROCESSING", false) || configured
	if err := env.Err(); err != nil || !enabled {
		if err == nil && all {
			err = errors.New("automatic video processing requires a Media Resizer connection")
		}
		return nil, err
	}
	if !configured {
		endpoint = env.Require("FLINT_VIDEO_RESIZER_URL")
		token = env.Require("FLINT_VIDEO_RESIZER_TOKEN")
	}
	namespace := env.String("FLINT_VIDEO_PROCESSING_NAMESPACE", "")
	legacy := !configured && namespace != ""
	p := &videoProcessing{all: all && legacy}
	cfg := mediaresizer.Config{
		Namespace: namespace,
		Endpoint:  endpoint, Token: token,
		PublicURL: env.String("FLINT_VIDEO_PROCESSING_BASE_URL", ""), WebhookSecret: env.String("FLINT_VIDEO_WEBHOOK_SECRET", ""),
		Width: env.Int("FLINT_VIDEO_PROCESSING_WIDTH", 1280), Height: env.Int("FLINT_VIDEO_PROCESSING_HEIGHT", 720),
		MaxBytes: int64(env.Int("FLINT_VIDEO_PROCESSING_MAX_BYTES", videoLimit)),
		OnReady: func(ctx context.Context, actor host.UserID) {
			if p.live != nil {
				_ = p.live.wake(ctx, actor)
			}
		},
	}
	if !legacy {
		cfg.Profiles = starterMediaProfiles(cfg.Width, cfg.Height, all)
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

func starterMediaProfiles(width, height int, autoVideo bool) []mediaresizer.Profile {
	return []mediaresizer.Profile{
		{Name: "photo", MediaType: "image", Primary: "display", Automatic: true, Presets: []media.Preset{
			{Name: "preview", Format: "png", Width: 320, Height: 320, Fit: "inside"},
			{Name: "display", Format: "png", Width: 1280, Height: 1280, Fit: "inside"},
		}},
		{Name: "video", MediaType: "video", Primary: "compressed", Automatic: autoVideo, Presets: []media.Preset{
			{Name: "compressed", Format: "mp4", Width: width, Height: height, Quality: 82},
		}},
	}
}

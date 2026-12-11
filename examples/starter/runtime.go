package main

import (
	"context"
	"errors"

	"github.com/assurrussa/gouploads/host"
	laravel "go.laravel.com"
	"go.laravel.com/config"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
	bridge "github.com/assurrussa/flint/integrations/gouploads"
	"github.com/assurrussa/flint/resource"
)

const (
	videoChunk = 1 << 20
	videoLimit = 100 << 20
	videoJobs  = "gouploads_jobs"
	videoFiles = "gouploads_files"
)

type videoRuntime struct {
	panel          *flint.Panel
	integration    *bridge.Uploads
	live           *uploadRealtime
	processing     *videoProcessing
	externalWorker bool
}

func newVideo(env *config.Env) (*videoRuntime, error) {
	return newVideoWithProcessing(env, nil)
}

func newVideoWithProcessing(env *config.Env, processing *videoProcessing) (*videoRuntime, error) {
	v := &videoRuntime{processing: processing, externalWorker: env.Bool("FLINT_UPLOAD_EXTERNAL_WORKER", false)}
	return v, env.Err()
}

func (v *videoRuntime) options() bootstrap.DemoVideo {
	if v.integration == nil {
		config := bridge.Options{
			LegacyStarter: true, ChunkSize: videoChunk, ExternalWorker: v.externalWorker,
			OwnUnclaimedOriginals: true, SavedProcessing: savedVideoProcessing,
		}
		if v.processing != nil {
			config.Processing = v.processing
			v.processing.live = v.live
		}
		if v.live != nil {
			config.Events, config.Live = v.live, v.live.uploadIntent
		}
		v.integration = bridge.NewModule(config)
	}
	transport := v.integration.Module()
	if v.live != nil {
		run := transport.ServerRuntime
		transport.ServerRuntime = func(ctx context.Context, serve func(context.Context) error) error {
			return errors.Join(run(ctx, serve), v.live.close(ctx))
		}
	}
	return bootstrap.DemoVideo{Profile: v.integration.Video(), Transport: transport, Live: v.live != nil}
}

func (v *videoRuntime) starterOptions(env *config.Env) laravel.Options {
	demo := v.options()
	options, panel := bootstrap.Build(env, demo, flint.QueueSnapshotSource{
		Backend: "Outbox", Title: "Upload finalization", Read: v.integration.QueueSnapshot,
	})
	v.panel = panel
	configure := options.Configure
	options.Configure = func(cfg *config.Config, env *config.Env) {
		if configure != nil {
			configure(cfg, env)
		}
		bridge.ConfigureDatabase(cfg)
	}
	if v.live != nil {
		v.live.wire(&options, panel)
	}
	return options
}

// Keep the legacy starter actor mapping for its existing WebSocket channels.
func (p *uploadRealtime) uploadIntent(ctx context.Context, actor host.UserID) *resource.TusLive {
	return p.liveIntent(ctx, actor)
}

func (v *videoRuntime) readQueueSnapshot(ctx context.Context) (flint.QueueSnapshot, error) {
	return v.integration.QueueSnapshot(ctx)
}

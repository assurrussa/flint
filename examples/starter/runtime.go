package main

import (
	"context"
	"errors"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
	bridge "github.com/assurrussa/flint/integrations/gouploads"
	"github.com/assurrussa/flint/integrations/mediaresizer"
	"github.com/assurrussa/flint/monitor"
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
	processingOnly bool
	externalWorker bool
}

func newVideo(env *config.Env) (*videoRuntime, error) {
	return newVideoWithProcessing(env, nil)
}

func newVideoWithProcessing(env *config.Env, processing *videoProcessing) (*videoRuntime, error) {
	v := &videoRuntime{
		processing: processing, processingOnly: !env.Bool("FLINT_STARTER_VIDEO", true),
		externalWorker: env.Bool("FLINT_UPLOAD_EXTERNAL_WORKER", false),
	}
	return v, env.Err()
}

func (v *videoRuntime) options() bootstrap.DemoVideo {
	if v.integration == nil {
		config := bridge.Options{
			LegacyStarter: true, ChunkSize: videoChunk, ExternalWorker: v.externalWorker, ProcessingOnly: v.processingOnly,
			OwnUnclaimedOriginals: true, SavedProcessing: savedVideoProcessing,
		}
		if v.processing != nil {
			config.Processing = v.processing
			config.ProcessAllVideos = v.processing.all
			v.processing.live = v.live
		}
		if v.live != nil {
			config.Events, config.Live = v.live, v.live.liveIntent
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
	demo := bootstrap.DemoVideo{Transport: transport, Live: v.live != nil, SavedRenditions: mediaresizer.SavedRenditions}
	if !v.processingOnly {
		demo.Profile = v.integration.Video()
		demo.Profile.SavedRenditions = demo.SavedRenditions
	}
	if v.processing != nil {
		demo.PhotoProcessing = v.processing.Field("photo")
		demo.AttachmentProcessing = demo.PhotoProcessing
		if !v.processingOnly {
			demo.Profile.Processing = v.processing.Field("video")
			demo.AttachmentProcessing = v.processing.AttachmentField("photo", "video")
		}
	}
	return demo
}

func (v *videoRuntime) starterOptions(env *config.Env, extras ...flint.Module) laravel.Options {
	demo := v.options()
	queueTitle := "Upload finalization"
	if v.processingOnly {
		queueTitle = "Photo processing"
	}
	options, panel := bootstrap.BuildWithExtras(env, demo, extras, monitor.QueueSnapshotSource{
		Backend: "Outbox", Title: queueTitle, Read: v.integration.QueueSnapshot,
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

func (v *videoRuntime) readQueueSnapshot(ctx context.Context) (monitor.QueueSnapshot, error) {
	return v.integration.QueueSnapshot(ctx)
}

// Command starter runs the full Flint example and its optional modules.
package main

import (
	"log"
	"os"

	"go.laravel.com/config"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/integrations/mediaresizer"
)

func main() {
	log.SetFlags(0)
	env := config.ReadEnv(".")
	video, err := optionalVideo(env)
	if err != nil {
		log.Fatal(err)
	}
	if video == nil {
		os.Exit(bootstrap.RunWithDemoVideo(env, savedStarterMedia()))
	}
	if err := runVideo(env, video); err != nil {
		log.Fatal(err)
	}
}

func savedStarterMedia() bootstrap.DemoVideo {
	return bootstrap.DemoVideo{SavedRenditions: mediaresizer.SavedRenditions}
}

// The starter owns a single upload worker. Managed photos can use the worker
// even when the application has no resumable video fields.
func optionalVideo(env *config.Env) (*videoRuntime, error) {
	enabled := env.Bool("FLINT_INDEPENDENT_AUTH", true) && env.Bool("FLINT_ACCESS", true)
	catalog, messages := env.Bool("FLINT_DEMO_CATALOG", true), env.Bool("FLINT_DEMO_MESSAGES", true)
	videoEnabled := env.Bool("FLINT_STARTER_VIDEO", true) && (catalog || messages)
	photos := messages || catalog && env.Bool("FLINT_DEMO_PRODUCT_UPLOADS", true)
	if err := env.Err(); err != nil || !enabled || !videoEnabled && !photos {
		return nil, err
	}
	processing, err := configuredVideoProcessing(env)
	if err != nil || !videoEnabled && processing == nil {
		return nil, err
	}
	live := env.Bool("FLINT_REALTIME", false)
	legacyLive := env.Bool("FLINT_UPLOAD_REALTIME", false)
	video, err := newVideoWithProcessing(env, processing)
	if err == nil && videoEnabled && (live || legacyLive) {
		video.live = new(uploadRealtime)
	}
	return video, err
}

func runVideo(env *config.Env, video *videoRuntime) error {
	options := video.starterOptions(env)
	return video.panel.Run(options)
}

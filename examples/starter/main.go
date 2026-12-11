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

// The full starter enables video by default; false leaves the standard Laravel
// bootstrap untouched and does not configure the upload module.
func optionalVideo(env *config.Env) (*videoRuntime, error) {
	enabled := env.Bool("FLINT_STARTER_VIDEO", true) && env.Bool("FLINT_INDEPENDENT_AUTH", true) && env.Bool("FLINT_ACCESS", true)
	live := env.Bool("FLINT_REALTIME", false)
	legacyLive := env.Bool("FLINT_UPLOAD_REALTIME", false)
	hasDemo := env.Bool("FLINT_DEMO_CATALOG", true) || env.Bool("FLINT_DEMO_MESSAGES", true)
	if err := env.Err(); err != nil || !enabled || !hasDemo {
		return nil, err
	}
	processing, err := configuredVideoProcessing(env)
	if err != nil {
		return nil, err
	}
	video, err := newVideoWithProcessing(env, processing)
	if err == nil && (live || legacyLive) {
		video.live = new(uploadRealtime)
	}
	return video, err
}

func runVideo(env *config.Env, video *videoRuntime) error {
	options := video.starterOptions(env)
	return video.panel.Run(options)
}

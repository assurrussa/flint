// Command starter runs the full Flint example and its optional modules.
package main

import (
	"errors"
	"log"
	"os"

	"go.laravel.com/config"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
)

func main() {
	log.SetFlags(0)
	env := config.ReadEnv(".")
	video, err := optionalVideo(env)
	if err != nil {
		log.Fatal(err)
	}
	if video == nil {
		os.Exit(bootstrap.Run(env))
	}
	if err := runVideo(env, video); err != nil {
		log.Fatal(err)
	}
}

// The full starter enables video by default; false leaves the standard Laravel
// bootstrap untouched and does not configure the upload module.
func optionalVideo(env *config.Env) (*videoRuntime, error) {
	enabled := env.Bool("FLINT_STARTER_VIDEO", true) && env.Bool("FLINT_INDEPENDENT_AUTH", true) && env.Bool("FLINT_ACCESS", true)
	live := env.Bool("FLINT_UPLOAD_REALTIME", false)
	if live && env.Bool("FLINT_REALTIME", false) {
		return nil, errors.New("enable upload or category realtime, not both")
	}
	hasDemo := env.Bool("FLINT_DEMO_CATALOG", true) || env.Bool("FLINT_DEMO_MESSAGES", true)
	if err := env.Err(); err != nil || !enabled || !hasDemo {
		return nil, err
	}
	processing, err := configuredVideoProcessing(env)
	if err != nil {
		return nil, err
	}
	video, err := newVideoWithProcessing(env, processing)
	if err == nil && live {
		video.live = &uploadRealtime{external: env.Bool("FLINT_UPLOAD_REALTIME_EXTERNAL", false)}
	}
	return video, errors.Join(err, env.Err())
}

func runVideo(env *config.Env, video *videoRuntime) error {
	options := video.starterOptions(env)
	return video.panel.Run(options)
}

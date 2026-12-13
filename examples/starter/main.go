// Command starter runs the full Flint example and its optional modules.
package main

import (
	"log"
	"os"
	"slices"

	"go.laravel.com/config"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
	flintmcp "github.com/assurrussa/flint/integrations/mcp"
	"github.com/assurrussa/flint/integrations/mediaresizer"
)

func main() {
	log.SetFlags(0)
	env := config.ReadEnv(".")
	if slices.Contains(os.Args[1:], "flint:mcp") {
		env = env.With(map[string]string{"LOG_CHANNEL": "stderr"})
	}
	video, err := optionalVideo(env)
	if err != nil {
		log.Fatal(err)
	}
	if video == nil {
		os.Exit(bootstrap.RunPanel(bootstrap.BuildWithExtras(env, savedStarterMedia(), optionalMCP(env))))
	}
	options := video.starterOptions(env)
	os.Exit(bootstrap.RunPanel(options, video.panel))
}

func optionalMCP(env *config.Env) []flint.Module {
	if !env.Bool("FLINT_MCP", false) {
		return nil
	}
	products := flintmcp.Resource("demo-products").
		List("id", "name", "price").Detail("id", "name", "price").PageSize(25)
	resources := []flintmcp.ResourceSpec{
		flintmcp.Resource("demo-orders").
			List("id", "status", "total").
			Detail("id", "status", "fulfillment", "total").
			Filters("fulfillment").Sorts("id", "total").PageSize(25),
	}
	if env.Bool("FLINT_MCP_PROPOSALS", false) {
		products = products.ProposeCreate("name", "price", "seller").ProposeUpdate("price")
		resources = append(resources, flintmcp.Resource("demo-sellers").List("id", "name").Detail("id", "name").PageSize(25))
	}
	return []flint.Module{flintmcp.New(flintmcp.Config{}, append(resources, products)...)}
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

// Command starter runs the full Flint example and its optional modules.
package main

import (
	"log"
	"net/http"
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
	if slices.Contains(os.Args[1:], "flint:mcp") || slices.Contains(os.Args[1:], developerMCPCommand) {
		env = env.With(map[string]string{"LOG_CHANNEL": "stderr"})
	}
	video, err := optionalVideo(env)
	if err != nil {
		log.Fatal(err)
	}
	extras, err := optionalMCP(env, nil)
	if err != nil {
		log.Fatal(err)
	}
	developer, err := optionalDeveloperMCP(env)
	if err != nil {
		log.Fatal(err)
	}
	extras = append(extras, developer...)
	if env.Bool("FLINT_ANALYTICS", false) {
		extras = append(extras, siteAnalytics(env))
	}
	if err := env.Err(); err != nil {
		log.Fatal(err)
	}
	if video == nil {
		os.Exit(bootstrap.RunPanel(bootstrap.BuildWithExtras(env, savedStarterMedia(), extras)))
	}
	options := video.starterOptions(env, extras...)
	os.Exit(bootstrap.RunPanel(options, video.panel))
}

func optionalMCP(env *config.Env, transport http.RoundTripper) ([]flint.Module, error) {
	local, remote := env.Bool("FLINT_MCP", false), env.Bool("FLINT_MCP_REMOTE", false)
	if err := env.Err(); err != nil || !local && !remote {
		return nil, err
	}
	products := flintmcp.Resource("demo-products").
		List("id", "name", "price").Detail("id", "name", "price").PageSize(25)
	var resources []flintmcp.ResourceSpec
	if local {
		resources = append(resources, flintmcp.Resource("demo-orders").
			List("id", "status", "total").
			Detail("id", "status", "fulfillment", "total").
			Filters("fulfillment", "status").Summary("total").Sorts("id", "total").PageSize(25))
	}
	localProposals := local && env.Bool("FLINT_MCP_PROPOSALS", false)
	remoteProposals := remote && env.Bool("FLINT_MCP_REMOTE_PROPOSALS", false)
	commands := env.Bool("FLINT_MCP_COMMANDS", false)
	if localProposals || remoteProposals {
		products = products.ProposeCreate("name", "price", "seller")
		if commands {
			products = products.ProposeUpdate("name", "price").DirectUpdate("name").BulkUpdate("name", "price").QueueUpdate("name")
		} else {
			products = products.ProposeUpdate("price")
		}
		resources = append(resources, flintmcp.Resource("demo-sellers").List("id", "name").Detail("id", "name").PageSize(25))
	}
	resources = append(resources, products)
	mcpConfig := flintmcp.Config{}
	if commands && localProposals {
		mcpConfig = mcpConfig.WithSection("cancel-orders", bootstrap.MCPOrderCancellation())
		resources = append(resources, flintmcp.Resource("cancel-orders").
			Detail("id", "status", "reason", "comment").ProposeUpdate("reason", "comment"))
		if env.Bool("FLINT_DEMO_POSTS", true) {
			mcpConfig = mcpConfig.WithSection("my-posts", bootstrap.MCPPosts())
			mcpConfig = mcpConfig.WithSection("trash-my-posts", bootstrap.MCPPostTrash())
			resources = append(resources, flintmcp.Resource("my-posts").
				List("id", "title").Filters("title").Detail("id", "title").ProposeUpdate("title").DirectUpdate("title"),
				flintmcp.Resource("trash-my-posts").Detail("id", "state").ProposeUpdate("state"))
		}
	}
	if !remote {
		return []flint.Module{flintmcp.New(mcpConfig, resources...)}, env.Err()
	}
	provider, err := remoteProvider(env, transport)
	if err != nil {
		return nil, err
	}
	inventory := flintmcp.Client(env.Require("FLINT_MCP_REMOTE_CLIENT_ID"), "Inventory assistant")
	if remoteProposals {
		inventory = inventory.Read("demo-products", "demo-sellers").
			ProposeCreate("demo-products").ProposeUpdate("demo-products")
		if commands {
			inventory = inventory.DirectUpdate("demo-products").BulkUpdate("demo-products").QueueUpdate("demo-products")
		}
	} else {
		inventory = inventory.Read("demo-products")
	}
	endpoint := flintmcp.Remote(env.Require("FLINT_MCP_REMOTE_URL")).
		OAuth(env.Require("FLINT_MCP_REMOTE_ISSUER"), provider.verify).
		Accounts(provider.resolve).
		Clients(inventory)
	if localProposals {
		endpoint = endpoint.WithStdio()
	} else if local {
		endpoint = endpoint.WithStdioReadOnly("demo-products", "demo-orders")
	}
	return []flint.Module{endpoint.New(mcpConfig, resources...)}, env.Err()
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

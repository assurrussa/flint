package bootstrap

import (
	"go.laravel.com/config"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

const (
	productVideoProfile = "product-video"
	messageVideoProfile = "message-video"
)

// DemoVideo supplies the optional host-owned TUS fields and panel routes.
type DemoVideo struct {
	Products, Messages *VideoSlot
}

type VideoSlot struct {
	Profile   resource.Upload
	Transport flint.Module
}

// DemoVideoSurfaces reports which demo resources can accept video.
// This is the same predicate used to register the actual Resource forms.
func DemoVideoSurfaces(env *config.Env) (products, messages bool) {
	demo := demoResources(env, independentAuth(env), env.Bool("FLINT_ACCESS", true))
	return demo.editableProducts, demo.messages
}

type demoResourceAvailability struct {
	catalog, editableProducts, messages bool
}

func demoResources(env *config.Env, independent, access bool) demoResourceAvailability {
	catalog := independent && env.Bool("FLINT_DEMO_CATALOG", true)
	return demoResourceAvailability{
		catalog: catalog, editableProducts: catalog && access,
		messages: independent && access && env.Bool("FLINT_DEMO_MESSAGES", true),
	}
}

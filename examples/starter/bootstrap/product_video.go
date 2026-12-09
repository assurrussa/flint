package bootstrap

import (
	"go.laravel.com/config"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

const demoVideoProfile = "video"

// DemoVideo is the application-wide resumable video profile and transport.
type DemoVideo struct {
	Profile   resource.Upload
	Transport flint.Module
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

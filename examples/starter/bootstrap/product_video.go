package bootstrap

import (
	"context"
	"maps"
	"time"

	"go.laravel.com/config"

	"github.com/assurrussa/flint"
	flintaccess "github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/resource"
)

const demoVideoProfile = "video"

// UploadLivePermission authorizes only the example's per-actor upload signal.
const UploadLivePermission = "starter.upload.live"

// DemoVideo binds the optional upload worker and field profiles. The worker
// can process multipart photos without a resumable video profile.
type DemoVideo struct {
	Profile                               resource.Upload
	Transport                             flint.Module
	Live                                  bool
	PhotoProcessing, AttachmentProcessing resource.FileProcessor
	SavedRenditions                       resource.RenditionLookup
}

type demoResourceAvailability struct {
	catalog, editableProducts, messages, posts bool
}

func demoResources(env *config.Env, independent, access bool) demoResourceAvailability {
	catalog := independent && env.Bool("FLINT_DEMO_CATALOG", true)
	return demoResourceAvailability{
		catalog: catalog, editableProducts: catalog && access,
		messages: independent && access && env.Bool("FLINT_DEMO_MESSAGES", true),
		posts:    independent && access && env.Bool("FLINT_DEMO_POSTS", true),
	}
}

// The realtime adapter proves channel ownership independently of role grants.
// Keep ordinary panel admission in force; the empty signal is not file access.
func configureUploadLiveAccess(cfg *flintaccess.Config) {
	cfg.Permissions = append(cfg.Permissions, UploadLivePermission)
	var policies flintaccess.Policies
	if cfg.Policies != nil {
		policies = *cfg.Policies
	}
	policies.ByPermission = maps.Clone(policies.ByPermission)
	if policies.ByPermission == nil {
		policies.ByPermission = make(map[string]flintaccess.BusinessPolicy)
	}
	policies.ByPermission[UploadLivePermission] = func(
		_ context.Context, r flintaccess.Request, _ flintaccess.SnapshotView,
	) (flintaccess.Decision, error) {
		if r.Socket == nil {
			return flintaccess.Decision{}, resource.ErrForbidden
		}
		return flintaccess.Decision{Mode: flintaccess.All, ObservedAt: time.Now()}, nil
	}
	cfg.Policies = &policies
}

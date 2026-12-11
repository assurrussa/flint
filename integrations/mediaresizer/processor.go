// Package mediaresizer adds optional Media Resizer processing to Flint GoUploads.
package mediaresizer

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/assurrussa/gouploads/host"
	media "github.com/assurrussa/laravel-go-uploads/integrations/mediaresizer"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/integrations/gouploads"
	"github.com/assurrussa/flint/resource"
)

const routePrefix = "/_flint/media-processing"

// Config connects the declared profiles to Media Resizer. The public source
// and callback origin defaults to the Laravel application URL.
// Namespace and WebhookSecret are available for draining older signed video jobs.
type Config struct {
	Endpoint, Token, Namespace                string
	PublicURL, WebhookSecret                  string
	Width, Height                             int
	MaxBytes                                  int64
	QueueTimeout, IdleTimeout, ReconcileEvery time.Duration
	OnReady                                   func(context.Context, host.UserID)
	Profiles                                  []Profile
	Promote                                   func(context.Context, resource.UploadTarget, string, string) (bool, error)
}

type Processor struct {
	config   Config
	profile  media.Config
	client   media.Client
	strategy string
	active   atomic.Pointer[activeProcessor]
}

type activeProcessor struct {
	pipeline *media.Pipeline
	writer   *db.DB
	files    host.FileRepository
	profiles []*media.Pipeline
	managed  *managedRuntime
}

var (
	_ gouploads.Processor = (*Processor)(nil)
	_ laravel.Package     = (*Processor)(nil)
)

// New constructs an adapter without registering any routes or starting a worker.
func New(cfg Config) (*Processor, error) {
	if cfg.Token == "" || cfg.Namespace == "" && len(cfg.Profiles) == 0 {
		return nil, errors.New("media resizer needs a token and at least one profile")
	}
	if cfg.Width == 0 {
		cfg.Width = 1280
	}
	if cfg.Height == 0 {
		cfg.Height = 720
	}
	if cfg.MaxBytes == 0 {
		cfg.MaxBytes = 100 << 20
	}
	if cfg.QueueTimeout == 0 {
		cfg.QueueTimeout = time.Hour
	}
	profile := media.Config{
		Namespace: cfg.Namespace, ProcessorIdentity: cfg.Endpoint, MediaType: "video",
		Window: cfg.QueueTimeout, MaxArtifactBytes: cfg.MaxBytes,
		Preset: media.Preset{Name: "compressed", Format: "mp4", Quality: 82, Width: cfg.Width, Height: cfg.Height},
	}
	client, err := media.NewGoUploadsClient(cfg.Endpoint, cfg.Token)
	if err != nil {
		return nil, err
	}
	strategy := "flint-managed-media"
	if cfg.Namespace != "" {
		strategy, err = profile.ProfileVersion(client)
		if err != nil {
			return nil, err
		}
	}
	p := &Processor{config: cfg, profile: profile, client: client, strategy: strategy}
	return p, p.validateManagedProfiles()
}

func (p *Processor) Strategy() string { return p.strategy }

// LegacyStrategy reports whether this installation accepts the old TUS strategy.
func (p *Processor) LegacyStrategy() bool { return p.config.Namespace != "" }

func (p *Processor) Register(r *laravel.Registrar) error {
	if p.config.WebhookSecret == "" && len(p.config.Profiles) == 0 {
		return nil
	}
	r.Migrations(media.NotificationMigration())
	if len(p.config.Profiles) != 0 {
		r.Migrations(media.NotificationCredentialMigration(), managedMigration())
	}
	r.Bare(func(router *routing.Router, _ *config.Config) {
		source := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if active := p.active.Load(); active != nil {
				media.ServeNotificationSource(active.profiles, w, r)
			} else {
				w.WriteHeader(http.StatusServiceUnavailable)
			}
		})
		router.Handle("GET "+routePrefix+"/source/{attempt}/{proof}", source).Timeout(0)
		router.Handle("HEAD "+routePrefix+"/source/{attempt}/{proof}", source).Timeout(0)
		router.Handle("GET "+routePrefix+"/source/{attempt}", source).Timeout(0)
		router.Handle("HEAD "+routePrefix+"/source/{attempt}", source).Timeout(0)
		router.Handle("POST "+routePrefix+"/webhook/{attempt}", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if active := p.active.Load(); active != nil {
				media.ServeNotificationWebhook(active.profiles, w, r)
			} else {
				w.WriteHeader(http.StatusServiceUnavailable)
			}
		})).Limits(web.Limits{Body: media.MaxWebhookBytes})
	})
	return nil
}

func (p *Processor) RegisterJobs(ctx context.Context, rt gouploads.ProcessingRuntime) error {
	active := &activeProcessor{writer: rt.Writer, files: rt.Files}
	if p.config.Namespace != "" {
		legacy, err := p.legacyJobs(ctx, rt)
		if err != nil {
			return err
		}
		active.pipeline = legacy
		active.profiles = append(active.profiles, legacy)
	}
	if len(p.config.Profiles) != 0 {
		managed, profiles, err := p.managedJobs(ctx, rt)
		if err != nil {
			return err
		}
		active.managed = managed
		active.profiles = append(active.profiles, profiles...)
	}
	if err := media.RegisterProfiles(rt.Worker, active.profiles...); err != nil {
		return err
	}
	p.active.Store(active)
	context.AfterFunc(ctx, func() { p.active.CompareAndSwap(active, nil) })
	return nil
}

func (p *Processor) legacyJobs(ctx context.Context, rt gouploads.ProcessingRuntime) (*media.Pipeline, error) {
	if rt.Worker == nil || rt.Writer == nil || rt.OriginalDisk == nil || rt.ActorUUID == nil {
		return nil, errors.New("media resizer requires the GoUploads worker, writer, disk resolver and actor mapping")
	}
	files, ok := rt.Files.(media.Files)
	if !ok {
		return nil, errors.New("media resizer needs a writable upload repository")
	}
	tx, ok := rt.Files.(host.TransactionRunner)
	if !ok {
		return nil, errors.New("media resizer needs the upload repository transaction")
	}
	pipeline, err := media.New(p.profile, media.Dependencies{
		Client: p.client, Files: files, Transaction: tx, ActorID: rt.ActorUUID,
		ResolveDisk: func(_ context.Context, file host.File) (*storage.Disk, error) {
			disk, _, _ := rt.OriginalDisk(file)
			return disk, nil
		},
		OnReady: func(ctx context.Context, file host.File) {
			if p.config.OnReady != nil && file.UserID != nil {
				p.config.OnReady(ctx, rt.ActorUUID(*file.UserID))
			}
		},
	})
	if err != nil {
		return nil, err
	}
	if p.config.WebhookSecret != "" {
		app := config.From(ctx).App
		base := p.config.PublicURL
		if base == "" {
			base = app.URL
		}
		err = pipeline.EnableNotifications(media.NotificationConfig{
			BaseURL: strings.TrimRight(base, "/") + routePrefix, SourceKey: app.Key, PreviousSourceKeys: app.PreviousKeys,
			WebhookSecret:  p.config.WebhookSecret,
			ReconcileEvery: p.config.ReconcileEvery, IdleTimeout: p.config.IdleTimeout,
		}, rt.Writer, rt.Worker)
		if err != nil {
			return nil, err
		}
	}
	return pipeline, nil
}

func (p *Processor) AfterJob(actor host.UserID) host.FileEventAfterJob {
	if active := p.active.Load(); active != nil && active.pipeline != nil {
		return active.pipeline.AfterJob(actor)
	}
	return host.FileEventAfterJob{}
}

// SavedProcessing finds a committed copy after the processor is disabled.
// The caller must already have authorized the file and checked its storage key.
func SavedProcessing(file host.File, original string) resource.ProcessingResult {
	key := media.FindReadyDerivative(file, original, "video", "mp4")
	if key != "" {
		return resource.ProcessingResult{State: resource.ProcessingReady, Key: key}
	}
	return resource.ProcessingResult{}
}

func (p *Processor) Status(ctx context.Context, file host.File, original string) (resource.ProcessingResult, error) {
	result := SavedProcessing(file, original)
	active := p.active.Load()
	if result.State != "" || active == nil || active.pipeline == nil {
		return result, nil
	}
	state, err := active.pipeline.NotificationState(ctx, file, original)
	if state == "" && err == nil {
		state, err = media.JobState(ctx, active.writer, "gouploads_jobs", "gouploads_jobs_failed", file.ID)
	}
	if state == "" && err == nil {
		// A read can span the derivative commit and the subsequent job acknowledgment.
		latest, lookupErr := active.files.GetByID(ctx, file.ID)
		if lookupErr != nil {
			return result, lookupErr
		}
		return SavedProcessing(latest, original), nil
	}
	result.State = state
	return result, err
}

// Retry requests another processing attempt for an original the caller has authorized.
func (p *Processor) Retry(ctx context.Context, file host.File, original string) error {
	active := p.active.Load()
	if active == nil || active.pipeline == nil {
		return errors.New("media processing has not started")
	}
	return active.pipeline.RetryNotification(ctx, file, original)
}

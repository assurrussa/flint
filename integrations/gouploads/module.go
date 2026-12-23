// Package gouploads connects Flint's installed resource fields to GoUploads.
package gouploads

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"sync/atomic"
	"time"

	"github.com/assurrussa/gouploads/host"
	"github.com/assurrussa/outbox/outbox"
	"go.laravel.com/db"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/monitor"
	"github.com/assurrussa/flint/resource"
)

// Options configures one upload installation. The zero value uses a private
// local spool and the Laravel disk selected by each registered file field.
type Options struct {
	// DrainTimeout is the grace period for jobs already claimed when HTTP or the worker stops.
	DrainTimeout time.Duration
	// CopyTimeout bounds each copy of a staged original to its final disk.
	CopyTimeout    time.Duration
	SpoolDirectory string
	ChunkSize      int64
	SessionTTL     time.Duration
	PendingTTL     time.Duration
	// OwnUnclaimedOriginals grants the integration exclusive ownership of new
	// original-only uploads until the host claims a replacement or confirms
	// an inline attachment. Every use of those keys must go through that claim.
	OwnUnclaimedOriginals bool
	CleanupInterval       time.Duration
	// ExternalWorker prepares the HTTP transport but leaves consumption and
	// staging cleanup to a separately started RunWorker process.
	ExternalWorker bool
	// LegacyStarter retains the original starter's numeric flint-admin
	// identities, numeric record IDs, spool, strategy and storage names.
	LegacyStarter bool
	Events        host.EventPublisher
	Live          func(context.Context, host.UserID) *resource.TusLive
	Processing    Processor
	// ProcessingOnly runs a profile processor on the same outbox without
	// installing TUS routes, staging files, or consuming finalization jobs.
	ProcessingOnly bool
	// ProcessAllVideos selects the processor for every new video session.
	// Previously admitted sessions keep their stored upload strategy.
	ProcessAllVideos bool
	// SavedProcessing reads a previously committed derivative even when a
	// processor is disabled. The file and key have already been verified.
	SavedProcessing func(host.File, string) resource.ProcessingResult
}

// Processor contributes an opt-in strategy and jobs to the existing worker.
type Processor interface {
	Strategy() string
	RegisterJobs(ctx context.Context, runtime ProcessingRuntime) error
	AfterJob(actor host.UserID) host.FileEventAfterJob
	Status(ctx context.Context, file host.File, original string) (resource.ProcessingResult, error)
}

// ProcessingRuntime exposes the services that belong to this upload installation.
type ProcessingRuntime struct {
	Panel        *flint.Panel
	Files        host.FileRepository
	Worker       *outbox.Service
	Writer       *db.DB
	OriginalDisk func(host.File) (*storage.Disk, string, bool)
	ActorUUID    func(int64) host.UserID
	Actor        func(context.Context) (int64, error)
}

// Uploads owns a local TUS transport and its finalization worker.
type Uploads struct {
	options Options
	active  atomic.Pointer[moduleRuntime]
	running atomic.Bool
}

const (
	tusRoute        = "/media/tus"
	metadataContext = "context"
	mimeMP4         = "video/mp4"
)

// NewModule constructs an optional integration without opening databases or files.
func NewModule(options Options) *Uploads {
	if options.DrainTimeout == 0 {
		options.DrainTimeout = 30 * time.Second
	}
	if options.CopyTimeout == 0 {
		options.CopyTimeout = 10 * time.Minute
	}
	if options.ChunkSize == 0 {
		options.ChunkSize = 1 << 20
	}
	if options.SessionTTL == 0 {
		options.SessionTTL = 7 * 24 * time.Hour
	}
	if options.PendingTTL == 0 {
		options.PendingTTL = 30 * 24 * time.Hour
	}
	if options.CleanupInterval == 0 {
		options.CleanupInterval = time.Hour
	}
	return &Uploads{options: options}
}

func (u *Uploads) validate() error {
	if u.options.ChunkSize <= 0 || u.options.ChunkSize > 64<<20 ||
		u.options.DrainTimeout <= 0 || u.options.CopyTimeout <= 0 || u.options.SessionTTL <= 0 ||
		u.options.CleanupInterval <= 0 || u.options.PendingTTL <= 0 {
		return errors.New("gouploads: invalid TUS chunk size or cleanup settings")
	}
	if p := u.options.Processing; p != nil {
		value := reflect.ValueOf(p)
		nilable := []reflect.Kind{reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan}
		if slices.Contains(nilable, value.Kind()) && value.IsNil() {
			return errors.New("gouploads: processing requires an initialized processor")
		}
		if legacy := u.legacyProcessor(); legacy != nil && (legacy.Strategy() == "" || legacy.Strategy() == u.strategy()) {
			return errors.New("gouploads: processing requires a distinct upload strategy")
		}
	}
	if u.options.ProcessAllVideos && u.legacyProcessor() == nil {
		return errors.New("gouploads: automatic video processing requires a legacy processor")
	}
	if u.options.ProcessingOnly && (u.options.Processing == nil || u.legacyProcessor() != nil) {
		return errors.New("gouploads: processing without TUS requires a profile processor without a legacy strategy")
	}
	return nil
}

// A processor may register the new profile worker without exposing the legacy
// upload strategy. Existing Processor implementations still opt in implicitly.
func (u *Uploads) legacyProcessor() Processor {
	p := u.options.Processing
	if settings, ok := p.(interface{ LegacyStrategy() bool }); ok && !settings.LegacyStrategy() {
		return nil
	}
	return p
}

func (u *Uploads) prefix() string {
	if u.options.LegacyStarter {
		return "demo-product-videos"
	}
	return "flint-uploads"
}

func (u *Uploads) strategy() string {
	if u.options.LegacyStarter {
		return "starter-video"
	}
	return "flint-video"
}

// Video returns an MP4 field profile. A resource can override disk, directory
// and limit using its usual server-owned file settings.
func (u *Uploads) Video() resource.Upload {
	return resource.Upload{
		Mode: resource.TUS, Resumable: u, Preview: "video", MediaTypes: []string{mimeMP4},
		Directory: u.prefix(), MaxBytes: 100 << 20,
	}
}

// RequiresVideoProcessing routes new attachment videos through the processor.
func (u *Uploads) RequiresVideoProcessing() bool {
	v := u.active.Load()
	return u.options.ProcessAllVideos && (v == nil || !v.managedVideos)
}

// Module declares routes relative to the panel base and starts its runtime only
// in a serving process. File targets are discovered from installed resources.
func (u *Uploads) Module() flint.Module {
	module := flint.Module{
		ID: "flint.gouploads", Package: uploadPackage{uploads: u}, Validate: u.validate, ServerRuntime: u.serve,
	}
	if u.options.ProcessingOnly {
		module.Migrations = []db.Migration{processingJobsMigration(), mappingMigration()}
		return module
	}
	serve := web.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := u.active.Load()
		if v == nil {
			http.Error(w, "Upload backend unavailable.", http.StatusServiceUnavailable)
			return
		}
		v.handler.ServeHTTP(w, r)
	}))
	module.Migrations = append([]db.Migration{
		backendMigration(), mappingMigration(), replacementMigration(), managedOriginalMigration(), processingChoiceMigration(),
	}, inlineMigrations()...)
	module.Routes = []flint.Route{
		{Method: http.MethodOptions, Path: tusRoute, Handler: serve},
		{Method: http.MethodPost, Path: tusRoute, Handler: serve},
		{Method: http.MethodHead, Path: tusRoute + "/{upload}", Handler: serve},
		{Method: http.MethodPatch, Path: tusRoute + "/{upload}", Handler: serve},
		{Method: http.MethodPost, Path: tusRoute + "/{upload}/complete", Handler: serve},
	}
	return module
}

func (u *Uploads) runtime() (*moduleRuntime, error) {
	if v := u.active.Load(); v != nil && !u.options.ProcessingOnly {
		return v, nil
	}
	return nil, resource.ErrNotFound
}

// QueueSnapshot reads durable finalization and processing job counts.
func (u *Uploads) QueueSnapshot(ctx context.Context) (monitor.QueueSnapshot, error) {
	v := u.active.Load()
	if v == nil {
		return monitor.QueueSnapshot{}, resource.ErrNotFound
	}
	return readOutboxStats(ctx, v.worker)
}

// Prepare resolves a server-authorized resource field to a TUS session description.
func (u *Uploads) Prepare(ctx context.Context, target resource.UploadTarget) (resource.TusClient, error) {
	v, err := u.runtime()
	if err != nil {
		return resource.TusClient{}, err
	}
	client, err := v.bridge.Prepare(ctx, target)
	if err != nil {
		return client, err
	}
	field := v.targets[v.slotType(target)]
	if managedVideoField(field.Settings) {
		client.ProcessingMetadata = map[string]string{processingChoiceMetadata: processingSelected}
		client.ProcessingRequired = automaticProcessing(field.Settings)
		if p := u.legacyProcessor(); p != nil {
			client.ProcessingResumeMetadata = map[string]string{metadataContext: p.Strategy()}
		}
	} else if p := u.legacyProcessor(); !v.managedVideos && p != nil {
		client.ProcessingMetadata = map[string]string{metadataContext: p.Strategy()}
		client.ProcessingRequired = u.RequiresVideoProcessing()
	}
	if u.options.Live != nil {
		actor, err := v.uploadActor(ctx, nil)
		if err != nil {
			return resource.TusClient{}, err
		}
		client.Live = u.options.Live(ctx, actor.UserUUID)
	}
	return client, nil
}

// Resolve reauthorizes the actor, target, and committed file before taking a receipt.
func (u *Uploads) Resolve(ctx context.Context, target resource.UploadTarget, receipt string) (resource.CompletedUpload, error) {
	v, err := u.runtime()
	if err != nil {
		return resource.CompletedUpload{}, err
	}
	ready, err := v.bridge.Resolve(ctx, target, receipt)
	if err != nil {
		return ready, err
	}
	field := v.targets[v.slotType(target)]
	if managedVideoField(field.Settings) {
		ready.Process, err = v.resolveProcessingChoice(ctx, receipt)
		if err != nil {
			return resource.CompletedUpload{}, err
		}
	}
	if field.Inline {
		return ready, nil
	}
	// The browser can observe committed storage before its ready job runs.
	// Make the replacement discoverable before showing Ready on the form.
	if err := v.observeReplacement(ctx, receipt); err != nil {
		return resource.CompletedUpload{}, err
	}
	return ready, nil
}

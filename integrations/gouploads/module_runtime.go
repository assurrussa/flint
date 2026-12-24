package gouploads

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/assurrussa/gouploads/host"
	"github.com/assurrussa/outbox/outbox"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/storage"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/ext"
	"github.com/assurrussa/flint/resource"
)

type moduleRuntime struct {
	owner         *Uploads
	panel         *flint.Panel
	writer        *db.DB
	targets       map[host.ObjectType]resource.ResumableUploadField
	managedVideos bool
	files         host.FileRepository
	worker        *outbox.Service
	cleaner       *host.CleanTusUseCase
	managed       managedFileStore
	spool         host.TusStore
	final         *videoStorage
	handler       http.Handler
	bridge        *Bridge
}

func (u *Uploads) serve(ctx context.Context, serve func(context.Context) error) error {
	p, ok := flint.PanelFromContext(ctx)
	if !ok {
		return errors.New("gouploads: server requires a registered panel")
	}
	return u.run(ctx, p, serve, !u.options.ExternalWorker)
}

// RunWorker runs only the upload jobs and TUS cleanup in an application-scoped
// context. Use it in a worker process with the same database and spool as HTTP.
func (u *Uploads) RunWorker(ctx context.Context, panel *flint.Panel) error {
	if panel == nil {
		return errors.New("gouploads: worker requires a registered panel")
	}
	// A dedicated worker does not enter the HTTP lifecycle. Initialize the
	// authorization snapshot it needs to evaluate background attachment policy.
	if !panel.Access().Ready() {
		if err := panel.Access().Start(ctx); err != nil {
			return err
		}
		defer panel.Access().Stop()
	}
	return u.run(ctx, panel, nil, true)
}

func (u *Uploads) run(ctx context.Context, panel *flint.Panel, serve func(context.Context) error, consume bool) (err error) {
	if !u.running.CompareAndSwap(false, true) {
		return errors.New("gouploads: upload module is already running")
	}
	defer u.running.Store(false)
	if err = u.validate(); err != nil {
		return err
	}
	v := &moduleRuntime{owner: u, panel: panel, writer: db.From(ctx).Writer()}
	if err = v.loadFields(); err != nil {
		return err
	}
	closeRuntime, err := v.open(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, closeRuntime()) }()
	u.active.Store(v)
	defer u.active.Store(nil)
	if !consume {
		return serve(ctx)
	}
	// Keep in-flight claims and lease heartbeats alive until the drain deadline.
	// The HTTP server and janitor still see cancellation immediately.
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	workerCtx, cancelWorker := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelWorker()
	var group sync.WaitGroup
	var first sync.Once
	var failure error
	run := func(fn func() error) {
		group.Go(func() {
			if err := fn(); err != nil {
				first.Do(func() { failure = err; cancel() })
			}
		})
	}
	workerDone := make(chan struct{})
	run(func() error {
		defer close(workerDone)
		err := v.worker.Run(workerCtx)
		if (v.worker.IsDraining() || runCtx.Err() != nil) && errors.Is(err, context.Canceled) {
			return nil
		}
		if err == nil && !v.worker.IsDraining() && runCtx.Err() == nil {
			return errors.New("gouploads: finalizer stopped unexpectedly")
		}
		return err
	})
	run(func() error {
		select {
		case <-workerDone:
			return nil
		case <-runCtx.Done():
		}
		deadline := time.AfterFunc(u.options.DrainTimeout, cancelWorker)
		defer deadline.Stop()
		v.worker.BeginDrain()
		<-workerDone
		return nil
	})
	if !u.options.ProcessingOnly {
		run(func() error { return v.runCleanup(runCtx) })
	}
	if serve != nil {
		run(func() error {
			defer cancel()
			err := serve(runCtx)
			if runCtx.Err() != nil && errors.Is(err, context.Canceled) {
				return nil
			}
			return err
		})
	}
	group.Wait()
	return failure
}

func (v *moduleRuntime) runCleanup(ctx context.Context) error {
	ticker := time.NewTicker(v.owner.options.CleanupInterval)
	defer ticker.Stop()
	for {
		err := v.cleanSpool(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return fmt.Errorf("gouploads: clean expired TUS sessions: %w", err)
		}
		if v.owner.options.OwnUnclaimedOriginals {
			if err := v.cleanReplacements(ctx); err != nil && ctx.Err() == nil {
				slog.WarnContext(ctx, "gouploads: expired replacement cleanup will retry", "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func (v *moduleRuntime) loadFields() error {
	v.targets = make(map[host.ObjectType]resource.ResumableUploadField)
	for _, field := range ext.Media(v.panel).ResumableFields() {
		if field.Settings.Resumable != v.owner {
			continue
		}
		if v.owner.options.ProcessingOnly {
			return errors.New("gouploads: a resumable field requires the TUS transport")
		}
		if len(field.Settings.MediaTypes) == 0 || field.Settings.MaxBytes <= 0 {
			return fmt.Errorf("gouploads: %s.%s requires allowed media types and a byte limit", field.Resource, field.Field)
		}
		for _, mime := range field.Settings.MediaTypes {
			if _, ok := supportedTUSExtensions(mime); !ok {
				return fmt.Errorf("gouploads: unsupported media type %q on %s.%s", mime, field.Resource, field.Field)
			}
		}
		kind := v.slotType(resource.UploadTarget{Resource: field.Resource, Field: field.Field})
		if _, exists := v.targets[kind]; exists {
			return errors.New("gouploads: duplicate field binding")
		}
		v.targets[kind] = field
		v.managedVideos = v.managedVideos || managedVideoField(field.Settings)
	}
	return nil
}

func (v *moduleRuntime) open(ctx context.Context) (func() error, error) {
	u := v.owner
	if u.options.ProcessingOnly {
		worker, closeWorker, err := openProcessingWorker(ctx, v.writer)
		if err != nil {
			return nil, err
		}
		v.worker = worker
		if err := v.registerProcessing(ctx); err != nil {
			return nil, errors.Join(err, closeWorker())
		}
		return closeWorker, nil
	}
	root := u.options.SpoolDirectory
	if root == "" {
		name := "flint-upload-spool"
		if u.options.LegacyStarter {
			name = "video-spool"
		}
		root = filepath.Join(config.From(ctx).App.BasePath, "storage", "app", name)
	}
	cfg := host.StorageConfig{
		Driver: host.StorageDriverLocal, ProcessingMode: host.ProcessingOriginalOnly,
		Local: host.StorageLocalConfig{Root: root}, Public: host.StoragePublicConfig{Prefix: u.prefix()},
	}
	cfg.EnableStreamingOriginals(u.options.CopyTimeout)
	persistence, err := NewLaravelPersistence(v.writer, cfg, storage.From(ctx), uploadJobs)
	if err != nil {
		return nil, err
	}
	v.final, err = v.finalStorage(ctx, persistence.Storage)
	if err != nil {
		return nil, err
	}
	persistence.Storage = v.final
	native, worker, closeRuntime, err := openBackend(ctx, v.writer, cfg, persistence, u.options.Events)
	if err != nil {
		return nil, err
	}
	v.worker, v.files, v.cleaner = worker, native.Files, host.NewCleanTusUseCase(native.TusStore)
	v.spool = native.TusStore
	if u.options.OwnUnclaimedOriginals {
		var ok bool
		if v.managed, ok = native.Files.(managedFileStore); !ok {
			return nil, errors.Join(errors.New("gouploads: managed originals require transactional file persistence"), closeRuntime())
		}
	}
	if err := v.registerProcessing(ctx); err != nil {
		return nil, errors.Join(err, closeRuntime())
	}
	store := finishingStore{verifiedTusStore{native.TusStore}, worker, v}
	if err := worker.RegisterJobs(
		originalCompleted{runtime: v, name: inlineJob},
		originalCompleted{runtime: v, name: replacementJob},
		finishJob{runtime: v, store: store, uploader: native.Uploader},
	); err != nil {
		return nil, errors.Join(err, closeRuntime())
	}
	if err := v.startTransport(native, root, store); err != nil {
		return nil, errors.Join(err, closeRuntime())
	}
	return closeRuntime, nil
}

func (v *moduleRuntime) registerProcessing(ctx context.Context) error {
	p := v.owner.options.Processing
	if p == nil {
		return nil
	}
	runtime := ProcessingRuntime{
		Panel: v.panel, Worker: v.worker, Writer: v.writer, Files: v.files, ActorUUID: v.actorUUID,
		Actor: func(ctx context.Context) (int64, error) {
			actor, err := v.uploadActor(ctx, nil)
			return actor.UserID, err
		},
	}
	if v.final != nil {
		runtime.OriginalDisk = v.final.originalForResize
	}
	return p.RegisterJobs(ctx, runtime)
}

func (v *moduleRuntime) startTransport(runtime *host.PersistentOriginalRuntime, spool string, store finishingStore) error {
	u := v.owner
	endpoint := v.panel.URL(tusRoute)
	cfg := Config{
		Endpoint: endpoint, ChunkSize: u.options.ChunkSize, Strategy: u.strategy(), FileType: host.FileTypeVideo,
		ResolveSlot: v.binding, LookupFile: v.files.GetByID, MatchStorage: v.matchesFinal,
	}
	policy := host.UploadHandlerPolicy{
		Authorize:    v.authorize,
		ResolveActor: func(_ context.Context, actor host.UploadContext) (int64, int64, error) { return 0, actor.UserID, nil },
	}
	guard := host.NewUploadHandlerWithPolicy(runtime.Uploader, runtime.Files, store,
		host.NewSlogLogger(slog.Default()), v.uploadActor, func(key string) string { return key }, policy)
	guard.RegisterStrategy(cfg.Strategy, videoStrategy{runtime: v})
	if p := u.legacyProcessor(); p != nil {
		cfg.AllowedStrategies = []string{p.Strategy()}
		guard.RegisterStrategy(p.Strategy(), videoStrategy{runtime: v, processing: true})
	}
	var err error
	v.bridge, err = New(cfg)
	if err != nil {
		return err
	}
	v.bridge.acceptProcessingChoice = true
	v.bridge.legacyPrefix = func(ctx context.Context, id string, offset int64) (string, error) {
		return legacyUploadPrefix(ctx, runtime.TusStore, spool, id, offset)
	}
	handler, err := host.NewStandardUploadHandler(guard, strings.TrimSuffix(endpoint, "/tus"),
		host.StandardUploadHandlerConfig{BodyLimit: int(cfg.ChunkSize)})
	if err != nil {
		return err
	}
	v.handler = v.bridge.Transport(handler)
	return nil
}

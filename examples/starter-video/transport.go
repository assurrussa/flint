package main

import (
	"context"
	"errors"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/assurrussa/gouploads/host"
	"github.com/google/uuid"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/models"
	bridge "github.com/assurrussa/flint/integrations/gouploads"
	"github.com/assurrussa/flint/resource"
)

const (
	videoPrefix   = "demo-product-videos"
	videoResource = "demo-products"
	videoField    = "video"
	videoMIME     = "video/mp4"
	videoStrategy = "starter-video"
	videoPath     = "/product-media/tus"
	videoChunk    = 1 << 20 // Below Laravel’s ordinary 2 MiB request limit.
	videoLimit    = 100 << 20
)

const videoEntity = host.ObjectType("starter_product_video")

type videoRuntime struct {
	panel    *flint.Panel
	endpoint string
	bridge   *bridge.Bridge
	files    host.FileRepository
	handler  http.Handler
}

func newVideo(env *config.Env) (*videoRuntime, error) {
	base := env.String("FLINT_BASE_PATH", "/admin")
	if base == "" {
		base = "/admin"
	}
	if !strings.HasPrefix(base, "/") || strings.HasPrefix(base, "//") || path.Clean(base) != base {
		return nil, errors.New("starter video requires a canonical Flint base path")
	}
	v := &videoRuntime{endpoint: strings.TrimRight(base, "/") + videoPath}
	var err error
	v.bridge, err = bridge.New(bridge.Config{
		Endpoint: v.endpoint, ChunkSize: videoChunk, Strategy: videoStrategy, FileType: host.FileTypeVideo,
		ResolveSlot: func(ctx context.Context, t resource.UploadTarget) (bridge.Binding, error) {
			if t.Resource != videoResource || t.Field != videoField {
				return bridge.Binding{}, resource.ErrNotFound
			}
			actor, err := v.allowSlot(ctx, t.RecordID)
			if err != nil {
				return bridge.Binding{}, err
			}
			id, _ := strconv.ParseInt(t.RecordID, 10, 64)
			return bridge.Binding{ObjectType: videoEntity, ObjectID: id, UserID: actor}, nil
		},
		LookupFile: func(ctx context.Context, id int64) (host.File, error) {
			if v.files == nil {
				return host.File{}, errors.New("starter video backend has not started")
			}
			return v.files.GetByID(ctx, id)
		},
		MatchStorage: func(file host.File) bool {
			return strings.HasPrefix(file.GetData().Presets["main"].RelativePath, videoPrefix+"/")
		},
	})
	return v, err
}

func (v *videoRuntime) options() bootstrap.ProductVideo {
	permission := flint.ResourcePermission(videoResource, resource.Update)
	serve := web.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if v.handler == nil {
			http.Error(w, "Upload backend unavailable.", http.StatusServiceUnavailable)
			return
		}
		v.handler.ServeHTTP(w, r)
	}))
	return bootstrap.ProductVideo{
		Profile: resource.Upload{
			Directory: videoPrefix, Preview: "video", Mode: resource.TUS, MediaTypes: []string{videoMIME},
			MaxBytes: videoLimit, Resumable: v.bridge,
		},
		Transport: flint.Module{ID: "starter.product-video", Routes: []flint.Route{
			{Method: http.MethodOptions, Path: videoPath, Permission: permission, Handler: serve},
			{Method: http.MethodPost, Path: videoPath, Permission: permission, Handler: serve},
			{Method: http.MethodHead, Path: videoPath + "/{upload}", Permission: permission, Handler: serve},
			{Method: http.MethodPatch, Path: videoPath + "/{upload}", Permission: permission, Handler: serve},
			{Method: http.MethodPost, Path: videoPath + "/{upload}/complete", Permission: permission, Handler: serve},
		}},
	}
}

func (v *videoRuntime) allowSlot(ctx context.Context, raw string) (int64, error) {
	p, present := flint.PrincipalFrom(ctx)
	id, err := strconv.ParseInt(raw, 10, 64)
	if !present || p.Namespace != "flint-admin" || err != nil || id <= 0 || strconv.FormatInt(id, 10) != raw {
		return 0, resource.ErrForbidden
	}
	actor, err := strconv.ParseInt(p.Subject, 10, 64)
	if err != nil || actor <= 0 {
		return 0, resource.ErrForbidden
	}
	for _, op := range []resource.Operation{resource.List, resource.Update} {
		if err := v.panel.CheckAccess(ctx, flint.ResourcePermission(videoResource, op)); err != nil {
			return 0, err
		}
	}
	// Each protected route supplies the same resource Update permission as the
	// edit form/receipt. The sample has one shared product catalog.
	writer := db.From(ctx).Writer()
	if _, err := model.Query[models.DemoProduct]().On(writer).Find(ctx, id); err != nil {
		if db.IsNotFound(err) {
			return 0, resource.ErrNotFound
		}
		return 0, err
	}
	return actor, nil
}

func uploadActor(ctx context.Context, metadata map[string]string) (host.UploadContext, error) {
	p, present := flint.PrincipalFrom(ctx)
	if !present || p.Namespace != "flint-admin" {
		return host.UploadContext{}, resource.ErrForbidden
	}
	actor, err := strconv.ParseInt(p.Subject, 10, 64)
	if err != nil || actor <= 0 {
		return host.UploadContext{}, resource.ErrForbidden
	}
	// The slot remains bound to the same actor across session rotation.
	user := host.UserID(uuid.NewSHA1(uuid.NameSpaceURL, []byte("flint-starter/product-video/admin/"+p.Subject)))
	return host.UploadContext{UserID: actor, UserUUID: user, Metadata: metadata}, nil
}

func (v *videoRuntime) authorizeVideo(ctx context.Context, actor host.UploadContext, _ string, file host.File) error {
	if file.ObjectType != videoEntity {
		return resource.ErrForbidden
	}
	current, err := v.allowSlot(ctx, strconv.FormatInt(file.ObjectID.Int64(), 10))
	if err != nil {
		return err
	}
	if current != actor.UserID {
		return resource.ErrForbidden
	}
	return nil
}

type mp4Strategy struct{ runtime *videoRuntime }

func (s mp4Strategy) CanUpload(ctx context.Context, actor host.UploadContext) error {
	if actor.Metadata["entity_type"] != videoEntity.String() {
		return resource.ErrForbidden
	}
	id, err := s.runtime.allowSlot(ctx, actor.Metadata["entity_id"])
	if err != nil || id != actor.UserID {
		return resource.ErrForbidden
	}
	return nil
}

func (mp4Strategy) GetConfig(context.Context, host.UploadContext) *host.FileUploadConfig {
	return &host.FileUploadConfig{
		AllowedExtensions: []string{".mp4"}, AllowedMimeTypes: map[string][]string{".mp4": {videoMIME}}, MaxFileSize: videoLimit,
	}
}

func (mp4Strategy) GetAfterJobs(context.Context, host.UploadContext) ([]host.FileEventAfterJob, error) {
	return nil, nil
}

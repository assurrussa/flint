package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/assurrussa/gouploads/host"
	"github.com/google/uuid"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
	bridge "github.com/assurrussa/flint/integrations/gouploads"
	"github.com/assurrussa/flint/resource"
)

const (
	videoPrefix   = "demo-product-videos"
	videoMIME     = "video/mp4"
	videoStrategy = "starter-video"
	videoRoute    = "/media/tus"
	videoChunk    = 1 << 20
	videoLimit    = 100 << 20
)

type videoRuntime struct {
	panel         *flint.Panel
	endpoint      string
	bridge        *bridge.Bridge
	targets       map[host.ObjectType]resource.ResumableUploadField
	files         host.FileRepository
	handler       http.Handler
	queueSnapshot func(context.Context) (flint.QueueSnapshot, error)
	live          *uploadRealtime
	processing    *videoProcessing
	writer        *db.DB
	final         *videoStorage
}

func newVideo(env *config.Env) (*videoRuntime, error) {
	return newVideoWithProcessing(env, nil)
}

func newVideoWithProcessing(env *config.Env, processing *videoProcessing) (*videoRuntime, error) {
	base := env.String("FLINT_BASE_PATH", "/admin")
	if base == "" {
		base = "/admin"
	}
	if !strings.HasPrefix(base, "/") || strings.HasPrefix(base, "//") || path.Clean(base) != base {
		return nil, errors.New("starter video requires a canonical Flint base path")
	}
	v := &videoRuntime{endpoint: strings.TrimRight(base, "/") + videoRoute, processing: processing}
	alternate := ""
	if processing != nil {
		var err error
		alternate, err = processing.strategy()
		if err != nil {
			return nil, err
		}
	}
	var err error
	v.bridge, err = bridge.New(bridge.Config{
		Endpoint: v.endpoint, ChunkSize: videoChunk, Strategy: videoStrategy, FileType: host.FileTypeVideo,
		AlternateStrategy: alternate,
		ResolveSlot: func(ctx context.Context, target resource.UploadTarget) (bridge.Binding, error) {
			kind := slotType(target)
			if _, err := v.settings(ctx, kind, target.RecordID); err != nil {
				return bridge.Binding{}, err
			}
			actor, err := v.uploadActor(ctx, nil)
			if err != nil {
				return bridge.Binding{}, err
			}
			id, err := strconv.ParseInt(target.RecordID, 10, 64)
			if err != nil || id <= 0 || strconv.FormatInt(id, 10) != target.RecordID {
				return bridge.Binding{}, resource.ErrNotFound
			}
			return bridge.Binding{ObjectType: kind, ObjectID: id, UserID: actor.UserID}, nil
		},
		LookupFile: func(ctx context.Context, id int64) (host.File, error) {
			if v.files == nil {
				return host.File{}, errors.New("starter video backend has not started")
			}
			return v.files.GetByID(ctx, id)
		},
		MatchStorage: v.matchesFinal,
	})
	return v, err
}

// A GoUploads object type identifies a field independently of the row ID.
// Hashing accepts any Flint key without conflating punctuation or delimiters.
func slotType(target resource.UploadTarget) host.ObjectType {
	digest := sha256.Sum256([]byte(target.Resource + "\x00" + target.Field))
	return host.ObjectType(fmt.Sprintf("flint_%x", digest[:24]))
}

func (v *videoRuntime) loadFields() error {
	v.targets = make(map[host.ObjectType]resource.ResumableUploadField)
	for _, field := range v.panel.ResumableUploadFields() {
		if other, ok := field.Settings.Resumable.(*videoRuntime); !ok || other != v {
			continue
		}
		target := resource.UploadTarget{Resource: field.Resource, Field: field.Field}
		for _, mime := range field.Settings.MediaTypes {
			if !slices.Contains([]string{videoMIME, "video/webm"}, mime) {
				return fmt.Errorf("unsupported video type %q for %s.%s", mime, target.Resource, target.Field)
			}
		}
		kind := slotType(target)
		if _, duplicate := v.targets[kind]; duplicate {
			return errors.New("duplicate resumable field binding")
		}
		v.targets[kind] = field
	}
	if v.processing != nil {
		for kind := range v.processing.slots {
			if _, configured := v.targets[kind]; !configured {
				return errors.New("a starter processing field is not an installed TUS video field")
			}
		}
	}
	return nil
}

func (v *videoRuntime) options() bootstrap.DemoVideo {
	serve := web.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if v.handler == nil {
			http.Error(w, "Upload backend unavailable.", http.StatusServiceUnavailable)
			return
		}
		v.handler.ServeHTTP(w, r)
	}))
	return bootstrap.DemoVideo{
		Live: v.live != nil,
		Profile: resource.Upload{
			Directory: videoPrefix, Preview: "video", Mode: resource.TUS, MediaTypes: []string{videoMIME},
			MaxBytes: videoLimit, Resumable: v,
		},
		Transport: flint.Module{ID: "starter.video", Routes: []flint.Route{
			{Method: http.MethodOptions, Path: videoRoute, Handler: serve},
			{Method: http.MethodPost, Path: videoRoute, Handler: serve},
			{Method: http.MethodHead, Path: videoRoute + "/{upload}", Handler: serve},
			{Method: http.MethodPatch, Path: videoRoute + "/{upload}", Handler: serve},
			{Method: http.MethodPost, Path: videoRoute + "/{upload}/complete", Handler: serve},
		}},
	}
}

func (v *videoRuntime) settings(ctx context.Context, kind host.ObjectType, id string) (resource.Upload, error) {
	field, ok := v.targets[kind]
	if !ok {
		return resource.Upload{}, resource.ErrNotFound
	}
	return v.panel.AuthorizeResumableUpload(ctx, resource.UploadTarget{Resource: field.Resource, Field: field.Field, RecordID: id})
}

func (v *videoRuntime) uploadActor(ctx context.Context, metadata map[string]string) (host.UploadContext, error) {
	p, _ := flint.PrincipalFrom(ctx)
	return uploadActor(p, metadata)
}

func uploadActor(p flint.Principal, metadata map[string]string) (host.UploadContext, error) {
	if p.Namespace != "flint-admin" {
		return host.UploadContext{}, resource.ErrForbidden
	}
	actor, err := strconv.ParseInt(p.Subject, 10, 64)
	if err != nil || actor <= 0 || strconv.FormatInt(actor, 10) != p.Subject {
		return host.UploadContext{}, resource.ErrForbidden
	}
	return host.UploadContext{UserID: actor, UserUUID: uploadActorID(actor), Metadata: metadata}, nil
}

func uploadActorID(id int64) host.UserID {
	return host.UserID(uuid.NewSHA1(uuid.NameSpaceURL, []byte("flint-starter/admin/"+strconv.FormatInt(id, 10))))
}

func (v *videoRuntime) authorizeVideo(ctx context.Context, _ host.UploadContext, _ string, file host.File) error {
	_, err := v.settings(ctx, file.ObjectType, strconv.FormatInt(file.ObjectID.Int64(), 10))
	return err
}

type mp4Strategy struct {
	runtime    *videoRuntime
	processing string
}

func (s mp4Strategy) CanUpload(ctx context.Context, actor host.UploadContext) error {
	_, err := s.settings(ctx, actor)
	return err
}

func (s mp4Strategy) GetConfig(ctx context.Context, actor host.UploadContext) *host.FileUploadConfig {
	field, err := s.settings(ctx, actor)
	if err != nil {
		return nil
	}
	cfg := &host.FileUploadConfig{MaxFileSize: field.MaxBytes, AllowedMimeTypes: make(map[string][]string)}
	for _, mime := range field.MediaTypes {
		ext := ".mp4"
		if mime == "video/webm" {
			ext = ".webm"
		}
		cfg.AllowedExtensions = append(cfg.AllowedExtensions, ext)
		cfg.AllowedMimeTypes[ext] = []string{mime}
	}
	return cfg
}

func (s mp4Strategy) settings(ctx context.Context, actor host.UploadContext) (resource.Upload, error) {
	kind := host.ObjectType(actor.Metadata["entity_type"])
	field, err := s.runtime.settings(ctx, kind, actor.Metadata["entity_id"])
	if err != nil {
		return resource.Upload{}, err
	}
	if s.processing != "" && !s.runtime.processing.allows(kind) {
		return resource.Upload{}, resource.ErrForbidden
	}
	return field, nil
}

func (s mp4Strategy) GetAfterJobs(_ context.Context, actor host.UploadContext) ([]host.FileEventAfterJob, error) {
	if s.processing == "" {
		return nil, nil
	}
	return []host.FileEventAfterJob{{
		JobName: resizeAdmissionJob, UserID: actor.UserUUID,
		Meta: map[string]any{"profileVersion": s.processing},
	}}, nil
}

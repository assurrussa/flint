package gouploads

import (
	"context"
	"errors"
	"path"

	"github.com/assurrussa/gouploads/host"
	"github.com/assurrussa/outbox/outbox"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/ext"
	"github.com/assurrussa/flint/resource"
)

func (v *moduleRuntime) authorize(ctx context.Context, _ host.UploadContext, _ string, file host.File) error {
	target, err := v.target(ctx, file.ObjectType, file.ObjectID.Int64())
	if err != nil {
		return err
	}
	_, err = ext.Media(v.panel).AuthorizeUpload(ctx, target)
	return err
}

type videoStrategy struct {
	runtime    *moduleRuntime
	processing bool
}

func (s videoStrategy) field(ctx context.Context, actor host.UploadContext) (resource.Upload, error) {
	id, err := numericID(actor.Metadata["entity_id"])
	if err != nil {
		return resource.Upload{}, err
	}
	target, err := s.runtime.target(ctx, host.ObjectType(actor.Metadata["entity_type"]), id)
	if err != nil {
		return resource.Upload{}, err
	}
	return ext.Media(s.runtime.panel).AuthorizeUpload(ctx, target)
}

func (s videoStrategy) CanUpload(ctx context.Context, actor host.UploadContext) error {
	_, err := s.field(ctx, actor)
	return err
}

func (s videoStrategy) GetConfig(ctx context.Context, actor host.UploadContext) *host.FileUploadConfig {
	field, err := s.field(ctx, actor)
	if err != nil {
		return nil
	}
	return videoFileConfig(field)
}

func supportedTUSExtensions(mime string) ([]string, bool) {
	switch mime {
	case mimeMP4:
		return []string{".mp4"}, true
	case "video/webm":
		return []string{".webm"}, true
	case "image/jpeg":
		return []string{".jpg", ".jpeg"}, true
	case "image/png":
		return []string{".png"}, true
	case "image/webp":
		return []string{".webp"}, true
	case "image/gif":
		return []string{".gif"}, true
	default:
		return nil, false
	}
}

func videoFileConfig(field resource.Upload) *host.FileUploadConfig {
	cfg := &host.FileUploadConfig{MaxFileSize: field.MaxBytes, AllowedMimeTypes: make(map[string][]string)}
	for _, mime := range field.MediaTypes {
		exts, ok := supportedTUSExtensions(mime)
		if !ok {
			continue
		}
		for _, ext := range exts {
			cfg.AllowedExtensions = append(cfg.AllowedExtensions, ext)
			cfg.AllowedMimeTypes[ext] = append(cfg.AllowedMimeTypes[ext], mime)
		}
	}
	return cfg
}

const (
	inlineJob      = "flint.gouploads.richtext.original"
	replacementJob = "flint.gouploads.replacement.ready"
)

func (s videoStrategy) GetAfterJobs(_ context.Context, actor host.UploadContext) ([]host.FileEventAfterJob, error) {
	name := replacementJob
	kind := host.ObjectType(actor.Metadata["entity_type"])
	var meta map[string]any
	if s.runtime.targets[kind].Inline {
		name = inlineJob
	}
	if dest := actor.Metadata[ownedDestination]; dest != "" && !s.processing &&
		dest == s.runtime.final.finals[kind].identity {
		meta = map[string]any{ownedDestination: dest}
	}
	jobs := host.NewFileEventAfterJobs(name, actor.UserUUID, meta)
	if s.processing {
		jobs = append(jobs, s.runtime.owner.options.Processing.AfterJob(actor.UserUUID))
	}
	return jobs, nil
}

type originalCompleted struct {
	outbox.DefaultJob
	runtime *moduleRuntime
	name    string
}

func (j originalCompleted) Name() string { return j.name }
func (j originalCompleted) Handle(ctx context.Context, payload string) error {
	event, err := host.UnmarshalAfterProcessPayload(payload)
	if err != nil || event.EventType != j.name || event.FileID <= 0 || event.UserID.IsZero() {
		return outbox.Permanent(errors.New("gouploads: invalid original completion job"))
	}
	v := j.runtime
	file, err := v.files.GetByID(ctx, event.FileID)
	if err != nil {
		return err
	}
	if file.ID == 0 || file.DeletedAt.Valid {
		return nil
	}
	field, installed := v.targets[file.ObjectType]
	if file.ID != event.FileID || file.UserID == nil || v.actorUUID(*file.UserID) != event.UserID ||
		!installed || field.Inline != (j.name == inlineJob) {
		return outbox.Permanent(errors.New("gouploads: original no longer matches its field and actor"))
	}
	dest, _ := event.Meta[ownedDestination].(string)
	if dest != "" && dest == v.final.finals[file.ObjectType].identity {
		if err := v.markOwned(ctx, file, field.Inline, dest); err != nil {
			return err
		}
	}
	if field.Inline {
		return v.owner.CompleteRichTextOriginal(ctx, file)
	}
	return v.recordReplacement(ctx, file)
}

// Processing reports a derivative only for the server-resolved original of the
// requested record and field. The caller owns read authorization for that row.
func (u *Uploads) Processing(
	ctx context.Context, target resource.UploadTarget, original string,
) (resource.ProcessingResult, error) {
	v, err := u.runtime()
	if err != nil {
		return resource.ProcessingResult{}, err
	}
	file, err := v.originalFile(ctx, target, original)
	if err != nil || file.ID == 0 {
		return resource.ProcessingResult{}, err
	}
	if u.options.SavedProcessing != nil {
		if result := u.options.SavedProcessing(file, original); result.State != "" {
			return result, nil
		}
	}
	if u.options.Processing == nil {
		return resource.ProcessingResult{}, nil
	}
	result, err := u.options.Processing.Status(ctx, file, original)
	if err != nil || result.State != "" || u.options.SavedProcessing == nil {
		return result, err
	}
	// A worker can commit a result, then acknowledge its job between reads.
	file, err = v.originalFile(ctx, target, original)
	if err != nil || file.ID == 0 {
		return resource.ProcessingResult{}, err
	}
	return u.options.SavedProcessing(file, original), nil
}

// RetryProcessing submits another compression attempt for a saved, authorized
// original on a processor that supports retries. The caller resolves original
// on the server from the current record or an authorized inline attachment.
func (u *Uploads) RetryProcessing(ctx context.Context, target resource.UploadTarget, original string) error {
	v, err := u.runtime()
	if err != nil {
		return err
	}
	if _, err = ext.Media(v.panel).AuthorizeUpload(ctx, target); err != nil {
		return err
	}
	retry, ok := u.options.Processing.(interface {
		Retry(ctx context.Context, file host.File, original string) error
	})
	if !ok {
		return resource.ErrNotFound
	}
	file, err := v.originalFile(ctx, target, original)
	if err != nil {
		return err
	}
	if file.ID == 0 {
		return resource.ErrNotFound
	}
	if err := v.retainForProcessing(ctx, file.ID); err != nil {
		return err
	}
	return db.AfterCommit(ctx, func(committed context.Context) error {
		return retry.Retry(committed, file, original)
	})
}

func (v *moduleRuntime) originalFile(ctx context.Context, target resource.UploadTarget, original string) (host.File, error) {
	kind := v.slotType(target)
	if _, ok := v.targets[kind]; !ok {
		return host.File{}, resource.ErrNotFound
	}
	id, err := v.recordID(ctx, target, false)
	if errors.Is(err, resource.ErrNotFound) {
		return host.File{}, nil
	}
	if err != nil {
		return host.File{}, err
	}
	row, err := db.Table(uploadFiles).On(v.writer.Within(ctx).Writer()).
		WhereEq("object_type", kind.String()).WhereEq("object_id", id).WhereEq("folder_path", path.Dir(original)).
		WhereEq("filename", path.Base(original)).WhereNull("deleted_at").Value[int64](ctx, "id")
	if db.IsNotFound(err) {
		return host.File{}, nil
	}
	if err != nil {
		return host.File{}, err
	}
	file, err := v.files.GetByID(ctx, row)
	if err != nil {
		return host.File{}, err
	}
	_, key, ok := v.final.originalForResize(file)
	if !ok || key != original || file.ObjectType != kind || file.ObjectID.Int64() != id {
		return host.File{}, nil
	}
	return file, nil
}

package crud

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/resourcefiles"
	"github.com/assurrussa/flint/resource"
)

func (h resourceHandler) readFormMutation(r *web.Request, operation resource.Operation) (resource.Mutation, *web.Response) {
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if media != "multipart/form-data" {
		mutation, invalid := panelweb.ReadJSON[resource.Mutation](r)
		if invalid != nil {
			return mutation, invalid
		}
		return h.resolveReceipts(r, operation, mutation)
	}
	var zero resource.Mutation
	var form struct {
		Mutation     string                   `json:"mutation"`
		Files        map[string][]*web.Upload `json:"files"`
		ProcessFiles string                   `json:"processFiles"`
	}
	if err := r.BindInto(&form); err != nil {
		return zero, panelweb.CodedResponseError(r, http.StatusBadRequest, "invalid_request", "Invalid panel request.")
	}
	mutation, invalid := panelweb.ReadJSONBody[resource.Mutation](r, strings.NewReader(form.Mutation))
	if invalid != nil {
		return zero, invalid
	}
	var receiptFailure *web.Response
	mutation, receiptFailure = h.resolveReceipts(r, operation, mutation)
	if receiptFailure != nil || len(form.Files) == 0 && form.ProcessFiles == "" {
		return mutation, receiptFailure
	}

	settings, invalid := h.checkUploads(r, operation, mutation, form.Files)
	if invalid != nil {
		return zero, invalid
	}
	mutation.ProcessMultipartFiles, invalid = h.multipartProcessingChoices(r, form.ProcessFiles, settings, form.Files)
	if invalid != nil {
		return zero, invalid
	}
	if len(form.Files) == 0 {
		return mutation, nil
	}
	if mutation.StoredFiles == nil {
		mutation.StoredFiles = make(map[string]string, len(form.Files))
	}
	for key, uploads := range form.Files {
		if operation == resource.Create && settings[key].FilenameField != "" {
			applyFilename := true
			if scoped, ok := h.fieldScoped(); ok && scoped.HasFieldPolicy() {
				applyFilename = scoped.AuthorizeFieldAccess(r, "", settings[key].FilenameField, resource.Create) == nil
			}
			if applyFilename {
				applyFilenameDefault(&mutation, settings[key].FilenameField, uploads[0].Name)
			}
		}
		// A non-empty placeholder allows the ordinary validator to check all
		// other values before the disk write. Only actual keys reach the model.
		mutation.StoredFiles[key] = "pending"
	}
	mediaCap, ok := h.media()
	if !ok {
		return zero, h.resourceError(r, resource.ErrNotFound)
	}
	if err := mediaCap.PreflightUpload(r, r.PathValue("id"), operation, mutation); err != nil {
		return zero, h.resourceError(r, err)
	}
	for key, uploads := range form.Files {
		field := settings[key]
		path, err := uploads[0].Store(r, fileDisk(r, field), field.Directory)
		if err != nil {
			return zero, h.resourceError(r, err)
		}
		// Neither a previous file nor a possibly committed new key is removed
		// as part of failure handling. Object retention is a host decision.
		mutation.StoredFiles[key] = path
	}
	return mutation, nil
}

func multipartProcessingMode(settings *resource.Upload) string {
	if settings == nil || settings.Processing == nil {
		return ""
	}
	if mode, ok := settings.Processing.(resource.FileProcessingMode); ok && mode.Automatic() {
		return "automatic"
	}
	return "manual"
}

func (h resourceHandler) multipartProcessingChoices(
	r *web.Request, raw string, settings map[string]*resource.Upload, files map[string][]*web.Upload,
) (map[string]bool, *web.Response) {
	if raw == "" {
		return nil, nil
	}
	requested, invalid := panelweb.ReadJSONBody[[]string](r, strings.NewReader(raw))
	if invalid != nil {
		return nil, invalid
	}
	choices := make(map[string]bool, len(requested))
	for _, key := range requested {
		if choices[key] || len(files[key]) != 1 || multipartProcessingMode(settings[key]) != "manual" {
			return nil, h.resourceError(r, &resource.ValidationError{Fields: map[string]string{
				"_form": "The request contains an invalid file processing choice.",
			}})
		}
		choices[key] = true
	}
	return choices, nil
}

func (h resourceHandler) checkUploads(
	r *web.Request, op resource.Operation, mutation resource.Mutation, files map[string][]*web.Upload,
) (map[string]*resource.Upload, *web.Response) {
	settings := make(map[string]*resource.Upload)
	for _, field := range h.fileFields {
		write := op == resource.Create && field.Create || op == resource.Update && field.Update
		if field.Upload.Mode == resource.Multipart && write {
			settings[field.Key] = field.Upload
		}
	}
	problems := make(map[string]string)
	scoped, hasPolicy := h.fieldScoped()
	hasPolicy = hasPolicy && scoped.HasFieldPolicy()
	for key, uploads := range files {
		field := settings[key]
		if field == nil {
			problems["_form"] = "The request contains an unknown file field."
			continue
		}
		if hasPolicy {
			if err := scoped.AuthorizeFieldAccess(db.Writer(r), r.PathValue("id"), key, op); err != nil {
				return nil, h.resourceError(r, err)
			}
		}
		if _, duplicate := mutation.Values[key]; duplicate || len(uploads) != 1 || uploads[0] == nil {
			problems[key] = "Choose one file to upload."
		} else if err := resourcefiles.Validate(uploads[0], field); err != nil {
			problems[key] = err.Error()
		}
	}
	if len(problems) != 0 {
		return nil, h.resourceError(r, &resource.ValidationError{Fields: problems})
	}
	return settings, nil
}

func (h resourceHandler) formDescriptorFor(
	ctx context.Context, id string, op resource.Operation,
) (resource.Descriptor, error) {
	descriptor, err := h.descriptorFor(ctx, id, op)
	if err != nil {
		return resource.Descriptor{}, err
	}
	descriptor.Fields = slices.Clone(descriptor.Fields)
	for i, field := range descriptor.Fields {
		if field.Upload == nil || field.Upload.Mode != resource.Multipart {
			continue
		}
		mediaTypes := resourcefiles.MultipartMediaTypes(field.Upload)
		mode := multipartProcessingMode(field.Upload)
		if len(mediaTypes) < len(field.Upload.MediaTypes) || mode != field.Upload.ProcessingMode {
			upload := *field.Upload
			upload.MediaTypes = mediaTypes
			upload.ProcessingMode = mode
			descriptor.Fields[i].Upload = &upload
		}
	}
	return descriptor, nil
}

func fileDisk(r *web.Request, field *resource.Upload) *storage.Disk {
	disk := storage.From(r)
	if field.Disk != "" {
		return disk.Disk(field.Disk)
	}
	return disk
}

func (h resourceHandler) fileLinks(r *web.Request, record *resource.Record, list bool) map[string]panelweb.ResourceFileInfo {
	var files map[string]panelweb.ResourceFileInfo
	for _, field := range h.fileFields {
		key, ok := record.Values[field.Key].(string)
		if field.Upload == nil || !ok || key == "" {
			continue
		}
		record.Values[field.Key] = h.recordURL(r, record.ID) + "/files/" + url.PathEscape(field.Key)
		if field.Upload.Preview != resource.PreviewMedia {
			continue
		}
		if files == nil {
			files = make(map[string]panelweb.ResourceFileInfo)
		}
		media := resource.RichTextMediaMIME(key)
		kind, _, _ := strings.Cut(media, "/")
		if media == "" {
			media, _, _ = strings.Cut(mime.TypeByExtension(path.Ext(key)), ";")
		}
		info := panelweb.ResourceFileInfo{MIME: media, Preview: kind}
		if list && field.Upload.ShowSizeOnIndex && field.Read && !field.HideOnIndex &&
			resourcefiles.ValidObjectKey(field.Upload, key) {
			if metadata, err := fileDisk(r, field.Upload).Stat(r.Context(), key); err == nil && metadata.Size >= 0 {
				info.Size = &metadata.Size
			}
		}
		files[field.Key] = info
	}
	return files
}

func (h resourceHandler) file(r *web.Request) *web.Response {
	fieldKey := r.PathValue("field")
	for _, field := range h.fileFields {
		if !field.Read || field.Key != fieldKey || field.Upload == nil {
			continue
		}
		mediaCap, ok := h.media()
		if !ok {
			return web.Abort(http.StatusNotFound)
		}
		key, err := mediaCap.FileKey(r, r.PathValue("id"), fieldKey)
		if err != nil {
			return h.resourceError(r, err)
		}

		return h.serveStoredFile(r, field, key)
	}
	return web.Abort(http.StatusNotFound)
}

const primaryFileVariant = "primary"

func (h resourceHandler) serveStoredFile(r *web.Request, field resource.Field, key string) *web.Response {
	query := r.URL.Query()
	variant := query.Get("variant")
	media := resource.RichTextMediaMIME(key)
	disk := fileDisk(r, field.Upload)
	switch {
	case variant == "metadata" && field.Upload.Preview == resource.PreviewMedia:
		return fileMetadata(r, disk, key)
	case variant == "processed":
		derivative, err := h.processingResult(r, field.Upload, h.uploadTarget(r.PathValue("id"), field.Key), key)
		if err != nil {
			return h.resourceError(r, err)
		}
		if derivative.State != resource.ProcessingReady {
			return web.Abort(http.StatusNotFound)
		}
		key = derivative.Key
	case variant == "preview":
		if field.Upload.Preview != resource.PreviewMedia || media == "" {
			return web.Abort(http.StatusNotFound)
		}
		preview, err := h.managedResult(r, field.Upload, h.uploadTarget(r.PathValue("id"), field.Key), key, "preview")
		if err != nil {
			return h.resourceError(r, err)
		}
		if preview.State == resource.ProcessingReady {
			key, media = preview.Key, resource.RichTextMediaMIME(preview.Key)
		}
	case variant == primaryFileVariant:
		if field.Upload.Preview != resource.PreviewMedia || media == "" {
			return web.Abort(http.StatusNotFound)
		}
	case query.Has("variant"):
		return web.Abort(http.StatusNotFound)
	}
	var response *web.Response
	switch {
	case variant == "preview", variant == primaryFileVariant:
		response = web.DiskFile(disk, key).
			WithHeader("Content-Type", media).WithHeader("Content-Disposition", "inline").
			WithHeader("X-Content-Type-Options", "nosniff")
	case variant == "processed", field.Upload.Preview == "", field.Upload.Preview == resource.PreviewMedia:
		response = web.DiskDownload(disk, key, "")
	default:
		response = web.DiskFile(disk, key)
	}
	return response.WithHeader("Cache-Control", "private, no-store")
}

func fileMetadata(r *web.Request, disk *storage.Disk, key string) *web.Response {
	metadata, err := disk.Stat(r.Context(), key)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrInvalid) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]int64{"size": metadata.Size}).WithHeader("Cache-Control", "private, no-store")
}

func (h resourceHandler) processingResult(
	r *web.Request, settings *resource.Upload, target resource.UploadTarget, original string,
) (resource.ProcessingResult, error) {
	if result, err := h.managedResult(r, settings, target, original, ""); err != nil || result.State != "" {
		return result, err
	}
	return legacyProcessingResult(r, settings, target, original)
}

func legacyProcessingResult(
	r *web.Request, settings *resource.Upload, target resource.UploadTarget, original string,
) (resource.ProcessingResult, error) {
	processor, ok := settings.Resumable.(resource.UploadProcessing)
	if !ok {
		return resource.ProcessingResult{}, nil
	}
	result, err := processor.Processing(r, target, original)
	if err != nil {
		return resource.ProcessingResult{}, err
	}
	if result.State == resource.ProcessingReady && (!fs.ValidPath(result.Key) || result.Key == original ||
		strings.Contains(result.Key, "\\") || !strings.HasPrefix(result.Key, settings.Directory+"/")) {
		return resource.ProcessingResult{}, resource.ErrNotFound
	}
	return result, nil
}

func (h resourceHandler) managedResult(
	r *web.Request, settings *resource.Upload, target resource.UploadTarget, current, variant string,
) (resource.ProcessingResult, error) {
	result, err := settings.LookupRendition(r, target, current, variant)
	if result.State == resource.ProcessingReady && (!fs.ValidPath(result.Key) ||
		strings.Contains(result.Key, "\\") || path.Dir(result.Key) != path.Dir(current) ||
		resource.RichTextMediaMIME(result.Key) == "") {
		return resource.ProcessingResult{}, resource.ErrNotFound
	}
	return result, err
}

func applyFilenameDefault(mutation *resource.Mutation, target, filename string) {
	if target == "" {
		return
	}
	if raw, ok := mutation.Values[target]; ok {
		var label string
		// Preserve explicit values and let the ordinary validator reject invalid types.
		if json.Unmarshal(raw, &label) != nil || strings.TrimSpace(label) != "" {
			return
		}
	}
	name := path.Base(strings.ReplaceAll(filename, "\\", "/"))
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, name))
	if name == "" || name == "." || name == ".." || name == "/" {
		return
	}
	// Keep the default within a portable Laravel string column.
	for len(name) > 255 {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	raw, err := json.Marshal(name)
	if err != nil {
		return
	}
	if mutation.Values == nil {
		mutation.Values = make(map[string]json.RawMessage)
	}
	mutation.Values[target] = raw
}

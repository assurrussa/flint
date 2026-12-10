package crud

import (
	"encoding/json"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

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
		Mutation string                   `json:"mutation"`
		Files    map[string][]*web.Upload `json:"files"`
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
	if receiptFailure != nil || len(form.Files) == 0 {
		return mutation, receiptFailure
	}

	settings, invalid := h.checkUploads(r, operation, mutation, form.Files)
	if invalid != nil {
		return zero, invalid
	}
	if mutation.StoredFiles == nil {
		mutation.StoredFiles = make(map[string]string, len(form.Files))
	}
	for key, uploads := range form.Files {
		if operation == resource.Create {
			applyFilenameDefault(&mutation, settings[key].FilenameField, uploads[0].Name)
		}
		// A non-empty placeholder allows the ordinary validator to check all
		// other values before the disk write. Only actual keys reach the model.
		mutation.StoredFiles[key] = "pending"
	}
	if err := h.resource.PreflightUpload(r, r.PathValue("id"), operation, mutation); err != nil {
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
	for key, uploads := range files {
		field := settings[key]
		if field == nil {
			problems["_form"] = "The request contains an unknown file field."
			continue
		}
		if _, duplicate := mutation.Values[key]; duplicate || len(uploads) != 1 || uploads[0] == nil {
			problems[key] = "Choose one file to upload."
		} else if err := resourcefiles.Validate(uploads[0], field.MaxBytes, field.MediaTypes); err != nil {
			problems[key] = err.Error()
		}
	}
	if len(problems) != 0 {
		return nil, h.resourceError(r, &resource.ValidationError{Fields: problems})
	}
	return settings, nil
}

func fileDisk(r *web.Request, field *resource.Upload) *storage.Disk {
	disk := storage.From(r)
	if field.Disk != "" {
		return disk.Disk(field.Disk)
	}
	return disk
}

func (h resourceHandler) fileLinks(r *web.Request, record *resource.Record) {
	for _, field := range h.fileFields {
		if field.Upload != nil {
			if key, ok := record.Values[field.Key].(string); ok && key != "" {
				record.Values[field.Key] = h.recordURL(r, record.ID) + "/files/" + url.PathEscape(field.Key)
			}
		}
	}
}

func (h resourceHandler) file(r *web.Request) *web.Response {
	fieldKey := r.PathValue("field")
	for _, field := range h.fileFields {
		if !field.Read || field.Key != fieldKey || field.Upload == nil {
			continue
		}
		key, err := h.resource.FileKey(r, r.PathValue("id"), fieldKey)
		if err != nil {
			return h.resourceError(r, err)
		}

		processed := r.URL.Query().Has("variant")
		if processed {
			if r.URL.Query().Get("variant") != "processed" {
				return web.Abort(http.StatusNotFound)
			}
			derivative, err := h.processingResult(r, field.Upload, h.uploadTarget(r.PathValue("id"), field.Key), key)
			if err != nil {
				return h.resourceError(r, err)
			}
			if derivative.State != resource.ProcessingReady {
				return web.Abort(http.StatusNotFound)
			}
			key = derivative.Key
		}
		disk := fileDisk(r, field.Upload)
		var response *web.Response
		if processed || field.Upload.Preview == "" {
			response = web.DiskDownload(disk, key, "")
		} else {
			response = web.DiskFile(disk, key)
		}
		return response.WithHeader("Cache-Control", "private, no-store")
	}
	return web.Abort(http.StatusNotFound)
}

func (h resourceHandler) processingResult(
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

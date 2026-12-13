package crud

import (
	"encoding/json/v2"
	"errors"
	"mime"
	"net/http"

	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

const importPreviewPath = "/import/preview"

func (h resourceHandler) putImport(r *web.Request, props inertia.Props) error {
	formats := h.resource.ImportFormats()
	target := panelweb.MutationURL(r.Context(), h.collectionURL(r)+importPreviewPath)
	if len(formats) == 0 || target == "" {
		return nil
	}
	if _, err := h.resource.PrepareImport(r); err != nil {
		if errors.Is(err, resource.ErrForbidden) && !errors.Is(err, rbac.ErrUnavailable) {
			return nil
		}
		return err
	}
	props["importPreviewUrl"] = target
	props["importFormats"] = formats
	props["importMaxBytes"] = h.resource.ImportMaxBytes()
	return nil
}

func (h resourceHandler) previewImport(r *web.Request) *web.Response {
	preview, err := h.resource.PrepareImport(r)
	if err != nil {
		return h.resourceError(r, err).WithHeader("Cache-Control", "private, no-store")
	}
	result, err := readImport(r, h.resource.ImportMaxBytes(), preview)
	var response *web.Response
	switch {
	case errors.Is(err, rbac.ErrUnavailable):
		response = h.resourceError(r, err)
	case errors.Is(err, importing.ErrLimit):
		response = panelweb.CodedResponseError(r, http.StatusRequestEntityTooLarge,
			"import_limit", "The import exceeds the configured limits.")
	case errors.Is(err, importing.ErrInvalid):
		response = panelweb.CodedResponseError(r, http.StatusUnprocessableEntity,
			"invalid_import", "Invalid import file or column mapping.")
	case err != nil:
		response = h.resourceError(r, err)
	default:
		response = web.JSON(result)
	}
	return response.WithHeader("Cache-Control", "private, no-store")
}

// Laravel enforces the route's multipart budget and removes its temporary
// files on request completion. Check the file itself before opening it.
func readImport(
	r *web.Request, limit int64, preview func(importing.Request) (importing.Preview, error),
) (importing.Preview, error) {
	var zero importing.Preview
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "multipart/form-data" || r.URL.RawQuery != "" {
		return zero, importing.ErrInvalid
	}
	var form map[string]any
	if err := r.BindInto(&form); err != nil {
		return zero, importing.ErrInvalid
	}
	for key, value := range form {
		if key == "_token" {
			if _, ok := value.(string); !ok {
				return zero, importing.ErrInvalid
			}
		} else if key != "file" && key != "format" && key != "mapping" {
			return zero, importing.ErrInvalid
		}
	}
	upload, ok := form["file"].(*web.Upload)
	if !ok || upload == nil || upload.Size == 0 {
		return zero, importing.ErrInvalid
	}
	if upload.Size > limit {
		return zero, importing.ErrLimit
	}
	format, ok := form["format"].(string)
	if !ok || format == "" {
		return zero, importing.ErrInvalid
	}
	req := importing.Request{Format: excel.Format(format), Size: upload.Size}
	if raw, provided := form["mapping"]; provided {
		// json/v2 rejects duplicate names, including escaped spellings.
		mapping, ok := raw.(string)
		if !ok || json.Unmarshal([]byte(mapping), &req.Mapping) != nil || req.Mapping == nil {
			return zero, importing.ErrInvalid
		}
	}
	file, err := upload.Open()
	if err != nil {
		return zero, err
	}
	defer func() { _ = file.Close() }()
	req.Reader = file
	return preview(req)
}

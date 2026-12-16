package crud

import (
	"errors"
	"net/http"
	"net/url"

	"go.laravel.com/inertia"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const galleryUploadDefaultMaxBytes = 32 << 20

// Laravel limits the entire multipart body. Keep the file budget consistent
// with the route even when the host enforces a smaller request limit.
func galleryMultipartLimit(r *web.Request) int64 {
	if limit := r.Limits().Uploads; limit >= 0 {
		return min(galleryUploadDefaultMaxBytes, max(0, limit-panelweb.UploadFormOverhead))
	}
	return galleryUploadDefaultMaxBytes
}

func (h resourceHandler) galleryCap() (laravelmodel.GalleryResource, bool) {
	v, ok := h.resource.(laravelmodel.GalleryResource)
	return v, ok
}

func (h resourceHandler) installGalleryRoutes(module *panelweb.Module) {
	capRes, ok := h.galleryCap()
	if !ok || !capRes.HasGalleries() {
		return
	}
	base := h.base + "/{id}/gallery/{field}"
	module.Routes = append(module.Routes,
		panelweb.Route{Method: http.MethodGet, ReadOnlyView: true, Path: base, Handler: h.galleryLoad},
		panelweb.FileRoute(base+"/{item}", h.galleryItem, true),
		panelweb.UploadRoute(base+"/upload", h.galleryUpload, galleryUploadDefaultMaxBytes),
		panelweb.Route{Method: http.MethodPost, Path: base + "/tus-status", Handler: h.galleryTUSStatus},
		panelweb.Route{Method: http.MethodPatch, Path: base, Handler: h.gallerySave},
	)
}

func (h resourceHandler) decorateGalleryState(
	r *web.Request, parentID string, state resource.GalleryState,
) resource.GalleryState {
	base := h.recordURL(r, parentID) + "/gallery/" + url.PathEscape(state.Field)
	state.LoadURL = base
	for i := range state.Items {
		itemURL := base + "/" + url.PathEscape(state.Items[i].ID)
		state.Items[i].PreviewURL = itemURL
		state.Items[i].DownloadURL = itemURL + "?download=1"
	}
	if upload := state.Upload; upload != nil && upload.Mode == resource.Multipart {
		upload.MaxBytes = min(upload.MaxBytes, galleryMultipartLimit(r))
		state.CanUpload = state.CanUpload && upload.MaxBytes > 0
	}
	if state.CanSave {
		state.SaveURL = panelweb.MutationURL(r.Context(), base)
		if state.SaveURL == "" {
			state.CanSave = false
			state.CanUpload = false
			state.CanDelete = false
		}
	}
	if !state.CanUpload {
		return state
	}
	path := base + "/upload"
	if state.Upload != nil && state.Upload.Mode == resource.TUS {
		path = base + "/tus-status"
		galleries, ok := h.galleryCap()
		if !ok {
			state.CanUpload = false
			return state
		}
		u := galleries.GalleryTUS(state.Field)
		if u == nil {
			state.CanUpload = false
			return state
		}
		client, err := u.Resumable.Prepare(r, h.uploadTarget(parentID, state.Field))
		if err != nil || !safeTusEndpoint(client.Endpoint) || client.ChunkSize <= 0 {
			state.CanUpload = false
			return state
		}
		state.Upload.TUS = &client
	}
	state.UploadURL = panelweb.MutationURL(r.Context(), path)
	if state.UploadURL == "" {
		state.CanUpload = false
	}
	return state
}

func (h resourceHandler) putGalleries(r *web.Request, props inertia.Props, parentID string) error {
	capRes, ok := h.galleryCap()
	if !ok || !capRes.HasGalleries() {
		return nil
	}
	states := make(map[string]resource.GalleryState)
	for _, field := range capRes.GalleryFields() {
		state, err := capRes.LoadGallery(r.Context(), parentID, field.Key)
		if errors.Is(err, resource.ErrForbidden) || errors.Is(err, resource.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		states[field.Key] = h.decorateGalleryState(r, parentID, state)
	}
	if len(states) > 0 {
		props["galleries"] = states
	}
	return nil
}

func (h resourceHandler) galleryLoad(r *web.Request) *web.Response {
	capRes, ok := h.galleryCap()
	if !ok {
		return h.resourceError(r, resource.ErrNotFound)
	}
	parentID, fieldKey := r.PathValue("id"), r.PathValue("field")
	state, err := capRes.LoadGallery(r.Context(), parentID, fieldKey)
	if err != nil {
		return h.resourceError(r, err)
	}
	return web.JSON(h.decorateGalleryState(r, parentID, state)).WithHeader("Cache-Control", "private, no-store")
}

func (h resourceHandler) galleryItem(r *web.Request) *web.Response {
	capRes, ok := h.galleryCap()
	if !ok {
		return h.resourceError(r, resource.ErrNotFound)
	}
	item, err := capRes.GalleryItemFile(r.Context(), r.PathValue("id"), r.PathValue("field"), r.PathValue("item"))
	if err != nil {
		return h.resourceError(r, err)
	}
	disk := storage.From(r).Disk(item.Disk)
	var response *web.Response
	if r.URL.Query().Get("download") == "1" || item.MIME == "" {
		response = web.DiskDownload(disk, item.Key, item.Label)
	} else {
		response = web.DiskFile(disk, item.Key).
			WithHeader("Content-Type", item.MIME).
			WithHeader("Content-Disposition", "inline")
	}
	return response.
		WithHeader("Cache-Control", "private, no-store").
		WithHeader("X-Content-Type-Options", "nosniff")
}

func (h resourceHandler) galleryUpload(r *web.Request) *web.Response {
	capRes, ok := h.galleryCap()
	if !ok {
		return h.resourceError(r, resource.ErrNotFound)
	}
	var form struct {
		File *web.Upload `json:"file"`
	}
	if err := r.BindInto(&form); err != nil || form.File == nil {
		return panelweb.CodedResponseError(r, http.StatusUnprocessableEntity, panelweb.CheckFieldsCode, "Select a file to upload.")
	}
	if form.File.Size > galleryMultipartLimit(r) {
		return panelweb.CodedResponseError(r, http.StatusUnprocessableEntity, panelweb.CheckFieldsCode,
			"File exceeds maximum allowed size.")
	}
	staged, err := capRes.StageGalleryFile(r.Context(), r.PathValue("id"), r.PathValue("field"), form.File)
	if err != nil {
		return h.resourceError(r, err)
	}
	return web.JSON(staged).WithHeader("Cache-Control", "private, no-store")
}

func (h resourceHandler) galleryTUSStatus(r *web.Request) *web.Response {
	capRes, ok := h.galleryCap()
	if !ok {
		return h.resourceError(r, resource.ErrNotFound)
	}
	body, invalid := panelweb.ReadJSON[struct {
		Receipt string `json:"receipt"`
	}](r)
	if invalid != nil {
		return invalid
	}
	if !receiptPattern.MatchString(body.Receipt) {
		return h.resourceError(r, resource.ErrNotFound)
	}
	staged, err := capRes.StageGalleryTUS(r.Context(), r.PathValue("id"), r.PathValue("field"), body.Receipt)
	if errors.Is(err, resource.ErrUploadPending) {
		return web.JSON(tusStatusResponse{}).WithStatus(http.StatusAccepted).WithHeader("Cache-Control", "private, no-store")
	}
	if err != nil {
		return h.resourceError(r, err)
	}
	return web.JSON(struct {
		resource.StagedGalleryUpload
		Ready bool `json:"ready"`
	}{staged, true}).WithHeader("Cache-Control", "private, no-store")
}

func (h resourceHandler) gallerySave(r *web.Request) *web.Response {
	capRes, ok := h.galleryCap()
	if !ok {
		return h.resourceError(r, resource.ErrNotFound)
	}
	input, invalid := panelweb.ReadJSON[resource.GallerySaveInput](r)
	if invalid != nil {
		return invalid
	}
	parentID, fieldKey := r.PathValue("id"), r.PathValue("field")
	state, err := capRes.SaveGallery(r.Context(), parentID, fieldKey, input)
	if err != nil {
		var conflict *resource.ConflictError
		if errors.As(err, &conflict) {
			notice := panelweb.Notice(r, "warning", "This gallery changed since you opened it.")
			var current *resource.GalleryState
			if fresh, loadErr := capRes.LoadGallery(r.Context(), parentID, fieldKey); loadErr == nil {
				decorated := h.decorateGalleryState(r, parentID, fresh)
				current = &decorated
			}
			return web.JSON(struct {
				Code         string                 `json:"code"`
				Message      string                 `json:"message"`
				Current      *resource.GalleryState `json:"current,omitempty"`
				Notification *panelweb.Notification `json:"notification,omitempty"`
			}{
				Code:         "record_changed",
				Message:      notice.Message,
				Current:      current,
				Notification: notice,
			}).WithStatus(http.StatusConflict)
		}
		return h.resourceError(r, err)
	}
	notice := panelweb.Notice(r, "success", "Gallery saved.")
	return web.JSON(struct {
		Gallery      resource.GalleryState  `json:"gallery"`
		Notification *panelweb.Notification `json:"notification,omitempty"`
	}{
		Gallery:      h.decorateGalleryState(r, parentID, state),
		Notification: notice,
	}).WithHeader("Cache-Control", "private, no-store")
}

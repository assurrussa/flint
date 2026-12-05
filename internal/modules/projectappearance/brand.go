package projectappearance

import (
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/appearance"
	"github.com/assurrussa/flint/internal/panelweb"
)

const brandPath = "/settings/brand"

func (h appearanceHandler) saveBrand(r *web.Request) *web.Response {
	if _, err := h.webService(r).PrepareSave(r.Context()); err != nil {
		return appearanceRejection(r, err)
	}
	if r.ContentLength > 2*appearance.BrandUploadLimit+65536 {
		return web.Abort(http.StatusRequestEntityTooLarge)
	}
	var form struct {
		Name        string      `json:"name"`
		Revision    string      `json:"revision"`
		Light       *web.Upload `json:"light"`
		Dark        *web.Upload `json:"dark"`
		RemoveLight string      `json:"remove_light"` //nolint:tagliatelle // Matches the native upload form.
		RemoveDark  string      `json:"remove_dark"`  //nolint:tagliatelle // Matches the native upload form.
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	name := strings.TrimSpace(form.Name)
	revision, err := strconv.ParseInt(form.Revision, 10, 64)
	if err != nil || revision < 1 || !appearance.ValidDisplayName(name) {
		return web.Text("Enter a valid brand name.").WithStatus(http.StatusUnprocessableEntity)
	}
	light, ok := brandUpload(form.Light, form.RemoveLight)
	if !ok {
		return invalidBrandLogo()
	}
	dark, ok := brandUpload(form.Dark, form.RemoveDark)
	if !ok {
		return invalidBrandLogo()
	}
	saved, err := appearance.SaveBrand(r.Context(), name, revision, light, dark)
	if err != nil {
		return web.Fail(err)
	}
	if !saved {
		return web.Text("The brand changed. Reload settings and try again.").WithStatus(http.StatusConflict)
	}
	return web.Redirect(panelweb.URL(panelweb.BasePath(r.Context()), panelweb.AppearancePath)).WithStatus(http.StatusSeeOther)
}

func brandUpload(upload *web.Upload, remove string) (*string, bool) {
	if upload != nil {
		if upload.Size > appearance.BrandUploadLimit {
			return nil, false
		}
		file, err := upload.Open()
		if err != nil {
			return nil, false
		}
		defer func() { _ = file.Close() }()
		data, ok := appearance.DecodeBrandLogo(file)
		return &data, ok
	}
	if remove != "" {
		empty := ""
		return &empty, true
	}
	return nil, true
}

func invalidBrandLogo() *web.Response {
	return web.Text("Upload a PNG or WebP logo up to 1 MiB and 1024 × 1024 pixels.").WithStatus(http.StatusUnprocessableEntity)
}

func ServeBrandLogo(r *web.Request, variant string) *web.Response {
	encoded, revision, err := appearance.ReadBrandLogo(r.Context(), variant == "dark")
	if err != nil {
		return web.Fail(err)
	}
	if encoded == "" {
		return web.Abort(http.StatusNotFound)
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return web.Fail(err)
	}
	cache := "no-cache"
	if r.URL.Query().Get("v") == strconv.FormatInt(revision, 10) {
		cache = "public, max-age=86400"
	}
	return (&web.Response{Status: http.StatusOK, Header: http.Header{}, Body: data}).
		WithHeader("Content-Type", "image/png").
		WithHeader("X-Content-Type-Options", "nosniff").
		WithHeader("Cache-Control", cache)
}

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"go.laravel.com/model"
	"go.laravel.com/storage"

	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/integrations/mediaresizer"
	"github.com/assurrussa/flint/resource"
)

// Use Starter's HTTP test processor with real scaled PNGs derived from the
// signed source. Only the external processing service is simulated.
func TestReleaseMediaResizer(t *testing.T) {
	for _, client := range []string{"react", "vue"} {
		t.Run(client, func(t *testing.T) { testReleaseMedia(t, client) })
	}
}

func testReleaseMedia(t *testing.T, client string) {
	processor := newManagedTestProcessor(t)
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/jobs" {
			var request struct {
				Presets []struct {
					Name, Format, Fit string
					Width, Height     int
				}
			}
			var body bytes.Buffer
			if err := json.NewDecoder(io.TeeReader(r.Body, &body)).Decode(&request); err != nil || len(request.Presets) != 2 {
				t.Error("invalid resize request")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			for _, preset := range request.Presets {
				size := map[string]int{"preview": 320, "display": 1280}[preset.Name]
				if size == 0 || preset.Width != size || preset.Height != size || preset.Format != "png" || preset.Fit != "inside" {
					t.Error("unexpected resize preset")
				}
			}
			r.Body = io.NopCloser(&body)
		}
		processor.handler(w, r)
	}))
	t.Cleanup(engine.Close)
	app, browser := startManagedMediaForClient(t, engine.URL+"/jobs", processor.token, client)
	ctx := app.Context(t.Context())
	source := managedPNG(t, 1600, 123)
	product := submitManagedProduct(t, ctx, browser, "Resize test", source)
	job := processor.nextJob(t, browser.origin)
	anonymous := managedTestBrowser{http: engine.Client()}
	original := anonymous.request(ctx, t, http.MethodGet, job.input.Source.URL, nil, "", "", http.StatusOK)
	if !bytes.Equal(original, source) {
		t.Fatal("processor did not receive the uploaded original")
	}
	img, err := png.Decode(bytes.NewReader(original))
	if err != nil {
		t.Fatal(err)
	}
	processor.artifacts["preview"] = scaledPNG(t, img, 320)
	processor.artifacts["display"] = scaledPNG(t, img, 1280)
	processor.finish(ctx, t, job, "done", false)
	var key string
	waitManagedMedia(t, "resize result was never promoted", func() bool {
		row, err := model.Find[models.DemoProduct](ctx, product.ID)
		if err != nil || row.PhotoKey == "" || row.PhotoKey == product.PhotoKey || row.Revision != product.Revision+1 {
			return false
		}
		key = row.PhotoKey
		return true
	})
	link := fmt.Sprintf("%s/%d/files/photo", managedProductsPath, product.ID)
	managedImageBytes(ctx, t, browser, link, processor.artifacts["display"])
	target := resource.UploadTarget{Resource: "demo-products", RecordID: strconv.FormatInt(product.ID, 10), Field: "photo"}
	preview, err := mediaresizer.SavedRenditions(ctx, target, key, "preview")
	if err != nil || preview.State != resource.ProcessingReady || preview.Key == key {
		t.Fatalf("missing preview: %v", err)
	}
	data, err := storage.From(ctx).Get(ctx, preview.Key)
	if err != nil || !bytes.Equal(data, processor.artifacts["preview"]) {
		t.Fatalf("wrong preview bytes: %v", err)
	}
	checkManagedFailedPhoto(t, ctx, browser, processor)
}

func scaledPNG(t *testing.T, original image.Image, side int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, side, side))
	for y := range side {
		for x := range side {
			img.Set(x, y, original.At(x*original.Bounds().Dx()/side, y*original.Bounds().Dy()/side))
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	return encoded.Bytes()
}

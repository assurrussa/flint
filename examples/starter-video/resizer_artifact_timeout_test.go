package main

import (
	"bytes"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	clientresizer "github.com/assurrussa/gouploads/domain/files/service/client_resizer"
	"go.laravel.com/config"
)

func TestVideoArtifactTransferBudget(t *testing.T) {
	encoded, err := os.ReadFile("testdata/clip.mp4.b64")
	if err != nil {
		t.Fatal(err)
	}
	sample, err := base64.StdEncoding.DecodeString(string(encoded))
	if err != nil {
		t.Fatal(err)
	}
	for _, stall := range []bool{false, true} {
		t.Run("stall="+strconv.FormatBool(stall), func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(slowVideoArtifact(t, sample, stall))
			defer server.Close()
			processing, err := configuredVideoProcessing(config.NewEnv(map[string]string{
				"FLINT_VIDEO_PROCESSING": "true", "FLINT_VIDEO_RESIZER_URL": server.URL + "/jobs",
				"FLINT_VIDEO_RESIZER_TOKEN": "fixture", "FLINT_VIDEO_PROCESSING_NAMESPACE": "fixture",
				"FLINT_VIDEO_PROCESSING_FIELDS": "demo-products.video",
			}))
			if err != nil {
				t.Fatal(err)
			}
			ticket := resizeTicket{MediaType: "video", Profile: "compressed", OutputFormat: "mp4", IdempotencyKey: "fixture"}
			artifact := clientresizer.JobArtifact{URL: server.URL + "/artifact", Preset: ticket.Profile, Size: int64(len(sample))}
			start := time.Now()
			body, err := processing.client.DownloadFile(t.Context(), clientresizer.RequestDownload{
				TypeMedia: ticket.MediaType, Preset: ticket.Profile, URL: artifact.URL,
			})
			if err != nil {
				t.Fatal(err)
			}
			defer body.Body.Close()
			got, err := io.ReadAll(body.Body)
			if stall {
				if err == nil || time.Since(start) > 20*time.Second {
					t.Fatalf("stalled body was not bounded by the idle timeout: %v after %v", err, time.Since(start))
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, sample) {
				t.Fatal("download did not preserve the complete artifact")
			}
		})
	}
}

func slowVideoArtifact(t *testing.T, sample []byte, stall bool) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(sample)))
		_, _ = w.Write(sample[:16])
		controller := http.NewResponseController(w)
		if err := controller.Flush(); err != nil {
			t.Error(err)
			return
		}
		if stall {
			<-r.Context().Done()
			return
		}
		// Each chunk arrives before the idle deadline; the entire transfer exceeds the API timeout.
		for _, chunk := range [][]byte{sample[16:32], sample[32:]} {
			select {
			case <-time.After(8 * time.Second):
				_, _ = w.Write(chunk)
				_ = controller.Flush()
			case <-r.Context().Done():
				return
			}
		}
	}
}

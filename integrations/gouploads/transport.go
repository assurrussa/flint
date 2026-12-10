package gouploads

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/assurrussa/gouploads/host"
)

var uploadID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Transport exposes only the dedicated endpoint's TUS operations. It filters
// metadata before GoUploads so clients cannot nominate an old file to delete.
// Install inside the Laravel application's authentication/CSRF group and use
// GoUploads' object/session authorization on next; this is not an auth guard.
func (b *Bridge) Transport(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		prefix := b.config.Endpoint
		w.Header().Set("Cache-Control", "private, no-store")
		if r.URL.Path == prefix {
			switch r.Method {
			case http.MethodOptions:
				next.ServeHTTP(w, r)
			case http.MethodPost:
				if !b.allowedMetadata(r.Header.Values("Upload-Metadata")) {
					http.Error(w, "Invalid upload metadata.", http.StatusBadRequest)
					return
				}
				next.ServeHTTP(w, r)
			default:
				http.NotFound(w, r)
			}
			return
		}
		rest, ok := strings.CutPrefix(r.URL.Path, prefix+"/")
		if !ok {
			http.NotFound(w, r)
			return
		}
		id, completion := strings.CutSuffix(rest, "/complete")
		if !uploadID.MatchString(id) {
			http.NotFound(w, r)
			return
		}
		switch {
		case completion && r.Method == http.MethodPost:
			complete(w, r, next)
		case !completion && (r.Method == http.MethodHead || r.Method == http.MethodPatch):
			next.ServeHTTP(w, r)
		default:
			http.NotFound(w, r)
		}
	})
}

func (b *Bridge) allowedMetadata(values []string) bool {
	if len(values) != 1 || len(values[0]) > 4096 {
		return false
	}
	seen := make(map[string]string)
	for item := range strings.SplitSeq(values[0], ",") {
		key, wire, _ := strings.Cut(strings.TrimSpace(item), " ")
		switch key {
		case "entity_type", "entity_id", "context", "filename", "filetype", "file_type", "skip_resize":
		default:
			return false
		}
		if _, duplicate := seen[key]; duplicate {
			return false
		}
		value, err := base64.StdEncoding.DecodeString(wire)
		if err != nil {
			return false
		}
		seen[key] = string(value)
	}

	strategy := seen["context"]
	return (strategy == b.config.Strategy || strategy != "" && slices.Contains(b.config.AllowedStrategies, strategy)) &&
		seen["file_type"] == host.GetFileType(b.config.FileType) && seen["skip_resize"] == "true"
}

type completionResponse struct {
	*bytes.Buffer
	header http.Header
	status int
}

func (r *completionResponse) Header() http.Header  { return r.header }
func (r *completionResponse) WriteHeader(code int) { r.status = code }

func complete(w http.ResponseWriter, r *http.Request, next http.Handler) {
	captured := &completionResponse{Buffer: new(bytes.Buffer), header: make(http.Header), status: http.StatusOK}
	next.ServeHTTP(captured, r)
	w.Header().Set("Tus-Resumable", "1.0.0")
	if captured.status != http.StatusAccepted {
		http.Error(w, "Upload finalization was not accepted.", captured.status)
		return
	}
	var payload struct {
		File struct {
			ID int64 `json:"id"`
		} `json:"file"`
	}
	if json.NewDecoder(captured).Decode(&payload) != nil || payload.File.ID <= 0 {
		http.Error(w, "Upload finalization response is invalid.", http.StatusBadGateway)
		return
	}
	handoff, err := json.Marshal(map[string]map[string]string{"file": {"id": strconv.FormatInt(payload.File.ID, 10)}})
	if err != nil {
		http.Error(w, "Upload finalization response is invalid.", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_, _ = w.Write(append(handoff, '\n'))
}

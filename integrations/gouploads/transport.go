package gouploads

import (
	"bytes"
	"context"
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

const (
	fingerprintHeader  = "X-Flint-Upload-Fingerprint"
	legacyPrefixHeader = "X-Flint-Upload-Prefix"
)

var fingerprintFormat = regexp.MustCompile(`^[0-9a-f]{64}$`)

type uploadFingerprintKey struct{}

// Transport exposes only the dedicated endpoint's TUS operations. It filters
// metadata before GoUploads so clients cannot nominate an old file to delete.
// Install inside the Laravel application's authentication/CSRF group and use
// GoUploads' object/session authorization on next; this is not an auth guard.
func (b *Bridge) Transport(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		prefix := b.config.Endpoint
		w.Header().Set("Cache-Control", "private, no-store")
		r, ok := fingerprintRequest(w, r)
		if !ok {
			return
		}
		if r.URL.Path == prefix {
			b.collectionRequest(w, r, next)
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
		case !completion && r.Method == http.MethodHead && b.legacyPrefix != nil && r.Header.Get(legacyPrefixHeader) == "1":
			b.headWithLegacyPrefix(w, r, next, id)
		case !completion && (r.Method == http.MethodHead || r.Method == http.MethodPatch):
			if r.Method == http.MethodPatch {
				if r.ContentLength > b.config.ChunkSize {
					w.Header().Set("Tus-Resumable", "1.0.0")
					http.Error(w, "Upload chunk is too large.", http.StatusRequestEntityTooLarge)
					return
				}
				r.Body = http.MaxBytesReader(w, r.Body, b.config.ChunkSize)
			}
			next.ServeHTTP(w, r)
		default:
			http.NotFound(w, r)
		}
	})
}

func (b *Bridge) headWithLegacyPrefix(w http.ResponseWriter, r *http.Request, next http.Handler, id string) {
	header := w.Header()
	captured := &completionResponse{Buffer: new(bytes.Buffer), header: header, status: http.StatusOK}
	next.ServeHTTP(captured, r)
	if captured.status == http.StatusOK || captured.status == http.StatusNoContent {
		offset, err := strconv.ParseInt(header.Get("Upload-Offset"), 10, 64)
		if err == nil && offset >= 0 {
			if digest, err := b.legacyPrefix(r.Context(), id, offset); err == nil {
				header.Set(legacyPrefixHeader, digest)
			}
		}
	}
	w.WriteHeader(captured.status)
}

func fingerprintRequest(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	values := r.Header.Values(fingerprintHeader)
	if len(values) == 0 {
		return r, true
	}
	if len(values) != 1 || !fingerprintFormat.MatchString(values[0]) {
		w.Header().Set("Tus-Resumable", "1.0.0")
		http.Error(w, "Invalid upload fingerprint.", http.StatusBadRequest)
		return r, false
	}
	return r.WithContext(context.WithValue(r.Context(), uploadFingerprintKey{}, values[0])), true
}

func (b *Bridge) collectionRequest(w http.ResponseWriter, r *http.Request, next http.Handler) {
	switch r.Method {
	case http.MethodOptions:
		next.ServeHTTP(w, r)
	case http.MethodPost:
		length, err := strconv.ParseInt(r.Header.Get("Upload-Length"), 10, 64)
		if err != nil || length <= 0 || len(r.Header.Values("Upload-Length")) != 1 ||
			len(r.Header.Values("Upload-Defer-Length")) != 0 {
			w.Header().Set("Tus-Resumable", "1.0.0")
			http.Error(w, "A fixed positive upload length is required.", http.StatusBadRequest)
			return
		}
		process, valid := b.acceptedMetadata(r.Header.Values("Upload-Metadata"))
		if !valid {
			http.Error(w, "Invalid upload metadata.", http.StatusBadRequest)
			return
		}
		if process {
			r = r.WithContext(context.WithValue(r.Context(), processingChoiceKey{}, true))
		}
		next.ServeHTTP(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (b *Bridge) acceptedMetadata(values []string) (process, valid bool) {
	if len(values) != 1 || len(values[0]) > 4096 {
		return false, false
	}
	seen := make(map[string]string)
	for item := range strings.SplitSeq(values[0], ",") {
		key, wire, _ := strings.Cut(strings.TrimSpace(item), " ")
		switch key {
		case "entity_type", "entity_id", "context", "filename", "filetype", "file_type", "skip_resize":
		case processingChoiceMetadata:
			if !b.acceptProcessingChoice {
				return false, false
			}
		default:
			return false, false
		}
		if _, duplicate := seen[key]; duplicate {
			return false, false
		}
		value, err := base64.StdEncoding.DecodeString(wire)
		if err != nil || key == processingChoiceMetadata && string(value) != processingSelected {
			return false, false
		}
		seen[key] = string(value)
	}

	strategy := seen["context"]
	return seen[processingChoiceMetadata] == processingSelected,
		(strategy == b.config.Strategy || strategy != "" && slices.Contains(b.config.AllowedStrategies, strategy)) &&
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

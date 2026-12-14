package resource

import (
	"context"
	"errors"
	"time"
)

// UploadMode selects how the browser transfers a field's file.
type UploadMode string

const (
	// Multipart uses the ordinary Laravel form submission.
	Multipart UploadMode = "multipart"
	// TUS sends the bytes separately through a host-provided resumable upload.
	TUS UploadMode = "tus"
)

// PreviewMedia enables inline previews for supported raster images and videos on a mixed file field.
const PreviewMedia = "media"

// Upload configures a file field. Disk and Directory are trusted host settings,
// never accepted from a browser. The model stores the disk-relative object key.
type Upload struct {
	// ShowSizeOnIndex reads object metadata for each visible mixed-media list field.
	ShowSizeOnIndex bool `json:"-"`
	// InlineVideoProfile selects the TUS provider for videos created through a RichText attachment binding.
	// Other content still uses this file field's ordinary multipart create route.
	InlineVideoProfile string              `json:"-"`
	InlineVideo        RichTextVideoUpload `json:"-"`
	// Resumable is an optional server-side bridge. It is required for TUS.
	Resumable ResumableUpload `json:"-"`
	// Processing optionally admits a stored file for background processing after it is attached to a record.
	Processing FileProcessor `json:"-"`
	// SavedRenditions keeps already published variants readable with processing disabled.
	SavedRenditions RenditionLookup `json:"-"`
	// ProcessingMode is the form's projection of the installed multipart profile.
	ProcessingMode string `json:"processingMode,omitempty"`
	// Preview selects inline image, video, audio or mixed media rendering. Empty downloads.
	Preview    string     `json:"preview,omitempty"`
	Mode       UploadMode `json:"mode"`
	MediaTypes []string   `json:"mediaTypes"`
	MaxBytes   int64      `json:"maxBytes"`
	// FilenameField defaults this optional text field from the original name on multipart create.
	FilenameField string `json:"-"`
	Disk          string `json:"-"`
	Directory     string `json:"-"`
}

// UploadTarget identifies exactly one field on an existing resource row.
type UploadTarget struct {
	Resource string
	RecordID string
	Field    string
}

// ResumableUploadField describes an installed TUS field without binding it to
// a particular record. The settings are only for server-side integrations.
type ResumableUploadField struct {
	Inline   bool
	Resource string
	Field    string
	Settings Upload
}

// TusClient is the browser configuration emitted by the host, not user input.
type TusClient struct {
	Endpoint  string            `json:"endpoint"`
	ChunkSize int64             `json:"chunkSize"`
	Metadata  map[string]string `json:"metadata,omitempty"`
	Live      *TusLive          `json:"live,omitempty"`
	// ProcessingMetadata opts into a host-configured background job. The
	// default upload still finalizes and attaches the original.
	ProcessingMetadata map[string]string `json:"processingMetadata,omitempty"`
	// ProcessingResumeMetadata identifies an earlier selection when resuming.
	// The browser never includes it in a new upload request.
	ProcessingResumeMetadata map[string]string `json:"processingResumeMetadata,omitempty"`
	// ProcessingRequired tells the editor that new sessions queue a copy automatically.
	ProcessingRequired bool `json:"processingRequired,omitempty"`
}

// TusLive configures an optional private invalidation channel. Channel omits
// the transport's private- prefix; the authorized receipt remains authoritative.
type TusLive struct {
	Key       string `json:"key"`
	Channel   string `json:"channel"`
	AuthURL   string `json:"authUrl"`
	ClientURL string `json:"clientUrl"`
}

// CompletedUpload is the trusted storage reference of a finalized upload.
type CompletedUpload struct {
	Key       string
	MediaType string
	Size      int64
	// Process records an explicit choice admitted with this upload session.
	Process bool
}

// CommittedFile contains the trusted disk reference installed by a resource write.
// Process is a preference and never overrides the installed field profile.
type CommittedFile struct {
	Target    UploadTarget
	Disk, Key string
	Process   bool
	Resumable bool
}

// FileProcessor is an optional profile attached to a file field. Admit runs in
// the same writer transaction as the authorized model write. Lookup takes the
// already authorized current storage key and optionally selects a named variant.
type FileProcessor interface {
	Admit(ctx context.Context, file CommittedFile) error
	Lookup(ctx context.Context, target UploadTarget, current, variant string) (ProcessingResult, error)
}

// RenditionLookup resolves a published rendition for an authorized file.
type RenditionLookup func(ctx context.Context, target UploadTarget, current, variant string) (ProcessingResult, error)

// LookupRendition reads a result for an already authorized current file key.
func (u Upload) LookupRendition(ctx context.Context, target UploadTarget, current, variant string) (ProcessingResult, error) {
	if u.Processing != nil {
		return u.Processing.Lookup(ctx, target, current, variant)
	}
	if u.SavedRenditions != nil {
		return u.SavedRenditions(ctx, target, current, variant)
	}
	return ProcessingResult{}, nil
}

// FileProcessingMode describes the processing options an installed profile permits.
type FileProcessingMode interface {
	Automatic() bool
}

// FileProcessingRetry enqueues a fresh attempt for an authorized saved file.
type FileProcessingRetry interface {
	RetryFile(ctx context.Context, target UploadTarget, current string) error
}

// ErrUploadPending means the provider accepted the bytes but has not yet
// published a finalized object.
var ErrUploadPending = errors.New("upload is still finalizing")

// ResumableUpload bridges a host's TUS endpoint without importing it into
// Flint. Both operations must check the current actor against the exact
// target, and Resolve must verify the receipt and disk provenance. Return
// resource.ErrNotFound for a receipt not owned by that actor and target.
type ResumableUpload interface {
	Prepare(ctx context.Context, target UploadTarget) (TusClient, error)
	Resolve(ctx context.Context, target UploadTarget, receipt string) (CompletedUpload, error)
}

// VideoProcessingPolicy reserves new attachment videos for a resumable provider
// when it requires processing. The same field can still accept other files.
type VideoProcessingPolicy interface {
	RequiresVideoProcessing() bool
}

// PendingReplacement is a ready upload the current author can select on the
// edit form before saving the record.
type PendingReplacement struct {
	Receipt   string    `json:"receipt"`
	Name      string    `json:"name"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// UploadReplacementTracking is optional bookkeeping for replacements in a
// model-backed resource. The claim runs in the same Laravel writer transaction
// as the authorized, revision-checked record update.
type UploadReplacementTracking interface {
	PendingReplacement(ctx context.Context, target UploadTarget) (PendingReplacement, error)
	ClaimReplacement(ctx context.Context, target UploadTarget, receipt, key string) error
}

// UploadProcessing reads a background result for an already authorized,
// server-resolved original key. The key must never come from request input.
type UploadProcessing interface {
	Processing(ctx context.Context, target UploadTarget, original string) (ProcessingResult, error)
}

// UploadProcessingRetry restarts an explicitly failed derivative of an authorized original file.
type UploadProcessingRetry interface {
	RetryProcessing(ctx context.Context, target UploadTarget, original string) error
}

const (
	ProcessingPending = "pending"
	ProcessingReady   = "ready"
	ProcessingFailed  = "failed"
)

// ProcessingResult may be empty when no processing is known for the original.
// Key is populated only for a finalized private copy on the original's disk.
type ProcessingResult struct {
	State string
	Key   string
}

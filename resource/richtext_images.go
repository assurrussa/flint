package resource

import (
	"context"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
)

const MaxRichTextImages = 50

var richTextImageID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

// RichTextMediaKind is the player used for a record-scoped attachment.
type RichTextMediaKind string

const RichTextVideo RichTextMediaKind = "video"

// RichTextImage identifies existing immutable media on a private Laravel disk.
// An empty Kind is an image, preserving existing image field declarations.
// Only the label and ID reach the form; disk and key stay on the server.
type RichTextImage struct {
	ID, Label string
	Disk, Key string
	Kind      RichTextMediaKind
	Managed   bool
}

// RichTextImageSource returns the bounded set the current principal may embed
// and preview on this resource, record and field. The host owns attachment IDs
// and access to their objects. It must not return public disks or SVGs.
type RichTextImageSource func(context.Context, UploadTarget) ([]RichTextImage, error)

// RichTextMediaLookup resolves one permitted stable reference even if it is
// outside the choices offered by the picker. Unknown IDs return ErrNotFound.
type RichTextMediaLookup func(context.Context, UploadTarget, string) (RichTextImage, error)

// ValidRichTextImageID checks the stable ID syntax used in documents and routes.
func ValidRichTextImageID(id string) bool { return richTextImageID.MatchString(id) }

// RichTextAttachmentUpload points the editor at an existing attachment resource.
// Its file field remains the sole source of disk, format and size rules.
type RichTextAttachmentUpload struct {
	Resource, ParentField, FileField, IDPrefix string
	// BackgroundCreate allows server-side creation after checking the current actor and resource policies.
	// Leave it disabled for policies or create hooks that need a live browser request.
	BackgroundCreate bool
	// OpenDetailImagesInNewTab replaces the record detail's modal photo preview with a file link.
	OpenDetailImagesInNewTab bool
}

// RichTextVideoUpload adds atomic attachment creation to a resumable provider.
// CommitAttachment invokes create inside the same database transaction that records
// its result. Replaying a receipt must return the original attachment ID.
type RichTextVideoUpload interface {
	ResumableUpload
	CommitAttachment(
		ctx context.Context, target UploadTarget, receipt string, create func(context.Context, string) (string, error),
	) (string, error)
	PendingAttachments(ctx context.Context, target UploadTarget) ([]PendingAttachment, error)
}

// PendingAttachment is a completed upload awaiting the uploader's confirmation.
type PendingAttachment struct {
	Receipt string `json:"receipt"`
	Name    string `json:"name"`
}

var richTextMediaTypes = map[string]string{
	".gif": "image/gif", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
	".png": "image/png", ".webp": "image/webp", ".mp4": "video/mp4", ".webm": "video/webm",
}

// RichTextMediaExtensions returns the file extensions supported by the editor preview.
func RichTextMediaExtensions() []string { return slices.Sorted(maps.Keys(richTextMediaTypes)) }

// RichTextMediaMIME reports the supported player MIME for a trusted storage key.
// This classifies a stored object name; Laravel verifies upload content on admission.
func RichTextMediaMIME(key string) string {
	if !fs.ValidPath(key) || strings.Contains(key, "\\") {
		return ""
	}
	return richTextMediaTypes[strings.ToLower(path.Ext(key))]
}

// SupportsRichTextMedia reports whether a configured upload format has an editor preview.
func SupportsRichTextMedia(mime string) bool {
	for _, supported := range richTextMediaTypes {
		if supported == mime {
			return true
		}
	}
	return false
}

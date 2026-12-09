package resource

import (
	"context"
	"regexp"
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

package resource

const (
	// Gallery is a virtual ordered media gallery field backed by a registered attachment resource.
	Gallery = "gallery"
)

// GalleryUpload binds a resource's gallery field to an already-registered attachment resource.
// Column and resource identifiers stay server-only so schema never crosses the browser boundary.
type GalleryUpload struct {
	Resource    string `json:"-"`
	ParentField string `json:"-"`
	FileField   string `json:"-"`
	SortColumn  string `json:"-"`
	CoverColumn string `json:"-"`
	MinItems    int    `json:"minItems,omitempty"`
	MaxItems    int    `json:"maxItems,omitempty"`
	AllowCover  bool   `json:"allowCover,omitempty"`
}

// CloneGalleryUpload returns a shallow copy of a gallery configuration or nil.
func CloneGalleryUpload(src *GalleryUpload) *GalleryUpload {
	if src == nil {
		return nil
	}
	cp := *src
	return &cp
}

// GalleryItem describes one saved, authorized media item in display order.
type GalleryItem struct {
	ID          string `json:"id"`
	Revision    string `json:"revision"`
	Label       string `json:"label"`
	MIME        string `json:"mime,omitempty"`
	Kind        string `json:"kind"` // "image", "video", or "file"
	Position    int    `json:"position"`
	Cover       bool   `json:"cover,omitempty"`
	PreviewURL  string `json:"previewUrl"`
	DownloadURL string `json:"downloadUrl,omitempty"`
}

// GalleryUploadConfig describes the server-enforced upload rules exposed to <GalleryEditor>.
type GalleryUploadConfig struct {
	TUS        *TusClient `json:"tus,omitempty"`
	Mode       UploadMode `json:"mode"`
	MediaTypes []string   `json:"mediaTypes"`
	MaxBytes   int64      `json:"maxBytes"`
}

// GalleryState is the authoritative server projection of one record's ordered gallery.
type GalleryState struct {
	Field      string               `json:"field"`
	Revision   string               `json:"revision"`
	Items      []GalleryItem        `json:"items"`
	Upload     *GalleryUploadConfig `json:"upload,omitempty"`
	MinItems   int                  `json:"minItems,omitempty"`
	MaxItems   int                  `json:"maxItems,omitempty"`
	AllowCover bool                 `json:"allowCover,omitempty"`
	CanUpload  bool                 `json:"canUpload,omitempty"`
	CanSave    bool                 `json:"canSave,omitempty"`
	CanDelete  bool                 `json:"canDelete,omitempty"`
	LoadURL    string               `json:"loadUrl,omitempty"`
	UploadURL  string               `json:"uploadUrl,omitempty"`
	SaveURL    string               `json:"saveUrl,omitempty"`
}

// StagedGalleryUpload is returned after staging one uploaded file before versioned save.
type StagedGalleryUpload struct {
	Receipt string `json:"receipt"`
	Label   string `json:"label"`
	MIME    string `json:"mime"`
	Kind    string `json:"kind"`
	Size    int64  `json:"size"`
}

// GalleryItemInput identifies either an existing saved item or a signed staged upload receipt.
type GalleryItemInput struct {
	ID            string `json:"id,omitempty"`
	Revision      string `json:"revision,omitempty"`
	UploadReceipt string `json:"uploadReceipt,omitempty"`
	Label         string `json:"label,omitempty"`
}

// GallerySaveInput is the versioned payload submitted to save gallery ordering, cover, additions, and removals.
type GallerySaveInput struct {
	Revision   string             `json:"revision"`
	Items      []GalleryItemInput `json:"items"`
	Removed    []RevisionedID     `json:"removed,omitempty"`
	CoverIndex *int               `json:"coverIndex,omitempty"`
}

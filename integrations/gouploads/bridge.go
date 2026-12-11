// Package gouploads adapts a host's GoUploads runtime to Flint file fields.
// Ordinary Flint resources do not depend on this module.
package gouploads

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/assurrussa/gouploads/host"

	"github.com/assurrussa/flint/resource"
)

// Binding is the host-authorized mapping of a Flint file slot to GoUploads.
// ObjectType must identify the resource, field and tenant where needed.
// ManagerID and UserID are the same trusted IDs the transport's policy writes.
type Binding struct {
	ObjectType host.ObjectType
	ObjectID   int64
	ManagerID  int64
	UserID     int64
}

// Config connects pre-existing host authentication, upload policy and storage.
// The configured endpoint must use a dedicated, guarded GoUploads route.
type Config struct {
	Endpoint  string
	ChunkSize int64
	Strategy  string
	// AllowedStrategies adds exact TUS contexts accepted by Transport.
	// Strategy remains the default and is always accepted. Register each
	// alternative with GoUploads and enforce its own policy there.
	AllowedStrategies []string
	FileType          host.FileType
	ResolveSlot       func(context.Context, resource.UploadTarget) (Binding, error)
	LookupFile        func(context.Context, int64) (host.File, error)
	// MatchStorage is authoritative, typically comparing the configured
	// runtime's provider/bucket mapping with the field's Laravel disk.
	MatchStorage func(host.File) bool
}

// Bridge implements resource.ResumableUpload using a GoUploads repository.
type Bridge struct {
	config                 Config
	legacyPrefix           func(context.Context, string, int64) (string, error)
	acceptProcessingChoice bool
}

func New(config Config) (*Bridge, error) {
	endpoint, err := url.ParseRequestURI(config.Endpoint)
	if err != nil || endpoint == nil || !strings.HasPrefix(config.Endpoint, "/") ||
		strings.HasPrefix(config.Endpoint, "//") || !strings.HasSuffix(endpoint.Path, "/tus") ||
		endpoint.Path != config.Endpoint || strings.Contains(endpoint.Path, "\\") ||
		config.ChunkSize <= 0 || config.Strategy == "" ||
		config.ResolveSlot == nil || config.LookupFile == nil || config.MatchStorage == nil {
		return nil, errors.New("GoUploads bridge requires a local TUS endpoint, strategy, chunk size, " +
			"slot policy, file lookup and disk binding")
	}

	config.AllowedStrategies = slices.Clone(config.AllowedStrategies)
	return &Bridge{config: config}, nil
}

func (b *Bridge) binding(ctx context.Context, target resource.UploadTarget) (Binding, error) {
	binding, err := b.config.ResolveSlot(ctx, target)
	if err != nil {
		return Binding{}, err
	}
	if binding.ObjectType.Validate() != nil || binding.ObjectID <= 0 ||
		binding.ManagerID < 0 || binding.UserID < 0 || binding.ManagerID == 0 && binding.UserID == 0 {
		return Binding{}, resource.ErrForbidden
	}

	return binding, nil
}

func (b *Bridge) Prepare(ctx context.Context, target resource.UploadTarget) (resource.TusClient, error) {
	binding, err := b.binding(ctx, target)
	if err != nil {
		return resource.TusClient{}, err
	}

	return resource.TusClient{
		Endpoint: b.config.Endpoint, ChunkSize: b.config.ChunkSize,
		Metadata: map[string]string{
			"entity_type": binding.ObjectType.String(),
			"entity_id":   strconv.FormatInt(binding.ObjectID, 10),
			"context":     b.config.Strategy,
			"file_type":   host.GetFileType(b.config.FileType),
			"skip_resize": "true",
		},
	}, nil
}

func (b *Bridge) Resolve(ctx context.Context, target resource.UploadTarget, receipt string) (resource.CompletedUpload, error) {
	binding, err := b.binding(ctx, target)
	if err != nil {
		return resource.CompletedUpload{}, err
	}
	id, err := strconv.ParseInt(receipt, 10, 64)
	if err != nil || id <= 0 {
		return resource.CompletedUpload{}, resource.ErrNotFound
	}
	file, err := b.config.LookupFile(ctx, id)
	if err != nil {
		return resource.CompletedUpload{}, err
	}
	if file.ID != id || file.DeletedAt.Valid || file.BlockCause != nil || file.ObjectID.Int64() != binding.ObjectID ||
		file.ObjectType != binding.ObjectType || value(file.ManagerID) != binding.ManagerID || value(file.UserID) != binding.UserID {
		return resource.CompletedUpload{}, resource.ErrNotFound
	}
	if !file.IsUploadCompleted() {
		switch file.GetData().Uploader.Status {
		case host.FileUploadTaskStatusQueued, host.FileUploadTaskStatusProcessing:
			return resource.CompletedUpload{}, resource.ErrUploadPending
		default:
			return resource.CompletedUpload{}, resource.ErrNotFound
		}
	}
	original := file.GetData().Presets["main"]
	if original.RelativePath == "" || original.Size <= 0 || !b.config.MatchStorage(file) {
		return resource.CompletedUpload{}, resource.ErrNotFound
	}

	return resource.CompletedUpload{Key: original.RelativePath, Size: original.Size, MediaType: file.MimeType}, nil
}

func value(ptr *int64) int64 {
	if ptr == nil {
		return 0
	}
	return *ptr
}

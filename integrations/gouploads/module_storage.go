package gouploads

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/assurrussa/gouploads/host"
	laraveluploads "github.com/assurrussa/laravel-go-uploads/drivers/gouploads"
	"go.laravel.com/config"
	"go.laravel.com/storage"
)

// videoStorage keeps the GoUploads spool unchanged. Only the final write
// resolves the field's directory and Laravel disk, once from server config.
type videoStorage struct {
	prefix string
	host.Storage
	finals map[host.ObjectType]videoDestination
}

type videoDestination struct {
	prefix   string
	identity string
	storage  *laraveluploads.FinalDisk
	disk     *storage.Disk
}

func (v *moduleRuntime) finalStorage(ctx context.Context, fallback host.Storage) (*videoStorage, error) {
	files := &videoStorage{
		prefix: v.owner.prefix(), Storage: fallback, finals: make(map[host.ObjectType]videoDestination, len(v.targets)),
	}
	cfg := config.From(ctx).Filesystems
	for id, field := range v.targets {
		name := field.Settings.Disk
		if name == "" {
			name = cfg.Default
		}
		switch disk := cfg.Disks[name].(type) {
		case config.LocalDisk:
			if disk.Public {
				return nil, fmt.Errorf("video disk %q must be private", name)
			}
		case config.S3Disk, config.CloudDisk:
			// The host owns bucket visibility.
		default:
			return nil, fmt.Errorf("unsupported Laravel disk %q for video", name)
		}
		prefix := field.Settings.Directory
		// The finalizer includes a unique field marker in every key. Older
		// completed uploads can still be served with their existing disk keys.
		disk := storage.From(ctx).Disk(name)
		final, err := laraveluploads.NewFinalDisk(fallback, disk, prefix)
		if err != nil {
			return nil, fmt.Errorf("%s.%s: %w", field.Resource, field.Field, err)
		}
		files.finals[id] = videoDestination{
			prefix: prefix, storage: final, disk: disk,
			identity: destinationIdentity(config.From(ctx).App.BasePath, cfg.Disks[name], name, prefix),
		}
	}
	return files, nil
}

// Pin the physical location without storing credentials. Retiring a key on a
// renamed disk, a changed bucket, or an ambiguous driver requires host action.
func destinationIdentity(base string, disk config.Disk, name, prefix string) string {
	var parts []string
	switch d := disk.(type) {
	case config.LocalDisk:
		root := d.Root
		if !filepath.IsAbs(root) {
			root = filepath.Join(base, root)
		}
		parts = []string{"local", filepath.Clean(root)}
	case config.S3Disk:
		parts = []string{"s3", d.Endpoint, d.Bucket, d.Region, strconv.FormatBool(d.PathStyle)}
	case config.CloudDisk:
		parts = []string{"cloud", d.Endpoint, d.Bucket, d.Region}
	default:
		return ""
	}
	return identityKey(name, prefix+"\x00"+strings.Join(parts, "\x00"))
}

func (s *videoStorage) SavePersist(ctx context.Context, in host.SaveFileInput) (host.StoredFile, error) {
	suffix, ok := strings.CutPrefix(in.Dir, s.prefix+"/")
	kind, _, _ := strings.Cut(suffix, "/")
	final, configured := s.finals[host.ObjectType(kind)]
	if !ok || !configured || !fs.ValidPath(suffix) || strings.Count(suffix, "/") != 2 {
		return host.StoredFile{}, fmt.Errorf("video destination is no longer configured: %w", fs.ErrInvalid)
	}
	in.Dir = final.prefix + "/" + suffix
	return final.storage.SavePersist(ctx, in)
}

func (s *videoStorage) existing(key string) host.Storage {
	parts := strings.Split(key, "/")
	if len(parts) >= 5 && fs.ValidPath(key) {
		kind := host.ObjectType(parts[len(parts)-4])
		if final, ok := s.finals[kind]; ok && strings.Join(parts[:len(parts)-4], "/") == final.prefix {
			return final.storage
		}
	}
	return s.Storage
}

func (s *videoStorage) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	return s.existing(key).Open(ctx, key)
}

func (s *videoStorage) Exists(ctx context.Context, in host.ExistFileInput) (host.ExistFile, error) {
	return s.existing(in.Path).Exists(ctx, in)
}

func (s *videoStorage) Delete(ctx context.Context, key string) error {
	return s.existing(key).Delete(ctx, key)
}

func (s *videoStorage) DeleteBatch(ctx context.Context, keys []string) error {
	for _, key := range keys {
		if err := s.Delete(ctx, key); err != nil {
			return err
		}
	}
	return nil
}

// originalForResize resolves a committed GoUploads original to the field's
// private Laravel disk. It deliberately never falls back to the TUS spool
// and never accepts a URL from a job payload.
func (s *videoStorage) originalForResize(file host.File) (*storage.Disk, string, bool) {
	final, ok := s.finals[file.ObjectType]
	if !ok || file.ID <= 0 || file.DeletedAt.Valid || file.BlockCause != nil ||
		!file.IsUploadCompleted() || file.ObjectID.Int64() <= 0 {
		return nil, "", false
	}
	main := file.GetData().Presets["main"]
	prefix := path.Join(final.prefix, file.ObjectType.String(), strconv.FormatInt(file.ObjectID.Int64(), 10))
	remainder, ok := strings.CutPrefix(main.RelativePath, prefix+"/")
	if !ok || main.Size <= 0 || !fs.ValidPath(remainder) || strings.Count(remainder, "/") != 1 {
		return nil, "", false
	}
	return final.disk, main.RelativePath, true
}

func (v *moduleRuntime) matchesFinal(file host.File) bool {
	_, _, ok := v.final.originalForResize(file)
	return ok
}

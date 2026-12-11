package gouploads //nolint:testpackage // Exercises the private Laravel disk adapter.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/assurrussa/gouploads/host"
	laravel "go.laravel.com"
	"go.laravel.com/config"

	"github.com/assurrussa/flint/resource"
)

func TestVideoFinalStorageUsesFieldLocation(t *testing.T) {
	root := t.TempDir()
	app, err := laravel.New(laravel.Options{
		Env: config.NewEnv(map[string]string{"APP_BASE_PATH": root, "APP_ENV": "testing"}),
		Configure: func(cfg *config.Config, _ *config.Env) {
			cfg.Filesystems.Default = "original"
			cfg.Filesystems.Disks = map[string]config.Disk{
				"original":  config.LocalDisk{Root: filepath.Join(root, "original")},
				"alternate": config.LocalDisk{Root: filepath.Join(root, "alternate")},
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	ctx := app.Context(t.Context())
	staging, err := host.NewStorage(host.StorageConfig{
		Driver: host.StorageDriverLocal, Local: host.StorageLocalConfig{Root: filepath.Join(root, "stage")},
	})
	if err != nil {
		t.Fatal(err)
	}
	target := resource.UploadTarget{Resource: "sellers", Field: "clip"}
	kind := slotType(target)
	runtime := &moduleRuntime{
		owner: NewModule(Options{LegacyStarter: true}),
		targets: map[host.ObjectType]resource.ResumableUploadField{kind: {
			Resource: target.Resource, Field: target.Field,
			Settings: resource.Upload{Directory: "media/sellers", Disk: "alternate"},
		}},
	}
	final, err := runtime.finalStorage(ctx, staging)
	if err != nil {
		t.Fatal(err)
	}
	const content = "example"
	suffix := kind.String() + "/1/1ee1f9cc-77a1-4a50-8c20-05b0635f040f"
	saved, err := final.SavePersist(ctx, host.SaveFileInput{
		Dir: runtime.owner.prefix() + "/" + suffix, FileName: "main.mp4", Reader: strings.NewReader(content), Size: int64(len(content)),
		MimeType: "video/mp4",
	})
	if err != nil || saved.RelativePath != "media/sellers/"+suffix+"/main.mp4" {
		t.Fatalf("finalized on wrong path: %+v, %v", saved, err)
	}
	onDisk := filepath.Join(root, "alternate", saved.RelativePath)
	if actual, err := os.ReadFile(onDisk); err != nil || string(actual) != content {
		t.Fatalf("expected bytes on the field's disk: %q, %v", actual, err)
	}
	if _, err := os.Stat(filepath.Join(root, "original", saved.RelativePath)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("unexpected object on the default disk: %v", err)
	}
	if err := final.Delete(ctx, saved.RelativePath); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(onDisk); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("delete did not reach the final disk: %v", err)
	}
}

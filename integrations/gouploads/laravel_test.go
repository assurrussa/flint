package gouploads //nolint:testpackage // Uses the fixture job table and integration wiring.

import (
	"testing"

	"github.com/assurrussa/gouploads/host"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/storage"
)

func TestLaravelPersistenceRejectsInvalidMapping(t *testing.T) {
	writer, err := db.Open(db.Config{URL: "sqlite::memory:"}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = writer.Close() })
	disk := storage.Use("local")
	base := host.StorageConfig{
		Driver: host.StorageDriverLocal, ProcessingMode: host.ProcessingOriginalOnly,
		Local: host.StorageLocalConfig{Root: t.TempDir()}, Public: host.StoragePublicConfig{Prefix: "media/products"},
	}
	for _, tc := range []struct {
		name   string
		writer *db.DB
		driver string
		prefix string
		jobs   string
	}{
		{name: "missing writer", driver: base.Driver, prefix: base.Public.Prefix, jobs: nativeJobs},
		{name: "S3 staging", writer: writer, driver: host.StorageDriverS3, prefix: base.Public.Prefix, jobs: nativeJobs},
		{name: "native queue", writer: writer, driver: base.Driver, prefix: base.Public.Prefix, jobs: "jobs"},
		{name: "staging prefix", writer: writer, driver: base.Driver, prefix: "tmp", jobs: nativeJobs},
		{name: "uppercase prefix", writer: writer, driver: base.Driver, prefix: "Media/Products", jobs: nativeJobs},
		{name: "repeated dashes", writer: writer, driver: base.Driver, prefix: "product--photos", jobs: nativeJobs},
		{name: "space in prefix", writer: writer, driver: base.Driver, prefix: "media/My Photos", jobs: nativeJobs},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base
			cfg.Driver, cfg.Public.Prefix = tc.driver, tc.prefix
			if _, err := NewLaravelPersistence(tc.writer, cfg, disk, tc.jobs); err == nil {
				t.Fatal("accepted invalid mapping")
			}
		})
	}
	if _, err := NewLaravelPersistence(writer, base, disk, nativeJobs); err != nil {
		t.Fatal(err)
	}
}

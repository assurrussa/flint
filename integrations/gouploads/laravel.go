package gouploads

import (
	"errors"

	"github.com/assurrussa/gouploads/host"
	laraveluploads "github.com/assurrussa/laravel-go-uploads/drivers/gouploads"
	laraveloutbox "github.com/assurrussa/laravel-go-uploads/drivers/outbox"
	"go.laravel.com/db"
	"go.laravel.com/storage"
)

// LaravelPersistence connects an existing Laravel writer and final disk to a
// local GoUploads TUS spool. The host still owns migrations and workers.
type LaravelPersistence struct {
	Reader      host.SQLReader
	Transaction host.SQLTransaction
	Outbox      host.UploadOutbox
	Storage     host.Storage
}

// NewLaravelPersistence uses the same final prefix as cfg. Configure that
// prefix once, point the Resource field at it, and use Storage as the override
// for the host-owned runtime. The Laravel writer and job table must match the
// worker's layout; this does not replace Laravel queues or create a worker.
func NewLaravelPersistence(
	writer *db.DB, cfg host.StorageConfig, disk *storage.Disk, jobsTable string,
) (LaravelPersistence, error) {
	if cfg.Driver != host.StorageDriverLocal {
		return LaravelPersistence{}, errors.New("upload persistence requires local GoUploads TUS staging")
	}
	producer, err := laraveloutbox.NewProducer(writer, jobsTable)
	if err != nil {
		return LaravelPersistence{}, err
	}
	stage, err := host.NewStorage(cfg)
	if err != nil {
		return LaravelPersistence{}, err
	}
	final, err := laraveluploads.NewFinalDisk(stage, disk, cfg.Public.Prefix)
	if err != nil {
		return LaravelPersistence{}, err
	}
	return LaravelPersistence{
		Reader: laraveluploads.HostReader(writer), Transaction: laraveluploads.HostTransaction(writer),
		Outbox: producer, Storage: final,
	}, nil
}

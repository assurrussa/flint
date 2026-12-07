// Package resourcefiles stores ordinary Resource uploads on Laravel disks.
// It does not attach objects to records or delete previously referenced objects.
package resourcefiles

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"go.laravel.com/storage"
	"go.laravel.com/web"
)

var (
	ErrSize = errors.New("the file is empty or exceeds the permitted size")
	ErrType = errors.New("the uploaded file type is not allowed")
)

// Store validates a Laravel multipart file and writes it to a new, generated
// disk-relative key. The disk and directory must come from host config, never
// from the request. The caller must authorize the operation before storing.
func Store(
	ctx context.Context, disk *storage.Disk, directory string, upload *web.Upload, maxBytes int64, mediaTypes []string,
) (string, error) {
	if upload == nil || upload.Size <= 0 || upload.Size > maxBytes {
		return "", ErrSize
	}
	if !slices.Contains(mediaTypes, upload.ContentType()) {
		return "", ErrType
	}

	key, err := upload.Store(ctx, disk, directory)
	if err != nil {
		return "", fmt.Errorf("store resource upload: %w", err)
	}

	return key, nil
}

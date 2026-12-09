// Package resourcefiles applies Resource upload policy to Laravel multipart files.
package resourcefiles

import (
	"errors"
	"slices"

	"go.laravel.com/web"
)

var (
	ErrSize = errors.New("the file is empty or exceeds the permitted size")
	ErrType = errors.New("the uploaded file type is not allowed")
)

// Validate checks the host's byte limit and MIME allowlist using Laravel's content detection.
func Validate(upload *web.Upload, maxBytes int64, mediaTypes []string) error {
	if upload == nil || upload.Size <= 0 || upload.Size > maxBytes {
		return ErrSize
	}
	if !slices.Contains(mediaTypes, upload.ContentType()) {
		return ErrType
	}
	return nil
}

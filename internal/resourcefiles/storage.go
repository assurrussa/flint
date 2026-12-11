// Package resourcefiles applies Resource upload policy to Laravel multipart files.
package resourcefiles

import (
	"errors"
	"slices"
	"strings"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/resource"
)

var (
	ErrSize           = errors.New("the file is empty or exceeds the permitted size")
	ErrType           = errors.New("the uploaded file type is not allowed")
	ErrUseVideoEditor = errors.New("use the rich text editor to upload video. Automatic compression supports MP4")
)

// Validate checks the host's byte limit and MIME allowlist using Laravel's content detection.
func Validate(upload *web.Upload, settings *resource.Upload) error {
	if upload == nil || upload.Size <= 0 || upload.Size > settings.MaxBytes {
		return ErrSize
	}
	mediaType := upload.ContentType()
	if strings.HasPrefix(mediaType, "video/") && reservesVideoForEditor(settings) {
		return ErrUseVideoEditor
	}
	if !slices.Contains(settings.MediaTypes, mediaType) {
		return ErrType
	}
	return nil
}

// MultipartMediaTypes returns the types that can go through the ordinary form.
func MultipartMediaTypes(settings *resource.Upload) []string {
	if !reservesVideoForEditor(settings) {
		return settings.MediaTypes
	}
	return slices.DeleteFunc(slices.Clone(settings.MediaTypes), func(mediaType string) bool {
		return strings.HasPrefix(mediaType, "video/")
	})
}

func reservesVideoForEditor(settings *resource.Upload) bool {
	policy, ok := settings.InlineVideo.(resource.VideoProcessingPolicy)
	return ok && policy.RequiresVideoProcessing()
}

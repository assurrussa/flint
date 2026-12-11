package laravelmodel

import (
	"errors"
	"fmt"
	"slices"

	"github.com/assurrussa/flint/resource"
)

// ResolveUploadProfiles expands named uploads before the ordinary field
// compiler validates them. The same registration may be used on two panels.
func ResolveUploadProfiles(
	fields []resource.Field, profiles map[string]resource.Upload, directory string,
) ([]resource.Field, error) {
	if !validUploadDirectory(directory) {
		return nil, errors.New("resource upload directory must be a normalized disk-relative prefix")
	}
	resolved := slices.Clone(fields)
	for i, field := range resolved {
		if field.UploadProfile == nil {
			if field.ConfigureUpload != nil {
				return nil, fmt.Errorf("field %s: an upload override requires a named profile", field.Key)
			}
			if field.Upload != nil && field.Upload.Directory == "" && directory != "" {
				settings := *field.Upload
				settings.Directory = directory
				field.Upload = &settings
				resolved[i] = field
			}
			continue
		}
		name := *field.UploadProfile
		if field.Upload != nil || !resourceKey.MatchString(name) {
			return nil, fmt.Errorf("field %s: invalid upload profile %q", field.Key, name)
		}
		settings, ok := profiles[name]
		if !ok {
			return nil, fmt.Errorf("field %s: unknown upload profile %q", field.Key, name)
		}
		settings.MediaTypes = slices.Clone(settings.MediaTypes)
		if settings.Directory == "" {
			settings.Directory = directory
		}
		if field.ConfigureUpload != nil {
			field.ConfigureUpload(&settings)
		}
		field.Upload, field.UploadProfile, field.ConfigureUpload = &settings, nil, nil
		if settings.Preview == resource.Image && field.Display == "" {
			field.Display = resource.Image
		}
		field.Create, field.Update = settings.Mode != resource.TUS, true
		resolved[i] = field
	}
	for i, field := range resolved {
		if field.Upload == nil || field.Upload.InlineVideoProfile == "" {
			continue
		}
		upload, err := resolveInlineVideoProfile(*field.Upload, profiles)
		if err != nil {
			return nil, fmt.Errorf("field %s: %w", field.Key, err)
		}
		resolved[i].Upload = upload
	}
	return resolved, nil
}

func resolveInlineVideoProfile(upload resource.Upload, profiles map[string]resource.Upload) (*resource.Upload, error) {
	profile := profiles[upload.InlineVideoProfile]
	provider, ok := profile.Resumable.(resource.RichTextVideoUpload)
	if !ok || profile.Mode != resource.TUS || upload.Directory == "" ||
		upload.Mode == resource.TUS || !slices.Contains(upload.MediaTypes, "video/mp4") {
		return nil, fmt.Errorf("invalid RichText video upload profile %q", upload.InlineVideoProfile)
	}
	upload.InlineVideo = provider
	return &upload, nil
}

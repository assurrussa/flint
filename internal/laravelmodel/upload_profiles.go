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
	return resolved, nil
}

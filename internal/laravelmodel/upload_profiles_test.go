package laravelmodel_test

import (
	"strings"
	"testing"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func TestUploadProfilesKeepDeclarationsAndOverridesIsolated(t *testing.T) {
	profiles := map[string]resource.Upload{
		"image": {Mode: resource.Multipart, Disk: "media", Preview: resource.Image, MaxBytes: 128, MediaTypes: []string{"image/png"}},
	}
	source := []resource.Field{
		fields.FileFromProfile("edited", "Edited", "image", fields.ConfigureUpload(func(u *resource.Upload) {
			u.Disk, u.Preview, u.Directory = "", "", "private/avatars"
			u.MaxBytes = 64
			u.MediaTypes[0] = "image/jpeg"
		})),
		fields.FileFromProfile("plain", "Plain", "image"),
	}
	got, err := laravelmodel.ResolveUploadProfiles(source, profiles)
	if err != nil {
		t.Fatal(err)
	}
	first, second := got[0], got[1]
	if first.Upload.Disk != "" || first.Upload.Preview != "" || first.Upload.MaxBytes != 64 ||
		first.Upload.Directory != "private/avatars" || first.Upload.MediaTypes[0] != "image/jpeg" {
		t.Fatalf("effective override = %+v", first.Upload)
	}
	if second.Upload.Disk != "media" || second.Upload.MaxBytes != 128 || second.Upload.MediaTypes[0] != "image/png" ||
		second.Display != resource.Image || !second.Create || !second.Update {
		t.Fatalf("unexpected inherited declaration: %+v, upload %+v", second, second.Upload)
	}
	if source[0].Upload != nil || source[0].UploadProfile == nil || profiles["image"].MediaTypes[0] != "image/png" {
		t.Fatal("resolving a field must not edit the declaration or shared profile")
	}
}

func TestUploadProfilesFailClosed(t *testing.T) {
	valid := resource.Upload{MaxBytes: 128, MediaTypes: []string{"image/png"}}
	cases := []struct {
		name, profile, want string
		configure           func(*resource.Upload)
	}{
		{name: "unknown", profile: "other", want: "unknown upload profile"},
		{name: "empty", want: "invalid upload profile"},
		{
			name: "invalid override", profile: "image", want: "disk-relative prefix",
			configure: func(u *resource.Upload) { u.Directory = "../wrong" },
		},
		{
			name: "no TUS provider", profile: "image", want: "requires an upload provider",
			configure: func(u *resource.Upload) { u.Mode = resource.TUS },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fields, err := laravelmodel.ResolveUploadProfiles([]resource.Field{
				fields.FileFromProfile("name", "Name", tc.profile, fields.ConfigureUpload(tc.configure)),
			}, map[string]resource.Upload{"image": valid})
			if err == nil {
				def, opts := displayResource(fields[0])
				def.Concurrency.LastWriteWins = true
				_, err = laravelmodel.Compile(def, opts)
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}

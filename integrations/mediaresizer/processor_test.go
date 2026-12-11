package mediaresizer_test

import (
	"testing"

	media "github.com/assurrussa/laravel-go-uploads/integrations/mediaresizer"

	"github.com/assurrussa/flint/integrations/mediaresizer"
	"github.com/assurrussa/flint/resource"
)

func imageConfig() mediaresizer.Config {
	return mediaresizer.Config{
		Endpoint: "http://127.0.0.1:12345/jobs", Token: "fixture",
		Profiles: []mediaresizer.Profile{{
			Name: "article", MediaType: "image", Primary: "preview", Automatic: true,
			Presets: []media.Preset{{Name: "preview", Format: "png", Width: 320, Height: 320, Fit: "inside"}},
		}},
	}
}

func TestImageProfileOnlyAdmitsEligibleUploads(t *testing.T) {
	p, err := mediaresizer.New(imageConfig())
	if err != nil {
		t.Fatal(err)
	}
	if p.LegacyStrategy() || p.Field("video") != nil || p.AttachmentField("article", "video") != nil {
		t.Fatal("image-only processor must not expose undeclared video profiles")
	}
	photo := p.Field("article")
	if photo == nil {
		t.Fatal("missing image processor")
	}
	for _, file := range []resource.CommittedFile{
		{Key: "sample.mp4", Process: true},
		{Key: "document.pdf"},
		{Key: "image.png", Resumable: true},
	} {
		if err := photo.Admit(t.Context(), file); err != nil {
			t.Errorf("unexpected processing for %+v: %v", file, err)
		}
	}
	if err := photo.Admit(t.Context(), resource.CommittedFile{Key: "image.png"}); err == nil {
		t.Fatal("automatic image admission silently succeeded without the configured worker")
	}
}

func TestProfileNamesMustBeUnique(t *testing.T) {
	cfg := imageConfig()
	cfg.Profiles = append(cfg.Profiles, cfg.Profiles[0])
	if _, err := mediaresizer.New(cfg); err == nil {
		t.Fatal("duplicate processing profiles accepted")
	}
}

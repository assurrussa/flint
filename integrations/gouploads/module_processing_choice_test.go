package gouploads //nolint:testpackage // Verify the trusted transport metadata boundary.

import (
	"context"
	"testing"

	"github.com/assurrussa/gouploads/host"

	"github.com/assurrussa/flint/resource"
)

type managedTestProcessor struct {
	resource.FileProcessor
	automatic bool
}

func (p managedTestProcessor) Automatic() bool { return p.automatic }

func TestManagedProcessingChoiceUsesTheInstalledField(t *testing.T) {
	for _, scenario := range []struct {
		name, filename string
		configured     bool
		automatic      bool
		chosen         bool
		want           bool
	}{
		{name: "unconfigured field", filename: "clip.mp4", chosen: true},
		{name: "manual omitted", filename: "clip.mp4", configured: true},
		{name: "manual selected", filename: "clip.mp4", configured: true, chosen: true, want: true},
		{name: "automatic without metadata", filename: "clip.mp4", configured: true, automatic: true, want: true},
		{name: "webm original", filename: "clip.webm", configured: true, automatic: true, chosen: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			u := NewModule(Options{Processing: automaticProcessor{}, ProcessAllVideos: true})
			field := resource.ResumableUploadField{Settings: u.Video()}
			if scenario.configured {
				field.Settings.Processing = managedTestProcessor{automatic: scenario.automatic}
			}
			v := moduleRuntime{owner: u, managedVideos: true, targets: map[host.ObjectType]resource.ResumableUploadField{"lesson": field}}
			in := host.TusCreateRequest{
				FileName: scenario.filename,
				Metadata: map[string]string{
					"entity_type": "lesson", metadataContext: u.legacyProcessor().Strategy(),
					processingChoiceMetadata: processingSelected,
				},
			}
			ctx := context.WithValue(t.Context(), processingChoiceKey{}, scenario.chosen)
			v.configureProcessingChoice(ctx, in)
			if got := in.Metadata[processingChoiceMetadata] == processingSelected; got != scenario.want {
				t.Fatalf("stored processing choice = %t, want %t", got, scenario.want)
			}
			if in.Metadata[metadataContext] != u.strategy() {
				t.Fatal("a managed session must not enqueue the legacy processor")
			}
		})
	}
}

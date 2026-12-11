package gouploads

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/assurrussa/gouploads/host"
	"github.com/google/uuid"
	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/resource"
)

const (
	processingChoiceMetadata = "flint_media_process"
	processingSelected       = "true"
	processingChoices        = "flint_gouploads_processing_choices"
	finalizationKeyColumn    = "finalization_key"
)

type processingChoiceKey struct{}

func managedVideoField(settings resource.Upload) bool {
	return settings.Processing != nil && slices.Contains(settings.MediaTypes, mimeMP4)
}

func automaticProcessing(settings resource.Upload) bool {
	mode, ok := settings.Processing.(resource.FileProcessingMode)
	return ok && mode.Automatic()
}

func (v *moduleRuntime) configureProcessingChoice(ctx context.Context, in host.TusCreateRequest) {
	// Only the guarded request may express a preference. GoUploads stores a
	// whitelist of native metadata, so our bridge passes the separate choice
	// in context and materializes it only for a configured, admitted field.
	delete(in.Metadata, processingChoiceMetadata)
	field := v.targets[host.ObjectType(in.Metadata["entity_type"])]
	if v.managedVideos {
		// The old context is still registered to finish existing sessions.
		// New sessions use only the profile installed on their own field.
		in.Metadata[metadataContext] = v.owner.strategy()
	}
	if managedVideoField(field.Settings) {
		want, _ := ctx.Value(processingChoiceKey{}).(bool)
		if strings.EqualFold(filepath.Ext(in.FileName), ".mp4") && (want || automaticProcessing(field.Settings)) {
			in.Metadata[processingChoiceMetadata] = processingSelected
		}
		return
	}
	if !v.managedVideos && v.owner.RequiresVideoProcessing() {
		in.Metadata[metadataContext] = v.owner.legacyProcessor().Strategy()
	}
}

func processingChoiceMigration() db.Migration {
	return db.Migration{Name: "2026_12_11_140004_flint_gouploads_processing_choices", Run: func(ctx context.Context) error {
		return schema.Create(ctx, processingChoices, func(t *schema.Blueprint) {
			t.UUID(finalizationKeyColumn).Primary()
		})
	}}
}

func (v *moduleRuntime) recordProcessingChoice(ctx context.Context, key string) error {
	parsed, err := uuid.Parse(key)
	if err != nil || parsed == uuid.Nil || parsed.String() != key {
		return errors.New("gouploads: missing durable processing choice identifier")
	}
	_, err = db.Table(processingChoices).On(v.writer.Within(ctx)).InsertOrIgnore(ctx, db.Values{finalizationKeyColumn: key})
	return err
}

func (v *moduleRuntime) resolveProcessingChoice(ctx context.Context, receipt string) (bool, error) {
	id, err := numericID(receipt)
	if err != nil {
		return false, err
	}
	finalizations := "gouploads_finalizations"
	if v.writer.Dialect() == db.Postgres {
		tables, _, err := postgresLayout()
		if err != nil {
			return false, err
		}
		finalizations = tables.Finalizations
	}
	return db.Table(finalizations).On(v.writer.Within(ctx)).
		Join(processingChoices, finalizations+"."+finalizationKeyColumn, "=", processingChoices+"."+finalizationKeyColumn).
		WhereEq(finalizations+".file_id", id).Exists(ctx)
}

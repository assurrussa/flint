package main

import (
	"context"
	"path"
	"strconv"
	"strings"

	"github.com/assurrussa/gouploads/host"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/resource"
)

func (v *videoRuntime) Processing(ctx context.Context, target resource.UploadTarget, original string) (resource.ProcessingResult, error) {
	var result resource.ProcessingResult
	if v.writer == nil || v.final == nil {
		return result, nil
	}
	kind := slotType(target)
	if _, ok := v.targets[kind]; !ok {
		return result, resource.ErrNotFound
	}
	id, err := strconv.ParseInt(target.RecordID, 10, 64)
	if err != nil || id <= 0 {
		return result, resource.ErrNotFound
	}

	// The starter file table is already owned and migrated by GoUploads.
	// Use Laravel on its exact writer, then verify the completed native
	// metadata before exposing a sibling object. No browser key is accepted.
	row, err := db.Table(videoFiles).On(v.writer).Select("id").
		WhereEq("object_type", kind.String()).WhereEq("object_id", id).
		WhereEq("folder_path", path.Dir(original)).WhereEq("filename", path.Base(original)).
		WhereNull("deleted_at").First[struct {
		ID int64 `db:"id"`
	}](ctx)
	if db.IsNotFound(err) {
		return result, nil
	}
	if err != nil || row.ID <= 0 {
		return result, err
	}
	file, err := v.files.GetByID(ctx, row.ID)
	if err != nil {
		return result, err
	}
	if _, key, ok := v.final.originalForResize(file); !ok || key != original ||
		file.ObjectType != kind || file.ObjectID.Int64() != id {
		return result, nil
	}
	if output := processedOutput(original, file); output.Key != "" {
		return output, nil
	}
	if v.processing == nil || !v.processing.allows(kind) {
		return result, nil
	}
	result.State, err = processingJobState(ctx, v.writer, row.ID)
	if err != nil || result.State != "" {
		return result, err
	}
	// The worker commits the copy before acknowledging its job. A read
	// spanning those commits can first see the old metadata and no job.
	file, err = v.files.GetByID(ctx, row.ID)
	if err != nil {
		return result, err
	}
	if _, key, ok := v.final.originalForResize(file); ok && key == original {
		return processedOutput(original, file), nil
	}
	return result, nil
}

func processedOutput(original string, file host.File) resource.ProcessingResult {
	var result resource.ProcessingResult
	for name, preset := range file.GetData().Presets {
		if !isProcessedVideo(original, name, preset) {
			continue
		}
		if result.Key != "" {
			return resource.ProcessingResult{} // Do not guess between multiple copies.
		}
		result = resource.ProcessingResult{State: resource.ProcessingReady, Key: preset.RelativePath}
	}
	return result
}

// The two named jobs are already the durable source for active and failed
// processing. Read only their exact numeric file ID, never return payloads.
func processingJobState(ctx context.Context, writer *db.DB, id int64) (string, error) {
	fileID := strconv.FormatInt(id, 10)
	exists := func(table string) (bool, error) {
		q := db.Table(table).On(writer).WhereIn("name", []string{resizeAdmissionJob, resizePollJob})
		switch writer.Dialect() {
		case db.Postgres:
			q = q.WhereRaw("(CASE WHEN name IN (?, ?) THEN CAST(payload AS jsonb) ->> 'fileId' END) = ?",
				resizeAdmissionJob, resizePollJob, fileID)
		case db.MySQL:
			q = q.WhereRaw("JSON_UNQUOTE(JSON_EXTRACT(CASE WHEN JSON_VALID(payload) THEN payload ELSE '{}' END, '$.fileId')) = ?", fileID)
		default:
			q = q.WhereRaw("CAST(json_extract(CASE WHEN json_valid(payload) THEN payload ELSE '{}' END, '$.fileId') AS TEXT) = ?", fileID)
		}
		return q.Exists(ctx)
	}
	if active, err := exists(videoJobs); active || err != nil {
		return resource.ProcessingPending, err
	}
	if failed, err := exists(videoJobs + "_failed"); failed || err != nil {
		return resource.ProcessingFailed, err
	}
	return "", nil
}

func isProcessedVideo(original string, name host.PresetName, preset host.FilePreset) bool {
	return strings.HasPrefix(name.String(), "flint-resized-") && preset.PresetName == name.String() &&
		readyResizeArtifact(preset) && preset.MimeType == videoMIME && preset.MediaType == "video" &&
		preset.RelativePath == path.Join(path.Dir(original), name.String()+".mp4")
}

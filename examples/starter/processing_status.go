package main

import (
	"context"
	"path"
	"strconv"

	"github.com/assurrussa/laravel-go-uploads/integrations/mediaresizer"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/resource"
)

func (v *videoRuntime) Processing(
	ctx context.Context, target resource.UploadTarget, original string,
) (resource.ProcessingResult, error) {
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
	if key := mediaresizer.FindReadyDerivative(file, original, "video", "mp4"); key != "" {
		return resource.ProcessingResult{State: resource.ProcessingReady, Key: key}, nil
	}
	if v.processing == nil || !v.processing.allows(kind) {
		return result, nil
	}
	result.State, err = mediaresizer.JobState(ctx, v.writer, videoJobs, videoJobs+"_failed", row.ID)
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
		if key := mediaresizer.FindReadyDerivative(file, original, "video", "mp4"); key != "" {
			return resource.ProcessingResult{State: resource.ProcessingReady, Key: key}, nil
		}
	}
	return result, nil
}

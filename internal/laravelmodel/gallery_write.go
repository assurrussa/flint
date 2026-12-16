package laravelmodel

import (
	"context"
	"errors"
	"fmt"
	"path"
	"reflect"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/galleryreceipt"
	"github.com/assurrussa/flint/internal/resourcefiles"
	"github.com/assurrussa/flint/resource"
)

// StageGalleryFile validates and stores a single multipart upload on the attachment resource's
// private disk and returns a signed receipt without mutating the database yet.
func (s *store[T]) StageGalleryFile(
	ctx context.Context, parentID, fieldKey string, upload *web.Upload,
) (resource.StagedGalleryUpload, error) {
	if !accesscheck.AllowsMutation(ctx) {
		return resource.StagedGalleryUpload{}, resource.ErrForbidden
	}
	g, err := s.gallery(fieldKey)
	if err != nil {
		return resource.StagedGalleryUpload{}, err
	}
	if !g.field.Update {
		return resource.StagedGalleryUpload{}, resource.ErrForbidden
	}
	if _, err := s.galleryParent(db.Writer(ctx), parentID, resource.Update); err != nil {
		return resource.StagedGalleryUpload{}, err
	}
	return g.target.stageGalleryFile(ctx, s.descriptor.Key, parentID, fieldKey, g.bind, upload)
}

// StageGalleryTUS resolves a finalized TUS receipt into a signed gallery staging receipt.
func (s *store[T]) StageGalleryTUS(
	ctx context.Context, parentID, fieldKey, receipt string,
) (resource.StagedGalleryUpload, error) {
	if !accesscheck.AllowsMutation(ctx) {
		return resource.StagedGalleryUpload{}, resource.ErrForbidden
	}
	g, err := s.gallery(fieldKey)
	if err != nil {
		return resource.StagedGalleryUpload{}, err
	}
	if !g.field.Update {
		return resource.StagedGalleryUpload{}, resource.ErrForbidden
	}
	if _, err := s.galleryParent(db.Writer(ctx), parentID, resource.Update); err != nil {
		return resource.StagedGalleryUpload{}, err
	}
	return g.target.stageGalleryTUS(ctx, s.descriptor.Key, parentID, fieldKey, g.bind, receipt)
}

func (s *store[T]) stageGalleryFile(
	ctx context.Context, resourceKey, parentID, fieldKey string, b *galleryTargetBinding, upload *web.Upload,
) (resource.StagedGalleryUpload, error) {
	if err := s.Authorize(ctx, resource.Create); err != nil {
		return resource.StagedGalleryUpload{}, err
	}
	if upload == nil {
		return resource.StagedGalleryUpload{}, &resource.ValidationError{
			Fields: map[string]string{fieldKey: "Select a file to upload."},
		}
	}
	if err := resourcefiles.Validate(upload, b.file.field.Upload); err != nil {
		return resource.StagedGalleryUpload{}, err
	}
	disk, err := s.galleryDisk(ctx, b.file)
	if err != nil {
		return resource.StagedGalleryUpload{}, err
	}
	dir := b.file.field.Upload.Directory
	objectKey, err := upload.Store(ctx, storage.From(ctx).Disk(disk), dir)
	if err != nil {
		return resource.StagedGalleryUpload{}, err
	}
	if !resourcefiles.ValidObjectKey(b.file.field.Upload, objectKey) {
		return resource.StagedGalleryUpload{}, resource.ErrForbidden
	}
	label := sanitizeGalleryLabel(upload.Name, objectKey)
	mimeType := upload.ContentType()
	if mimeType == "" {
		mimeType = resource.RichTextMediaMIME(objectKey)
	}
	token, err := galleryreceipt.Sign(ctx, galleryreceipt.Payload{
		Resource:  resourceKey,
		ParentID:  parentID,
		Field:     fieldKey,
		Disk:      disk,
		ObjectKey: objectKey,
		Label:     label,
		MIME:      mimeType,
		Size:      upload.Size,
	}, time.Now())
	if err != nil {
		return resource.StagedGalleryUpload{}, err
	}
	return resource.StagedGalleryUpload{
		Receipt: token,
		Label:   label,
		MIME:    mimeType,
		Kind:    galleryKindFromMIME(mimeType),
		Size:    upload.Size,
	}, nil
}

func (s *store[T]) stageGalleryTUS(
	ctx context.Context, resourceKey, parentID, fieldKey string, b *galleryTargetBinding, receipt string,
) (resource.StagedGalleryUpload, error) {
	if err := s.Authorize(ctx, resource.Create); err != nil {
		return resource.StagedGalleryUpload{}, err
	}
	u := b.file.field.Upload
	if u == nil || u.Resumable == nil {
		return resource.StagedGalleryUpload{}, resource.ErrNotFound
	}
	disk, err := s.galleryDisk(ctx, b.file)
	if err != nil {
		return resource.StagedGalleryUpload{}, err
	}
	target := resource.UploadTarget{Resource: resourceKey, RecordID: parentID, Field: fieldKey}
	resolved, err := u.Resumable.Resolve(ctx, target, receipt)
	if err != nil {
		return resource.StagedGalleryUpload{}, err
	}
	if !resourcefiles.ValidObjectKey(u, resolved.Key) {
		return resource.StagedGalleryUpload{}, resource.ErrForbidden
	}
	label := sanitizeGalleryLabel("", resolved.Key)
	mimeType := resolved.MediaType
	if mimeType == "" {
		mimeType = resource.RichTextMediaMIME(resolved.Key)
	}
	token, err := galleryreceipt.Sign(ctx, galleryreceipt.Payload{
		Resource:  resourceKey,
		ParentID:  parentID,
		Field:     fieldKey,
		Disk:      disk,
		ObjectKey: resolved.Key,
		Label:     label,
		MIME:      mimeType,
		Size:      resolved.Size,
	}, time.Now())
	if err != nil {
		return resource.StagedGalleryUpload{}, err
	}
	return resource.StagedGalleryUpload{
		Receipt: token,
		Label:   label,
		MIME:    mimeType,
		Kind:    galleryKindFromMIME(mimeType),
		Size:    resolved.Size,
	}, nil
}

func sanitizeGalleryLabel(filename, objectKey string) string {
	name := strings.TrimSpace(path.Base(strings.ReplaceAll(filename, "\\", "/")))
	if name == "" || name == "." || name == "/" {
		name = path.Base(objectKey)
	}
	if len(name) > 120 {
		name = name[:120]
	}
	return name
}

// SaveGallery atomically persists gallery additions, removals, reordering, and cover selection
// in one transaction while enforcing both parent and per-item optimistic revision locking.
func (s *store[T]) SaveGallery(
	ctx context.Context, parentID, fieldKey string, input resource.GallerySaveInput,
) (resource.GalleryState, error) {
	if !accesscheck.AllowsMutation(ctx) {
		return resource.GalleryState{}, resource.ErrForbidden
	}
	g, err := s.gallery(fieldKey)
	if err != nil {
		return resource.GalleryState{}, err
	}
	if !g.field.Update {
		return resource.GalleryState{}, resource.ErrForbidden
	}
	expectedRev, err := strconv.ParseInt(input.Revision, 10, 64)
	if err != nil {
		return resource.GalleryState{}, resource.ErrInvalidQuery
	}
	if len(input.Items) < g.cfg.MinItems || len(input.Items) > g.cfg.MaxItems {
		return resource.GalleryState{}, &resource.ValidationError{
			Fields: map[string]string{
				fieldKey: fmt.Sprintf("Keep between %d and %d gallery items.", g.cfg.MinItems, g.cfg.MaxItems),
			},
		}
	}
	if input.CoverIndex != nil {
		if !g.cfg.AllowCover || *input.CoverIndex < 0 || *input.CoverIndex >= len(input.Items) {
			return resource.GalleryState{}, resource.ErrInvalidQuery
		}
	}

	verified, err := verifyGalleryReceipts(ctx, s.descriptor.Key, parentID, fieldKey, input.Items)
	if err != nil {
		return resource.GalleryState{}, err
	}

	var savedItems []resource.GalleryItem
	var nextRev int64
	writer, err := s.writeContext(ctx)
	if err != nil {
		return resource.GalleryState{}, err
	}
	err = db.Transaction(writer, func(tx context.Context) error {
		q, err := s.writeScope(tx, resource.Update)
		if err != nil {
			return err
		}
		if err := s.checkMutationConnection(tx, q); err != nil {
			return err
		}
		parent, err := s.findOn(tx, s.trashScope(q, false), parentID, true, true)
		if err != nil {
			return err
		}
		if err := s.authorize(tx, resource.Update, &parent); err != nil {
			return err
		}
		curRev, _ := s.version(parent)
		if curRev != expectedRev {
			return errGalleryConflict
		}
		savedItems, err = g.target.saveGalleryItemsTx(tx, parentID, g.bind, input, verified)
		if err != nil {
			return err
		}
		nextRev = curRev + 1
		pkVal := reflect.ValueOf(parent).FieldByIndex(s.key.index).Interface()
		affected, err := model.Query[T]().On(db.From(tx)).
			WhereEq(s.key.field.Column, pkVal).
			WhereEq(s.revision.field.Column, curRev).
			Update(tx, db.Values{s.revision.field.Column: nextRev})
		if err != nil {
			return err
		}
		if affected != 1 {
			return errGalleryConflict
		}
		return nil
	})
	if errors.Is(err, errGalleryConflict) {
		return resource.GalleryState{}, &resource.ConflictError{}
	}
	if err != nil {
		return resource.GalleryState{}, err
	}

	canCreate, canDelete := g.target.galleryPermissions(ctx)
	return resource.GalleryState{
		Field:      fieldKey,
		Revision:   strconv.FormatInt(nextRev, 10),
		Items:      savedItems,
		Upload:     g.target.galleryUploadInfo(g.bind),
		MinItems:   g.cfg.MinItems,
		MaxItems:   g.cfg.MaxItems,
		AllowCover: g.cfg.AllowCover,
		CanUpload:  canCreate,
		CanSave:    true,
		CanDelete:  canDelete,
	}, nil
}

func verifyGalleryReceipts(
	ctx context.Context, resourceKey, parentID, fieldKey string, items []resource.GalleryItemInput,
) (map[int]galleryreceipt.Payload, error) {
	now := time.Now()
	verified := make(map[int]galleryreceipt.Payload)
	seenReceipts := make(map[string]bool)
	for i, item := range items {
		hasID := item.ID != ""
		hasReceipt := item.UploadReceipt != ""
		if hasID == hasReceipt {
			return nil, resource.ErrInvalidQuery
		}
		if hasReceipt {
			if seenReceipts[item.UploadReceipt] {
				return nil, resource.ErrInvalidQuery
			}
			seenReceipts[item.UploadReceipt] = true
			payload, err := galleryreceipt.Verify(ctx, item.UploadReceipt, resourceKey, parentID, fieldKey, now)
			if err != nil {
				return nil, resource.ErrForbidden
			}
			verified[i] = payload
		}
	}
	return verified, nil
}

// A hidden attachment may already be the cover or occupy a sort position.
// Never replace an ordered collection from a partial view of its rows.
func (s *store[T]) checkGallerySet(ctx context.Context, parentID string, b *galleryTargetBinding, visible int) error {
	pid, err := s.parseGalleryParentID(b.parentRelation, parentID)
	if err != nil {
		return err
	}
	all := s.trashScope(model.Query[T]().On(db.From(ctx)), false).WhereEq(b.parentRelation.field.Column, pid)
	count, err := all.Count(ctx)
	if err != nil {
		return err
	}
	if count != visible {
		return resource.ErrForbidden
	}
	return nil
}

func (s *store[T]) lockedGallerySet(
	ctx context.Context, parentID string, b *galleryTargetBinding, input resource.GallerySaveInput,
) (map[string]T, string, error) {
	q, disk, err := s.galleryQuery(ctx, parentID, b)
	if err != nil {
		return nil, "", err
	}
	existingRows, err := q.OrderBy(b.sort.field.Column).OrderBy(s.key.field.Column).LockForUpdate().Get(ctx)
	if err != nil {
		return nil, "", err
	}
	byID := make(map[string]T, len(existingRows))
	for _, row := range existingRows {
		id, err := s.id(reflect.ValueOf(row))
		if err != nil {
			return nil, "", err
		}
		byID[id] = row
	}
	if err := s.checkGallerySet(ctx, parentID, b, len(byID)); err != nil {
		return nil, "", err
	}
	if err := s.matchGalleryRevisions(byID, input); err != nil {
		return nil, "", err
	}

	return byID, disk, nil
}

func (s *store[T]) saveGalleryItemsTx(
	ctx context.Context, parentID string, b *galleryTargetBinding,
	input resource.GallerySaveInput, verified map[int]galleryreceipt.Payload,
) ([]resource.GalleryItem, error) {
	byID, disk, err := s.lockedGallerySet(ctx, parentID, b, input)
	if err != nil {
		return nil, err
	}

	// Delete explicitly removed attachment rows (never delete physical bytes from disk).
	for _, rem := range input.Removed {
		if err := s.Authorize(ctx, resource.Delete); err != nil {
			return nil, err
		}
		if err := s.Delete(ctx, rem.ID, rem.Revision); err != nil {
			return nil, err
		}
	}

	if len(input.Removed) > 0 {
		// The attachment's delete callback and AfterWrite run inside this
		// transaction. They may have changed membership or a sibling revision.
		input.Removed = nil
		byID, disk, err = s.lockedGallerySet(ctx, parentID, b, input)
		if err != nil {
			return nil, err
		}
	}
	if err := s.reserveGalleryPositions(ctx, b, byID, input.Items); err != nil {
		return nil, err
	}

	// Create staged rows and write final 1-based positions + cover flag + bumped revisions.
	pidVal, err := s.parseGalleryParentID(b.parentRelation, parentID)
	if err != nil {
		return nil, err
	}
	finalRows := make([]T, 0, len(input.Items))
	for i, item := range input.Items {
		wantPos := int64(i + 1)
		wantCover := b.cover != nil && input.CoverIndex != nil && *input.CoverIndex == i
		if payload, staged := verified[i]; staged {
			created, err := s.createGalleryRowTx(ctx, b, disk, pidVal, payload, item.Label, wantPos, wantCover)
			if err != nil {
				return nil, err
			}
			finalRows = append(finalRows, created)
			continue
		}
		updated, err := s.updateGalleryRowTx(ctx, b, byID[item.ID], wantPos, wantCover)
		if err != nil {
			return nil, err
		}
		finalRows = append(finalRows, updated)
	}
	return s.projectGalleryItems(ctx, finalRows, b, disk)
}

// Move each retained row out of the final range before reordering. Existing
// positions can be sparse, including values immediately above the final range.
func (s *store[T]) reserveGalleryPositions(
	ctx context.Context, b *galleryTargetBinding, byID map[string]T, items []resource.GalleryItemInput,
) error {
	used := make(map[int64]bool, len(byID))
	for _, row := range byID {
		used[reflect.ValueOf(row).FieldByIndex(b.sort.index).Int()] = true
	}
	position := int64(len(items))
	for _, item := range items {
		if item.ID == "" {
			continue
		}
		position++
		for used[position] {
			position++
		}
		row := reflect.ValueOf(byID[item.ID])
		pk := row.FieldByIndex(s.key.index).Interface()
		affected, err := model.Query[T]().On(db.From(ctx)).WhereEq(s.key.field.Column, pk).
			Update(ctx, db.Values{b.sort.field.Column: position})
		if err != nil {
			return err
		}
		if affected != 1 {
			return errGalleryConflict
		}
	}
	return nil
}

func (s *store[T]) matchGalleryRevisions(byID map[string]T, input resource.GallerySaveInput) error {
	accounted := make(map[string]bool, len(byID))
	check := func(id, rev string) error {
		row, ok := byID[id]
		if !ok || accounted[id] {
			return errGalleryConflict
		}
		curRev, _ := s.version(row)
		if strconv.FormatInt(curRev, 10) != rev {
			return errGalleryConflict
		}
		accounted[id] = true
		return nil
	}
	for _, item := range input.Items {
		if item.ID != "" {
			if err := check(item.ID, item.Revision); err != nil {
				return err
			}
		}
	}
	for _, rem := range input.Removed {
		if err := check(rem.ID, rem.Revision); err != nil {
			return err
		}
	}
	if len(accounted) != len(byID) {
		return errGalleryConflict
	}
	return nil
}

func (s *store[T]) createGalleryRowTx(
	ctx context.Context, b *galleryTargetBinding, disk string, pidVal any,
	payload galleryreceipt.Payload, overrideLabel string, pos int64, cover bool,
) (T, error) {
	var zero T
	if payload.Disk != disk || !resourcefiles.ValidObjectKey(b.file.field.Upload, payload.ObjectKey) {
		return zero, resource.ErrForbidden
	}
	if err := s.Authorize(ctx, resource.Create); err != nil {
		return zero, err
	}
	var row T
	rv := reflect.ValueOf(&row).Elem()
	setScalarField(rv.FieldByIndex(b.parentRelation.index), pidVal)
	setScalarField(rv.FieldByIndex(b.file.index), payload.ObjectKey)
	setScalarField(rv.FieldByIndex(b.sort.index), pos)
	setScalarField(rv.FieldByIndex(s.revision.index), int64(1))
	if b.cover != nil {
		rv.FieldByIndex(b.cover.index).SetBool(cover)
	}
	if b.filename != nil {
		label := payload.Label
		if trimmed := strings.TrimSpace(overrideLabel); trimmed != "" && len(trimmed) <= 120 {
			label = trimmed
		}
		setScalarField(rv.FieldByIndex(b.filename.index), label)
	}
	if err := s.authorize(ctx, resource.Create, &row); err != nil {
		return zero, err
	}
	if err := model.Create(ctx, &row); err != nil {
		return zero, err
	}
	return row, nil
}

func (s *store[T]) updateGalleryRowTx(
	ctx context.Context, b *galleryTargetBinding, row T, pos int64, cover bool,
) (T, error) {
	rv := reflect.ValueOf(&row).Elem()
	oldPos := rv.FieldByIndex(b.sort.index).Int()
	oldCover := b.cover != nil && rv.FieldByIndex(b.cover.index).Bool()
	curRev, _ := s.version(row)
	nextRev := curRev
	if oldPos != pos || oldCover != cover {
		nextRev++
	}
	updates := db.Values{
		b.sort.field.Column:     pos,
		s.revision.field.Column: nextRev,
	}
	if b.cover != nil {
		updates[b.cover.field.Column] = cover
	}
	pkVal := rv.FieldByIndex(s.key.index).Interface()
	if _, err := model.Query[T]().On(db.From(ctx)).WhereEq(s.key.field.Column, pkVal).Update(ctx, updates); err != nil {
		return row, err
	}
	setScalarField(rv.FieldByIndex(b.sort.index), pos)
	setScalarField(rv.FieldByIndex(s.revision.index), nextRev)
	if b.cover != nil {
		rv.FieldByIndex(b.cover.index).SetBool(cover)
	}
	return row, nil
}

func setScalarField(dst reflect.Value, val any) {
	if dst.Kind() == reflect.Pointer {
		ptr := reflect.New(dst.Type().Elem())
		setScalarField(ptr.Elem(), val)
		dst.Set(ptr)
		return
	}
	switch v := val.(type) {
	case int64:
		dst.SetInt(v)
	case int:
		dst.SetInt(int64(v))
	case string:
		dst.SetString(v)
	case bool:
		dst.SetBool(v)
	default:
		dst.Set(reflect.ValueOf(val).Convert(dst.Type()))
	}
}

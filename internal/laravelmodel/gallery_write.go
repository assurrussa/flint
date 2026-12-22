package laravelmodel

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/galleryreceipt"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/resourcefiles"
	"github.com/assurrussa/flint/resource"
)

// GalleryTUS projects the bound attachment's rules onto the parent gallery.
// The transport always receives the parent record and virtual field as its target.
func (s *store[T]) GalleryTUS(field string) *resource.Upload {
	g, err := s.gallery(field)
	if err != nil || !g.field.Update || g.bind.file.field.Upload.Mode != resource.TUS {
		return nil
	}
	u := *g.bind.file.field.Upload
	u.MediaTypes = slices.Clone(u.MediaTypes)
	return &u
}

// A tracked original must be claimed on the application writer in the same
// transaction as its attachment. A separate pool cannot participate in it.
func (s *store[T]) galleryUploadAvailable(ctx context.Context, b *galleryTargetBinding) bool {
	_, tracked := b.file.field.Upload.Resumable.(resource.UploadReplacementTracking)
	conn := s.options.Connection
	return !tracked || conn == nil || conn.Pool() == db.From(writeAuthorityContext(ctx)).Pool()
}

// Recheck the same visibility as LoadGallery before accepting bytes or
// resolving a receipt. Use the writers without locking rows for the transfer.
// SaveGallery locks and checks membership again in the write transaction.
func (s *store[T]) galleryForUpload(
	ctx context.Context, parentID, field string, mode resource.UploadMode,
) (*boundGallery, error) {
	if !accesscheck.AllowsMutation(ctx) {
		return nil, resource.ErrForbidden
	}
	g, err := s.gallery(field)
	if err != nil || g.bind.file.field.Upload.Mode != mode {
		return nil, resource.ErrNotFound
	}
	if !g.field.Update || !s.galleryUploadAvailable(ctx, g.bind) {
		return nil, resource.ErrForbidden
	}
	ctx = panelstore.OperationWriter(ctx)
	parent, err := s.galleryParent(ctx, parentID)
	if err != nil {
		return nil, err
	}
	if err := s.authorize(ctx, resource.Update, &parent); err != nil {
		return nil, err
	}
	fp, err := s.effectiveFieldPolicy(ctx, &parent)
	if err != nil {
		return nil, err
	}
	if !fp.canUpdate(g.field) {
		return nil, resource.ErrForbidden
	}
	if err := g.target.Authorize(ctx, resource.Create); err != nil {
		return nil, err
	}
	_, complete, err := g.target.loadGalleryItems(ctx, parentID, g.bind)
	if err != nil {
		return nil, err
	}
	if !complete {
		return nil, resource.ErrForbidden
	}
	return g, nil
}

func (s *store[T]) AuthorizeGalleryTUS(ctx context.Context, parentID, field string) error {
	_, err := s.galleryForUpload(ctx, parentID, field, resource.TUS)
	return err
}

// StageGalleryFile validates and stores a single multipart upload on the attachment resource's
// private disk and returns a signed receipt without mutating the database yet.
func (s *store[T]) StageGalleryFile(
	ctx context.Context, parentID, fieldKey string, upload *web.Upload,
) (resource.StagedGalleryUpload, error) {
	g, err := s.galleryForUpload(ctx, parentID, fieldKey, resource.Multipart)
	if err != nil {
		return resource.StagedGalleryUpload{}, err
	}
	return g.target.stageGalleryFile(ctx, s.descriptor.Key, parentID, fieldKey, g.bind, upload)
}

// StageGalleryTUS resolves a finalized TUS receipt into a signed gallery staging receipt.
func (s *store[T]) StageGalleryTUS(
	ctx context.Context, parentID, fieldKey, receipt string,
) (resource.StagedGalleryUpload, error) {
	g, err := s.galleryForUpload(ctx, parentID, fieldKey, resource.TUS)
	if err != nil {
		return resource.StagedGalleryUpload{}, err
	}
	return g.target.stageGalleryTUS(ctx, s.descriptor.Key, parentID, fieldKey, g.bind, receipt)
}

func (s *store[T]) stageGalleryFile(
	ctx context.Context, resourceKey, parentID, fieldKey string, b *galleryTargetBinding, upload *web.Upload,
) (resource.StagedGalleryUpload, error) {
	if upload == nil {
		return resource.StagedGalleryUpload{}, &resource.ValidationError{
			Fields: map[string]string{fieldKey: "Select a file to upload."},
		}
	}
	if err := resourcefiles.Validate(upload, b.file.field.Upload); err != nil {
		return resource.StagedGalleryUpload{}, &resource.ValidationError{
			Fields: map[string]string{fieldKey: err.Error()},
		}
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
	u := b.file.field.Upload
	if receipt == "" || u == nil || u.Mode != resource.TUS || u.Resumable == nil {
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
	if resolved.Size <= 0 || resolved.Size > u.MaxBytes || !slices.Contains(u.MediaTypes, resolved.MediaType) ||
		!resourcefiles.ValidObjectKey(u, resolved.Key) {
		return resource.StagedGalleryUpload{}, resource.ErrForbidden
	}
	label := sanitizeGalleryLabel("", resolved.Key)
	mimeType := resolved.MediaType
	if mimeType == "" {
		mimeType = resource.RichTextMediaMIME(resolved.Key)
	}
	token, err := galleryreceipt.Sign(ctx, galleryreceipt.Payload{
		Resource:   resourceKey,
		ParentID:   parentID,
		Field:      fieldKey,
		Disk:       disk,
		ObjectKey:  resolved.Key,
		TUSReceipt: receipt,
		Process:    resolved.Process,
		Label:      label,
		MIME:       mimeType,
		Size:       resolved.Size,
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

	savedItems, nextRev, err := s.saveGalleryTx(ctx, g, parentID, expectedRev, input, verified)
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
		Items:      savedItems.public(),
		Upload:     g.target.galleryUploadInfo(g.bind),
		MinItems:   g.cfg.MinItems,
		MaxItems:   g.cfg.MaxItems,
		AllowCover: g.cfg.AllowCover,
		CanUpload:  canCreate && s.galleryUploadAvailable(ctx, g.bind),
		CanSave:    true,
		CanDelete:  canDelete,
	}, nil
}

func (s *store[T]) saveGalleryTx(
	ctx context.Context, g *boundGallery, parentID string, expectedRev int64,
	input resource.GallerySaveInput, verified map[int]galleryreceipt.Payload,
) (galleryItems, int64, error) {
	writer, err := s.writeContext(ctx)
	if err != nil {
		return nil, 0, err
	}
	var savedItems galleryItems
	var nextRev int64
	err = db.Transaction(writer, func(tx context.Context) error {
		parent, err := s.lockGalleryParent(tx, parentID, expectedRev)
		if err != nil {
			return err
		}
		fp, err := s.effectiveFieldPolicy(tx, &parent)
		if err != nil {
			return err
		}
		if !fp.canUpdate(g.field) {
			return resource.ErrForbidden
		}
		before, err := s.updateHistory(tx, parent, s.actionPlan(tx, "gallery", false))
		if err != nil {
			return err
		}
		savedItems, err = g.target.saveGalleryItemsTx(tx, parentID, g.bind, input, verified)
		if err != nil {
			return err
		}
		nextRev, err = s.bumpGalleryRevision(tx, parent, expectedRev)
		if err != nil {
			return err
		}
		record, err := s.after(tx, resource.Update, parent, writePlan[T]{}, before)
		if err != nil {
			return err
		}
		if record.Revision != strconv.FormatInt(nextRev, 10) {
			return errGalleryConflict
		}
		return g.checkSavedItems(tx, parentID, savedItems)
	})
	return savedItems, nextRev, err
}

func (s *store[T]) lockGalleryParent(ctx context.Context, parentID string, expectedRev int64) (T, error) {
	var zero T
	q, err := s.writeScope(ctx, resource.Update)
	if err != nil {
		return zero, err
	}
	if err := s.checkMutationConnection(ctx, q); err != nil {
		return zero, err
	}
	parent, err := s.findOn(ctx, s.trashScope(q, false), parentID, true, true)
	if err != nil {
		return zero, err
	}
	if err := s.authorize(ctx, resource.Update, &parent); err != nil {
		return zero, err
	}
	if rev, _ := s.version(parent); rev != expectedRev || rev == math.MaxInt64 {
		return zero, errGalleryConflict
	}
	return parent, nil
}

func (s *store[T]) bumpGalleryRevision(ctx context.Context, parent T, current int64) (int64, error) {
	next := current + 1
	pk := reflect.ValueOf(parent).FieldByIndex(s.key.index).Interface()
	affected, err := model.Query[T]().On(db.From(ctx)).
		WhereEq(s.key.field.Column, pk).
		WhereEq(s.revision.field.Column, current).
		Update(ctx, db.Values{s.revision.field.Column: next})
	if err != nil {
		return 0, err
	}
	if affected != 1 {
		return 0, errGalleryConflict
	}
	return next, nil
}

// A hook may have touched an earlier sibling or changed membership.
// Only commit the complete, authorized set and its actual final revisions.
func (g *boundGallery) checkSavedItems(ctx context.Context, parentID string, saved galleryItems) error {
	current, complete, err := g.target.loadGalleryItems(ctx, parentID, g.bind)
	if err != nil {
		return err
	}
	if !complete || !slices.Equal(current, saved) {
		return errGalleryConflict
	}
	return nil
}

func verifyGalleryReceipts(
	ctx context.Context, resourceKey, parentID, fieldKey string, items []resource.GalleryItemInput,
) (map[int]galleryreceipt.Payload, error) {
	now := time.Now()
	verified := make(map[int]galleryreceipt.Payload)
	// Repeated status polls may issue different signatures for the same file.
	type object struct{ disk, key string }
	seen := make(map[object]bool)
	for i, item := range items {
		hasID := item.ID != ""
		hasReceipt := item.UploadReceipt != ""
		if hasID == hasReceipt {
			return nil, resource.ErrInvalidQuery
		}
		if hasReceipt {
			payload, err := galleryreceipt.Verify(ctx, item.UploadReceipt, resourceKey, parentID, fieldKey, now)
			if err != nil {
				return nil, resource.ErrForbidden
			}
			id := object{payload.Disk, payload.ObjectKey}
			if seen[id] {
				return nil, resource.ErrInvalidQuery
			}
			seen[id] = true
			verified[i] = payload
		}
	}
	return verified, nil
}

// A hidden attachment may already be the cover or occupy a sort position.
// Never replace an ordered collection from a partial view of its rows.
func (s *store[T]) gallerySetComplete(ctx context.Context, parentID string, b *galleryTargetBinding, visible int) (bool, error) {
	pid, err := s.parseGalleryParentID(b.parentRelation, parentID)
	if err != nil {
		return false, err
	}
	conn := db.From(ctx)
	if s.options.Connection != nil {
		conn = s.options.Connection.Within(ctx)
	}
	all := s.trashScope(model.Query[T]().On(conn), false).WhereEq(b.parentRelation.field.Column, pid)
	count, err := all.Count(ctx)
	return count == visible, err
}

// Reuse the same row policy and private object key checks as the preview.
// Guessing a hidden attachment's ID and revision must not enable its removal.
func (s *store[T]) visibleGalleryID(ctx context.Context, row T, b *galleryTargetBinding, disk string) (string, error) {
	item, err := s.detailAttachment(ctx, row, b.file, disk)
	if errors.Is(err, resource.ErrNotFound) {
		return "", resource.ErrForbidden
	}
	return item.ID, err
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
		id, err := s.visibleGalleryID(ctx, row, b, disk)
		if err != nil {
			return nil, "", err
		}
		byID[id] = row
	}
	complete, err := s.gallerySetComplete(ctx, parentID, b, len(byID))
	if err != nil {
		return nil, "", err
	}
	if !complete {
		return nil, "", resource.ErrForbidden
	}
	if err := s.matchGalleryRevisions(byID, input); err != nil {
		return nil, "", err
	}

	return byID, disk, nil
}

// An earlier delete hook can change the next row without bumping its revision.
func (s *store[T]) recheckGalleryRemoval(
	ctx context.Context, parentID string, b *galleryTargetBinding, disk, id string, original T,
) error {
	q, _, err := s.galleryQuery(ctx, parentID, b)
	if err != nil {
		return err
	}
	row, err := s.findOn(ctx, q, id, true, false)
	if errors.Is(err, resource.ErrNotFound) {
		return errGalleryConflict
	}
	if err != nil {
		return err
	}
	if err := s.checkGalleryRow(b, original, row); err != nil {
		return err
	}
	_, err = s.visibleGalleryID(ctx, row, b, disk)
	return err
}

// Remove only the requested attachment rows, keeping the physical bytes on disk.
func (s *store[T]) removeGalleryItemsTx(
	ctx context.Context, parentID string, b *galleryTargetBinding, disk string,
	removed []resource.RevisionedID, original map[string]T,
) error {
	for i, rem := range removed {
		if i > 0 {
			if err := s.recheckGalleryRemoval(ctx, parentID, b, disk, rem.ID, original[rem.ID]); err != nil {
				return err
			}
		}
		if err := s.Authorize(ctx, resource.Delete); err != nil {
			return err
		}
		if err := s.Delete(ctx, rem.ID, rem.Revision); err != nil {
			return err
		}
	}
	return nil
}

func (s *store[T]) saveGalleryItemsTx(
	ctx context.Context, parentID string, b *galleryTargetBinding,
	input resource.GallerySaveInput, verified map[int]galleryreceipt.Payload,
) (galleryItems, error) {
	byID, disk, err := s.lockedGallerySet(ctx, parentID, b, input)
	if err != nil {
		return nil, err
	}
	if len(input.Removed) > 0 {
		if err := s.removeGalleryItemsTx(ctx, parentID, b, disk, input.Removed, byID); err != nil {
			return nil, err
		}
		// The attachment's delete callback and AfterWrite run inside this
		// transaction. They may have changed membership or a sibling revision.
		input.Removed = nil
		original := byID
		byID, disk, err = s.lockedGallerySet(ctx, parentID, b, input)
		if err != nil {
			return nil, err
		}
		for id, row := range byID {
			if err := s.checkGalleryRow(b, original[id], row); err != nil {
				return nil, err
			}
		}
	}
	positions, err := s.reserveGalleryPositions(ctx, b, byID, input.Items)
	if err != nil {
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
		updated, err := s.updateGalleryRowTx(ctx, b, byID[item.ID], positions[i], wantPos, wantCover)
		if err != nil {
			return nil, err
		}
		finalRows = append(finalRows, updated)
	}
	items, err := s.projectGalleryItems(ctx, finalRows, b, disk)
	if err == nil && len(items) != len(input.Items) {
		return nil, resource.ErrForbidden
	}
	return items, err
}

// Move each changing position out of the final range before reordering. Existing
// positions can be sparse, including values immediately above the final range.
func (s *store[T]) reserveGalleryPositions(
	ctx context.Context, b *galleryTargetBinding, byID map[string]T, items []resource.GalleryItemInput,
) ([]int64, error) {
	positions := make([]int64, len(items))
	used := make(map[int64]bool, len(byID))
	for _, row := range byID {
		used[reflect.ValueOf(row).FieldByIndex(b.sort.index).Int()] = true
	}
	position := int64(len(items))
	for i, item := range items {
		if item.ID == "" {
			continue
		}
		row := reflect.ValueOf(byID[item.ID])
		positions[i] = row.FieldByIndex(b.sort.index).Int()
		if positions[i] == int64(i+1) {
			continue
		}
		position++
		for used[position] {
			position++
		}
		pk := row.FieldByIndex(s.key.index).Interface()
		affected, err := model.Query[T]().On(db.From(ctx)).WhereEq(s.key.field.Column, pk).
			Update(ctx, db.Values{b.sort.field.Column: position})
		if err != nil {
			return nil, err
		}
		if affected != 1 {
			return nil, errGalleryConflict
		}
		positions[i] = position
	}
	return positions, nil
}

// Earlier writes and their hooks can change a locked sibling in this same
// transaction. Check the reserved position but keep the original for history.
func (s *store[T]) checkGalleryReservation(ctx context.Context, b *galleryTargetBinding, row T, position int64) error {
	original := reflect.ValueOf(row)
	q := s.trashScope(model.Query[T]().On(db.From(ctx)), false).
		WhereEq(s.key.field.Column, original.FieldByIndex(s.key.index).Interface()).
		WhereEq(b.sort.field.Column, position)
	for _, field := range []*binding{&b.parentRelation, &s.revision, &b.file, b.cover} {
		if field != nil {
			q = q.WhereEq(field.field.Column, field.snapshotValue(original))
		}
	}
	ok, err := q.Exists(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return errGalleryConflict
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
	u := b.file.field.Upload
	if payload.Disk != disk || !resourcefiles.ValidObjectKey(u, payload.ObjectKey) ||
		(u.Mode == resource.TUS) != (payload.TUSReceipt != "") || !s.galleryUploadAvailable(ctx, b) ||
		payload.Size <= 0 || payload.Size > u.MaxBytes || !slices.Contains(resourcefiles.MultipartMediaTypes(u), payload.MIME) {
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
		if trimmed := strings.TrimSpace(overrideLabel); trimmed != "" && len(trimmed) <= galleryLabelMaxBytes {
			label = trimmed
		}
		setScalarField(rv.FieldByIndex(b.filename.index), label)
	}
	if err := s.authorize(ctx, resource.Create, &row); err != nil {
		return zero, err
	}
	values := db.Values{
		b.parentRelation.field.Column: rv.FieldByIndex(b.parentRelation.index).Interface(),
		b.file.field.Column:           rv.FieldByIndex(b.file.index).Interface(),
		b.sort.field.Column:           rv.FieldByIndex(b.sort.index).Interface(),
	}
	if b.filename != nil {
		values[b.filename.field.Column] = rv.FieldByIndex(b.filename.index).Interface()
	}
	if b.cover != nil {
		values[b.cover.field.Column] = cover
	}
	plan := s.galleryPlan(ctx, b, row, &row)
	mutation := resource.Mutation{StoredFiles: map[string]string{b.file.field.Key: payload.ObjectKey}}
	if payload.TUSReceipt != "" {
		mutation.ProcessFiles = map[string]bool{b.file.field.Key: payload.Process}
		if tracker, ok := u.Resumable.(resource.UploadReplacementTracking); ok {
			// The upload belongs to the parent gallery, not the new attachment.
			// Rollback restores the pending receipt if a later hook fails.
			plan.beforeWrite = func() error {
				target := resource.UploadTarget{Resource: payload.Resource, RecordID: payload.ParentID, Field: payload.Field}
				return tracker.ClaimReplacement(ctx, target, payload.TUSReceipt, payload.ObjectKey)
			}
		}
	}
	_, err := s.createInTransaction(ctx, row, values, mutation, plan)
	return row, err
}

func (s *store[T]) checkGalleryRow(b *galleryTargetBinding, want, stored T) error {
	expected, actual := reflect.ValueOf(want), reflect.ValueOf(stored)
	for _, field := range []*binding{&b.parentRelation, &b.file, &b.sort, b.cover, &s.revision} {
		if field != nil && field.snapshotValue(expected) != field.snapshotValue(actual) {
			return errGalleryConflict
		}
	}
	return nil
}

// Keep the gallery's authoritative fields intact across the ordinary resource
// writer and AfterWrite. Hooks may set other fields such as a display label.
func (s *store[T]) galleryPlan(ctx context.Context, b *galleryTargetBinding, want T, result *T) writePlan[T] {
	plan := s.actionPlan(ctx, "gallery", false)
	plan.onWritten = func(stored T) { *result = stored }
	plan.checkScope = func(_ context.Context, stored *T) error {
		return s.checkGalleryRow(b, want, *stored)
	}
	return plan
}

func (s *store[T]) updateGalleryRowTx(
	ctx context.Context, b *galleryTargetBinding, row T, reserved, pos int64, cover bool,
) (T, error) {
	want := row
	rv := reflect.ValueOf(&want).Elem()
	oldPos := rv.FieldByIndex(b.sort.index).Int()
	oldCover := b.cover != nil && rv.FieldByIndex(b.cover.index).Bool()
	if oldPos == pos && oldCover == cover {
		return row, nil
	}
	if err := s.authorize(ctx, resource.Update, &row); err != nil {
		return row, err
	}
	curRev, _ := s.version(row)
	if curRev == math.MaxInt64 {
		return row, errGalleryConflict
	}
	setScalarField(rv.FieldByIndex(b.sort.index), pos)
	setScalarField(rv.FieldByIndex(s.revision.index), curRev+1)
	updates := db.Values{b.sort.field.Column: rv.FieldByIndex(b.sort.index).Interface()}
	if b.cover != nil {
		rv.FieldByIndex(b.cover.index).SetBool(cover)
		updates[b.cover.field.Column] = cover
	}
	if err := s.validateModel(ctx, resource.Update, want); err != nil {
		return row, err
	}
	plan := s.galleryPlan(ctx, b, want, &row)
	plan.beforeWrite = func() error { return s.checkGalleryReservation(ctx, b, row, reserved) }
	before, err := s.updateHistory(ctx, row, plan)
	if err != nil {
		return row, err
	}
	if err := s.writeUpdate(ctx, &row, updates, curRev+1, plan); err != nil {
		return row, err
	}
	_, err = s.after(ctx, resource.Update, row, plan, before)
	return row, err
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

package laravelmodel

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/galleryreceipt"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/resource"
)

const maxGalleryItems = 100

var errGalleryConflict = errors.New("gallery state changed")

type galleryTargetBinding struct {
	parentRelation binding
	file           binding
	filename       *binding
	sort           binding
	cover          *binding
	cfg            resource.GalleryUpload
}

// A hook may replace the private file without changing its label or MIME.
// Keep its key in transaction comparisons and out of the public gallery.
type galleryItem struct {
	item resource.GalleryItem
	key  string
}

type galleryItems []galleryItem

func (items galleryItems) public() []resource.GalleryItem {
	result := make([]resource.GalleryItem, len(items))
	for i, entry := range items {
		result[i] = entry.item
	}
	return result
}

type galleryTarget interface {
	Compiled
	validateGalleryTarget(parentType reflect.Type, cfg resource.GalleryUpload) (*galleryTargetBinding, error)
	galleryUploadInfo(b *galleryTargetBinding) *resource.GalleryUploadConfig
	galleryPermissions(ctx context.Context) (canCreate, canDelete bool)
	loadGalleryItems(ctx context.Context, parentID string, b *galleryTargetBinding) (galleryItems, bool, error)
	stageGalleryFile(
		ctx context.Context, resourceKey, parentID, fieldKey string, b *galleryTargetBinding, upload *web.Upload,
	) (resource.StagedGalleryUpload, error)
	stageGalleryTUS(
		ctx context.Context, resourceKey, parentID, fieldKey string, b *galleryTargetBinding, receipt string,
	) (resource.StagedGalleryUpload, error)
	saveGalleryItemsTx(
		ctx context.Context, parentID string, b *galleryTargetBinding,
		input resource.GallerySaveInput, verified map[int]galleryreceipt.Payload,
	) (galleryItems, error)
	galleryItemFile(ctx context.Context, parentID string, b *galleryTargetBinding, itemID string) (DetailAttachment, error)
	galleryConnection() *db.DB
}

type boundGallery struct {
	field  resource.Field
	cfg    resource.GalleryUpload
	target galleryTarget
	bind   *galleryTargetBinding
}

type galleryBinder interface {
	bindGalleries(resources map[string]Compiled) error
}

// BindGalleries resolves every declared fields.Gallery binding against the compiled resource catalogue.
func BindGalleries(resources map[string]Compiled) error {
	type fileRef struct{ resource, field string }
	allowed := make(map[fileRef]bool)
	for _, compiled := range resources {
		if binder, ok := compiled.(galleryBinder); ok {
			if err := binder.bindGalleries(resources); err != nil {
				return err
			}
			for _, f := range compiled.Definition().Fields {
				if g := f.Gallery; g != nil {
					allowed[fileRef{g.Resource, g.FileField}] = true
				}
			}
		}
	}
	// Only the full catalogue can distinguish gallery targets from ordinary uploads.
	for key, compiled := range resources {
		if target, ok := compiled.(galleryTarget); ok && target.galleryConnection() != nil {
			for _, f := range compiled.Definition().Fields {
				if f.Upload != nil && !allowed[fileRef{key, f.Key}] {
					return fmt.Errorf("resource %q field %q: resource connection does not support file fields outside a gallery", key, f.Key)
				}
			}
		}
	}
	return nil
}

func extractGalleryFields(declared []resource.Field, versioned bool) ([]resource.Field, map[string]*boundGallery, []int, error) {
	regular := make([]resource.Field, 0, len(declared))
	galleries := make(map[string]*boundGallery)
	var positions []int
	seen := make(map[string]bool, len(declared))
	for i, f := range declared {
		if f.Gallery == nil && f.Kind != resource.Gallery {
			regular = append(regular, f)
			continue
		}
		if f.Gallery == nil || f.Kind != resource.Gallery {
			return nil, nil, nil, fmt.Errorf("field %q: use fields.Gallery to declare a gallery field", f.Key)
		}
		if !versioned {
			return nil, nil, nil, fmt.Errorf("field %q: gallery requires a versioned parent resource (RevisionColumn)", f.Key)
		}
		if !publicKey.MatchString(f.Key) || strings.TrimSpace(f.Label) == "" || seen[f.Key] {
			return nil, nil, nil, fmt.Errorf("field %q: invalid or duplicate gallery field", f.Key)
		}
		if f.Create || f.Filter || f.Sortable || f.Upload != nil || f.Tree != nil {
			return nil, nil, nil, fmt.Errorf("field %q: gallery cannot be create-time, filterable, sortable, upload, or tree", f.Key)
		}
		cfg := *f.Gallery
		cfg.SortColumn = cmp.Or(strings.TrimSpace(cfg.SortColumn), "sort_order")
		if cfg.MaxItems == 0 {
			cfg.MaxItems = 20
		}
		if strings.TrimSpace(cfg.Resource) == "" || strings.TrimSpace(cfg.ParentField) == "" || strings.TrimSpace(cfg.FileField) == "" {
			return nil, nil, nil, fmt.Errorf("field %q: gallery requires Resource, ParentField, and FileField", f.Key)
		}
		if cfg.MinItems < 0 || cfg.MaxItems < 1 || cfg.MaxItems > maxGalleryItems || cfg.MinItems > cfg.MaxItems {
			return nil, nil, nil, fmt.Errorf(
				"field %q: gallery item bounds must satisfy 0 <= MinItems <= MaxItems <= %d",
				f.Key, maxGalleryItems,
			)
		}
		cfg.AllowCover = strings.TrimSpace(cfg.CoverColumn) != ""
		f.Gallery = &cfg
		f.Labels = maps.Clone(f.Labels)
		f.HideOnIndex = true
		f.Column = ""
		seen[f.Key] = true
		galleries[f.Key] = &boundGallery{field: f, cfg: cfg}
		positions = append(positions, i)
	}
	return regular, galleries, positions, nil
}

func (s *store[T]) galleryConnection() *db.DB { return s.options.Connection }

func (s *store[T]) bindGalleries(resources map[string]Compiled) error {
	for _, g := range s.galleries {
		raw, ok := resources[g.cfg.Resource]
		if !ok {
			return fmt.Errorf(
				"resource %q field %q: unknown gallery attachment resource %q",
				s.descriptor.Key, g.field.Key, g.cfg.Resource,
			)
		}
		if raw.Definition().Key == s.descriptor.Key {
			return fmt.Errorf("resource %q field %q: gallery cannot reference itself", s.descriptor.Key, g.field.Key)
		}
		target, ok := raw.(galleryTarget)
		if !ok {
			return fmt.Errorf(
				"resource %q field %q: gallery target %q is not a Laravel model resource",
				s.descriptor.Key, g.field.Key, g.cfg.Resource,
			)
		}
		parent, child := s.galleryConnection(), target.galleryConnection()
		if (parent == nil) != (child == nil) || (parent != nil && parent.Pool() != child.Pool()) {
			return fmt.Errorf(
				"resource %q field %q: gallery and attachment %q must use the same database pool",
				s.descriptor.Key, g.field.Key, g.cfg.Resource,
			)
		}
		bind, err := target.validateGalleryTarget(reflect.TypeFor[T](), g.cfg)
		if err != nil {
			return fmt.Errorf("resource %q field %q: %w", s.descriptor.Key, g.field.Key, err)
		}
		g.target = target
		g.bind = bind
	}
	return nil
}

func (s *store[T]) validateGalleryTarget(parentType reflect.Type, cfg resource.GalleryUpload) (*galleryTargetBinding, error) {
	if !s.descriptor.Versioned {
		return nil, fmt.Errorf("attachment resource %q must declare a RevisionColumn", s.descriptor.Key)
	}
	var parentRel *binding
	for _, rel := range s.relations {
		if rel.field.field.Key == cfg.ParentField && rel.target == parentType {
			f := rel.field
			parentRel = &f
			break
		}
	}
	if parentRel == nil {
		return nil, fmt.Errorf(
			"attachment resource %q requires a belongs_to relation %q targeting parent model",
			s.descriptor.Key, cfg.ParentField,
		)
	}
	var fileBinding *binding
	for _, f := range s.fields {
		if f.field.Key == cfg.FileField && f.field.Read && f.field.Upload != nil {
			fb := f
			fileBinding = &fb
			break
		}
	}
	if fileBinding == nil {
		return nil, fmt.Errorf("attachment resource %q requires a readable File field %q", s.descriptor.Key, cfg.FileField)
	}
	var filenameBinding *binding
	if fileBinding.field.Upload.FilenameField != "" {
		for _, f := range s.fields {
			if f.field.Key == fileBinding.field.Upload.FilenameField {
				fn := f
				filenameBinding = &fn
				break
			}
		}
	}
	cols, err := mappedColumns(reflect.TypeFor[T]())
	if err != nil {
		return nil, err
	}
	sortCol, ok := cols[cfg.SortColumn]
	if !ok || !signedInteger(sortCol.scalarType().Kind()) || sortCol.typ.Kind() == reflect.Pointer {
		return nil, fmt.Errorf(
			"attachment resource %q requires a non-null integer column %q for sort order",
			s.descriptor.Key, cfg.SortColumn,
		)
	}
	var coverCol *binding
	if col := strings.TrimSpace(cfg.CoverColumn); col != "" {
		found, ok := cols[col]
		if !ok || found.typ.Kind() != reflect.Bool {
			return nil, fmt.Errorf("attachment resource %q requires a bool column %q for cover selection", s.descriptor.Key, col)
		}
		c := found
		coverCol = &c
	}
	return &galleryTargetBinding{
		parentRelation: *parentRel,
		file:           *fileBinding,
		filename:       filenameBinding,
		sort:           sortCol,
		cover:          coverCol,
		cfg:            cfg,
	}, nil
}

func (s *store[T]) HasGalleries() bool { return len(s.galleries) > 0 }

func (s *store[T]) GalleryFields() []resource.Field {
	if len(s.galleries) == 0 {
		return nil
	}
	out := make([]resource.Field, 0, len(s.galleries))
	for _, f := range s.descriptor.Fields {
		if f.Gallery != nil {
			out = append(out, f)
		}
	}
	return out
}

func (s *store[T]) gallery(fieldKey string) (*boundGallery, error) {
	g, ok := s.galleries[fieldKey]
	if !ok || g.target == nil || g.bind == nil {
		return nil, resource.ErrNotFound
	}
	return g, nil
}

func (s *store[T]) galleryUploadInfo(b *galleryTargetBinding) *resource.GalleryUploadConfig {
	u := b.file.field.Upload
	if u == nil {
		return nil
	}
	return &resource.GalleryUploadConfig{
		Mode:       u.Mode,
		MediaTypes: slices.Clone(u.MediaTypes),
		MaxBytes:   u.MaxBytes,
	}
}

func (s *store[T]) galleryPermissions(ctx context.Context) (canCreate, canDelete bool) {
	if !accesscheck.AllowsMutation(ctx) {
		return false, false
	}
	canCreate = s.Authorize(ctx, resource.Create) == nil
	canDelete = s.deleteEnabled() && s.Authorize(ctx, resource.Delete) == nil
	return canCreate, canDelete
}

// A legacy Scope can override an implicit connection. A gallery must
// always load both resources from the pool on which it can save them.
func (s *store[T]) galleryScope(ctx context.Context) (*model.Builder[T], error) {
	q, err := s.readScope(ctx)
	if err != nil {
		return nil, err
	}
	if s.options.Connection == nil {
		selected, err := s.scopeConnection(ctx, q)
		if err != nil {
			return nil, err
		}
		if selected.Pool() != db.From(ctx).Pool() {
			return nil, errors.New("gallery scope must use the application database pool")
		}
		q = q.On(db.From(ctx))
	}
	if db.InTransaction(ctx) {
		if err := s.checkMutationConnection(ctx, q); err != nil {
			return nil, err
		}
	}
	return q, nil
}

func (s *store[T]) galleryParent(ctx context.Context, id string) (T, error) {
	var empty T
	if err := s.Authorize(ctx, resource.List); err != nil {
		return empty, err
	}
	q, err := s.galleryScope(ctx)
	if err != nil {
		return empty, err
	}
	parent, err := s.findOn(ctx, s.trashScope(q, false), id, false, true)
	if err != nil {
		return empty, err
	}
	return parent, s.authorize(ctx, resource.List, &parent)
}

// LoadGallery reads the authorized parent revision and ordered gallery items.
func (s *store[T]) LoadGallery(ctx context.Context, parentID, fieldKey string) (resource.GalleryState, error) {
	g, err := s.gallery(fieldKey)
	if err != nil {
		return resource.GalleryState{}, err
	}
	ctx = panelstore.OperationWriter(ctx)
	parent, err := s.galleryParent(ctx, parentID)
	if err != nil {
		return resource.GalleryState{}, err
	}
	fp, err := s.effectiveFieldPolicy(ctx, &parent)
	if err != nil {
		return resource.GalleryState{}, err
	}
	if !fp.canRead(g.field) {
		return resource.GalleryState{}, resource.ErrForbidden
	}
	items, complete, err := g.target.loadGalleryItems(ctx, parentID, g.bind)
	if err != nil {
		return resource.GalleryState{}, err
	}
	rev, _ := s.version(parent)
	canSave := complete && fp.canUpdate(g.field) && accesscheck.AllowsMutation(ctx) &&
		s.authorize(ctx, resource.Update, &parent) == nil
	canCreate, canDelete := g.target.galleryPermissions(ctx)
	return resource.GalleryState{
		Field:      fieldKey,
		Revision:   strconv.FormatInt(rev, 10),
		Items:      items.public(),
		Upload:     g.target.galleryUploadInfo(g.bind),
		MinItems:   g.cfg.MinItems,
		MaxItems:   g.cfg.MaxItems,
		AllowCover: g.cfg.AllowCover,
		CanUpload:  canSave && canCreate && s.galleryUploadAvailable(ctx, g.bind),
		CanSave:    canSave,
		CanDelete:  canSave && canDelete,
	}, nil
}

// GalleryItemFile authorizes reading a single private gallery item for preview or download.
func (s *store[T]) GalleryItemFile(ctx context.Context, parentID, fieldKey, itemID string) (DetailAttachment, error) {
	g, err := s.gallery(fieldKey)
	if err != nil {
		return DetailAttachment{}, err
	}
	ctx = panelstore.OperationWriter(ctx)
	parent, err := s.galleryParent(ctx, parentID)
	if err != nil {
		return DetailAttachment{}, err
	}
	fp, err := s.effectiveFieldPolicy(ctx, &parent)
	if err != nil {
		return DetailAttachment{}, err
	}
	if !fp.canRead(g.field) {
		return DetailAttachment{}, resource.ErrForbidden
	}
	return g.target.galleryItemFile(ctx, parentID, g.bind, itemID)
}

func (s *store[T]) galleryDisk(ctx context.Context, file binding) (string, error) {
	disks := config.From(ctx).Filesystems
	disk := file.field.Upload.Disk
	if disk == "" {
		disk = disks.Default
	}
	if !privateRichTextDisk(disks.Disks[disk]) {
		return "", resource.ErrNotFound
	}
	return disk, nil
}

func (s *store[T]) parseGalleryParentID(parentRel binding, parentID string) (any, error) {
	if parentRel.scalarType().Kind() == reflect.String {
		if !textID.MatchString(parentID) {
			return nil, resource.ErrNotFound
		}
		return parentID, nil
	}
	n, err := strconv.ParseInt(parentID, 10, 64)
	if err != nil || n == 0 || strconv.FormatInt(n, 10) != parentID {
		return nil, resource.ErrNotFound
	}
	return n, nil
}

func (s *store[T]) galleryQuery(
	ctx context.Context, parentID string, b *galleryTargetBinding,
) (*model.Builder[T], string, error) {
	if err := s.Authorize(ctx, resource.List); err != nil {
		return nil, "", err
	}
	pid, err := s.parseGalleryParentID(b.parentRelation, parentID)
	if err != nil {
		return nil, "", err
	}
	disk, err := s.galleryDisk(ctx, b.file)
	if err != nil {
		return nil, "", err
	}
	q, err := s.galleryScope(ctx)
	if err != nil {
		return nil, "", err
	}
	q = s.trashScope(q, false).WhereEq(b.parentRelation.field.Column, pid)
	q, err = s.visible(ctx, q)
	return q, disk, err
}

func (s *store[T]) loadGalleryItems(
	ctx context.Context, parentID string, b *galleryTargetBinding,
) (galleryItems, bool, error) {
	q, disk, err := s.galleryQuery(ctx, parentID, b)
	if err != nil {
		return nil, false, err
	}
	rows, err := q.OrderBy(b.sort.field.Column).OrderBy(s.key.field.Column).Get(ctx)
	if err != nil {
		return nil, false, err
	}
	items, err := s.projectGalleryItems(ctx, rows, b, disk)
	if err != nil {
		return nil, false, err
	}
	complete, err := s.gallerySetComplete(ctx, parentID, b, len(items))
	return items, complete, err
}

func (s *store[T]) projectGalleryItems(
	ctx context.Context, rows []T, b *galleryTargetBinding, disk string,
) (galleryItems, error) {
	items := make(galleryItems, 0, len(rows))
	for _, row := range rows {
		att, err := s.detailAttachment(ctx, row, b.file, disk)
		switch {
		case errors.Is(err, resource.ErrNotFound):
			continue
		case err != nil:
			return nil, err
		}
		val := reflect.ValueOf(row)
		rev, _ := s.version(row)
		pos := int(val.FieldByIndex(b.sort.index).Int())
		cover := false
		if b.cover != nil {
			cover = val.FieldByIndex(b.cover.index).Bool()
		}
		item := resource.GalleryItem{
			ID:       att.ID,
			Revision: strconv.FormatInt(rev, 10),
			Label:    att.Label,
			MIME:     att.MIME,
			Kind:     galleryKindFromMIME(att.MIME),
			Position: pos,
			Cover:    cover,
		}
		items = append(items, galleryItem{item: item, key: att.Key})
	}
	return items, nil
}

func galleryKindFromMIME(mime string) string {
	if strings.HasPrefix(mime, "image/") {
		return "image"
	}
	if strings.HasPrefix(mime, "video/") {
		return "video"
	}
	return "file"
}

func (s *store[T]) galleryItemFile(
	ctx context.Context, parentID string, b *galleryTargetBinding, itemID string,
) (DetailAttachment, error) {
	q, disk, err := s.galleryQuery(ctx, parentID, b)
	if err != nil {
		return DetailAttachment{}, err
	}
	row, err := s.findOn(ctx, q, itemID, false, false)
	if err != nil {
		return DetailAttachment{}, err
	}
	return s.detailAttachment(ctx, row, b.file, disk)
}

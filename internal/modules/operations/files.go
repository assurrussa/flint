package operations

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/storage"

	"github.com/assurrussa/flint/internal/exporting"
	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/resource"
)

const localObjectBackend = "local"

type operationObject struct {
	ID, Disk, Backend string
	ExpiresAt, NextAt int64
}

func operationBackend(ctx context.Context, name string) string {
	switch config.From(ctx).Filesystems.Disks[name].(type) {
	case config.LocalDisk:
		return localObjectBackend
	case config.S3Disk:
		return "s3"
	case config.CloudDisk:
		return "cloud"
	default:
		return ""
	}
}

func (obj operationObject) disk(ctx context.Context) (*storage.Disk, error) {
	if err := validateOperationDisk(config.From(ctx), obj.Disk); err != nil {
		return nil, err
	}
	if !validOperationID(obj.ID) || obj.Backend != operationBackend(ctx, obj.Disk) {
		return nil, errors.New("flint: invalid operation object or changed storage backend")
	}
	return storage.From(ctx).Disk(obj.Disk), nil
}

func storedDisk(ctx context.Context, id string) (*storage.Disk, error) {
	row, err := objectTable(ctx).WhereEq("id", id).WhereGt(opExpiry, date.Now(ctx).UnixMilli()).First[operationObject](ctx)
	if db.IsNotFound(err) {
		return nil, ErrOperationExpired
	}
	if err != nil {
		return nil, err
	}
	return row.disk(ctx)
}

func operationDirectory(ctx context.Context, id string) string {
	return "flint-operations/" + panelstore.Table(ctx, operationsTable) + "/" + id
}

func operationPath(ctx context.Context, id string) string {
	return operationDirectory(ctx, id) + "/data"
}

// Register the object before the PUT. A crash leaves a bounded cleanup record
// even for disks that do not support listing.
func (p *Service) stageObject(ctx context.Context, in *operationInput, reader io.Reader, size int64) error {
	id := operationID(ctx)
	name := p.cfg.Disk
	expires := date.Now(ctx).Add(time.Hour).UnixMilli()
	obj := db.Values{"id": id, "disk": name, "backend": operationBackend(ctx, name), opExpiry: expires, opNext: expires}
	if err := objectTable(ctx).Insert(ctx, obj); err != nil {
		return err
	}
	disk := storage.From(ctx).Disk(name)
	hash := sha256.New()
	if err := disk.WriteStream(ctx, operationPath(ctx, id), io.TeeReader(reader, hash)); err != nil {
		return err
	}
	n, err := disk.Size(ctx, operationPath(ctx, id))
	if err != nil {
		return err
	}
	if n != size {
		return io.ErrUnexpectedEOF
	}
	in.Object, in.Size, in.Checksum = id, size, hex.EncodeToString(hash.Sum(nil))
	return nil
}

func holdObject(ctx context.Context, id string, until time.Time) error {
	n, err := objectTable(ctx).WhereEq("id", id).WhereGt(opExpiry, date.Now(ctx).UnixMilli()).
		Update(ctx, db.Values{opExpiry: until.UnixMilli(), opNext: until.UnixMilli()})
	if err != nil {
		return err
	}
	if n == 0 {
		// MySQL reports zero changed rows when the same deadline was already stored.
		found, err := objectTable(ctx).WhereEq("id", id).WhereEq(opExpiry, until.UnixMilli()).Count(ctx)
		if err != nil {
			return err
		}
		if found == 0 {
			return ErrOperationExpired
		}
	}
	return nil
}

func cleanupObjects(ctx context.Context, now int64) error {
	rows, err := objectTable(ctx).WhereLe(opNext, now).WhereLe(opExpiry, now).
		OrderBy(opNext).OrderBy("id").Limit(100).Get[operationObject](ctx)
	if err != nil {
		return err
	}
	var result error
	for _, row := range rows {
		if err := row.cleanup(ctx, now); err != nil {
			result = errors.Join(result, err)
		}
	}
	return result
}

func (obj operationObject) cleanup(ctx context.Context, now int64) error {
	// The initial scan can see an old deadline while a transaction extends it.
	// Claim before touching storage. An expired claim cannot be renewed by
	// holdObject, and retries move behind other due objects even after a crash.
	retry := now + (5 * time.Minute).Milliseconds()
	n, err := objectTable(ctx).WhereEq("id", obj.ID).WhereEq(opNext, obj.NextAt).WhereEq(opExpiry, obj.ExpiresAt).
		WhereLe(opExpiry, now).Update(ctx, db.Values{opExpiry: 0, opNext: retry})
	if err != nil || n != 1 {
		return err
	}
	disk, err := obj.disk(ctx)
	if err != nil {
		return err
	}
	if obj.Backend == localObjectBackend {
		// Laravel stages local writes beside the destination. A killed worker
		// may leave a hidden temporary file even before the final rename.
		err = disk.DeleteDirectory(ctx, operationDirectory(ctx, obj.ID))
	} else {
		err = disk.Delete(ctx, operationPath(ctx, obj.ID))
	}
	if err != nil {
		return err
	}
	_, err = objectTable(ctx).WhereEq("id", obj.ID).WhereEq(opExpiry, 0).WhereEq(opNext, retry).Delete(ctx)
	return err
}

// QueueExport validates and freezes one selection, preserving the resource's existing limits.
func (p *Service) QueueExport(ctx context.Context, key string, req QueueExportRequest) (Operation, error) {
	return p.queueExport(ctx, key, req, "", false)
}

func (p *Service) queueExport(
	ctx context.Context, key string, req QueueExportRequest, selection string, browser bool,
) (Operation, error) {
	ctx, owner, err := p.operationActor(ctx)
	if err != nil {
		return Operation{}, err
	}
	exp, ok := p.resources[key].(laravelmodel.Exportable)
	if !ok || !exp.CanQueueExport() {
		return Operation{}, panel.ErrOperationUnavailable
	}
	scope, err := exp.AuthorizeExport(ctx)
	if err != nil {
		return Operation{}, err
	}
	ctx = exporting.WithPartition(ctx, owner.partition)
	if selection != "" && selection != exporting.SelectionContext(ctx, key, scope, req.Request.Filters) {
		return Operation{}, exporting.ErrSelectionChanged
	}
	normalized, err := exporting.Normalize(ctx, exp, req.Request, scope)
	if err != nil {
		return Operation{}, err
	}
	total := -1
	if normalized.RecordIDs != nil {
		total = len(normalized.RecordIDs)
	}
	return p.submit(ctx, owner, operationCommand{
		key: req.IdempotencyKey, kind: exportKind, resource: key, format: string(normalized.Format),
		total: total, in: operationInput{Scope: scope, Export: normalized, Browser: browser},
	})
}

// OpenExport rechecks the complete ordered projection on the writer before releasing any bytes.
func (p *Service) OpenExport(ctx context.Context, id string) (*ExportDownload, error) {
	ctx, row, in, err := p.readResult(ctx, id, exportKind)
	if err != nil {
		return nil, err
	}
	exp, ok := p.resources[row.Resource].(laravelmodel.Exportable)
	if !ok {
		return nil, panel.ErrOperationUnavailable
	}
	fingerprint, err := exporting.Fingerprint(ctx, exp, in.Export, in.Scope)
	if err != nil && !errors.Is(err, exporting.ErrSelectionEmpty) && !errors.Is(err, laravelmodel.ErrExportLimit) {
		return nil, err
	}
	if err != nil || fingerprint != in.Fingerprint {
		return nil, invalidateExport(ctx, id)
	}
	disk, err := storedDisk(ctx, in.Object)
	if err != nil {
		return nil, err
	}
	file, err := disk.ReadStream(ctx, operationPath(ctx, in.Object))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, invalidateExport(ctx, id)
	}
	if err != nil {
		return nil, err
	}
	if err = checkDownload(file, &in); err == nil {
		_, _, _, err = p.readResult(ctx, id, exportKind)
	}
	if err != nil {
		_ = file.Close()
		if errors.Is(err, ErrExportStale) {
			return nil, invalidateExport(ctx, id)
		}
		return nil, err
	}
	return &ExportDownload{ReadCloser: file, Name: in.Name, ContentType: in.ContentType, Size: in.Size}, nil
}

func invalidateExport(ctx context.Context, id string) error {
	_, err := operationTable(ctx).WhereEq("id", id).WhereEq(opStatus, OperationReady).
		Update(ctx, db.Values{opStatus: OperationExpired, opCode: opStale, opPayload: ""})
	if err != nil {
		return err
	}
	return ErrExportStale
}

func checkDownload(file *storage.File, in *operationInput) error {
	h := sha256.New()
	if file.Size != in.Size {
		return ErrExportStale
	}
	if _, err := io.Copy(h, file); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != in.Checksum {
		return ErrExportStale
	}
	_, err := file.Seek(0, io.SeekStart)
	return err
}

func (p *Service) readSource(ctx context.Context, row operationRow, in *operationInput) (importing.Request, error) {
	imp, ok := p.resources[row.Resource].(laravelmodel.Importable)
	if !ok || !imp.CanQueueImport() {
		return importing.Request{}, panel.ErrOperationUnavailable
	}
	if in.Size <= 0 || in.Size > imp.ImportMaxBytes() {
		return importing.Request{}, importing.ErrLimit
	}
	disk, err := storedDisk(ctx, in.Object)
	if err != nil {
		return importing.Request{}, err
	}
	b, err := disk.GetWithLimit(ctx, operationPath(ctx, in.Object), in.Size)
	if err != nil {
		return importing.Request{}, err
	}
	h := sha256.Sum256(b)
	if int64(len(b)) != in.Size || hex.EncodeToString(h[:]) != in.Checksum {
		return importing.Request{}, importing.ErrStale
	}
	req := importing.Request{Reader: bytes.NewReader(b), Size: in.Size, Format: in.Export.Format, Mapping: in.Mapping}
	return req, nil
}

func (p *Service) readResult(ctx context.Context, id, kind string) (context.Context, operationRow, operationInput, error) {
	var in operationInput
	ctx, owner, err := p.operationActor(ctx)
	if err != nil {
		return nil, operationRow{}, in, err
	}
	return p.ownedResult(ctx, owner, id, kind)
}

func (p *Service) ownedResult(
	ctx context.Context, owner operationOwner, id, kind string,
) (context.Context, operationRow, operationInput, error) {
	var in operationInput
	row, err := findOperation(ctx, owner, id)
	if err != nil {
		return nil, row, in, err
	}
	if err := readyOperation(ctx, row, kind); err != nil {
		return nil, row, in, err
	}
	in, err = row.decode(ctx)
	if err != nil {
		return nil, row, in, err
	}
	if in.Actor != owner.principal || in.Partition != owner.partition {
		return nil, row, in, resource.ErrNotFound
	}
	_, err = p.operationModel(ctx, row, &in)
	return ctx, row, in, err
}

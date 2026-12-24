package gouploads

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/assurrussa/gouploads/host"
	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/ext"
	"github.com/assurrussa/flint/resource"
)

const inlineClaims = "flint_gouploads_inline_attachments"

func inlineMigrations() []db.Migration {
	return []db.Migration{{Name: "2026_12_11_140001_flint_gouploads_inline_attachments", Run: func(ctx context.Context) error {
		return schema.Create(ctx, inlineClaims, func(t *schema.Blueprint) {
			t.BigInteger("file_id").Primary()
			t.String("object_type")
			t.BigInteger("object_id")
			t.BigInteger("actor")
			t.Text("name")
			t.String("attachment_id").Nullable()
			t.BigInteger("expires_at")
			t.Index("actor", "object_type", "object_id").Name("flint_uploads_inline_target")
		})
	}}}
}

func recordInline(ctx context.Context, file host.File, ttl time.Duration) error {
	_, err := db.Table(inlineClaims).InsertOrIgnore(ctx, db.Values{
		"file_id": file.ID, "object_type": file.ObjectType.String(), "object_id": file.ObjectID.Int64(),
		"actor": *file.UserID, "name": file.OriginalFileName, "expires_at": time.Now().Add(ttl).Unix(),
	})
	return err
}

func inlineRows(binding Binding) *db.Query {
	return db.Table(inlineClaims).WhereEq("actor", binding.UserID).
		WhereEq("object_type", binding.ObjectType.String()).WhereEq("object_id", binding.ObjectID)
}

func (u *Uploads) PendingAttachments(ctx context.Context, target resource.UploadTarget) ([]resource.PendingAttachment, error) {
	v, err := u.runtime()
	if err != nil {
		return nil, err
	}
	binding, err := v.binding(ctx, target)
	if err != nil {
		return nil, err
	}
	type pending struct {
		FileID int64  `db:"file_id"`
		Name   string `db:"name"`
	}
	rows, err := inlineRows(binding).WhereNull("attachment_id").Where("expires_at", ">", time.Now().Unix()).
		OrderByDesc("file_id").Limit(resource.MaxRichTextImages).
		Select("file_id", "name").Get[pending](v.writer.Context(ctx))
	if err != nil {
		return nil, err
	}
	items := make([]resource.PendingAttachment, 0, len(rows))
	for _, row := range rows {
		items = append(items, resource.PendingAttachment{Receipt: strconv.FormatInt(row.FileID, 10), Name: row.Name})
	}
	return items, nil
}

// CommitAttachment serializes frontend and background confirmation on the same Laravel writer as the host model.
func (u *Uploads) CommitAttachment(
	ctx context.Context, target resource.UploadTarget, receipt string, create func(context.Context, string) (string, error),
) (string, error) {
	v, err := u.runtime()
	if err != nil {
		return "", err
	}
	binding, err := v.binding(ctx, target)
	if err != nil {
		return "", err
	}
	id, err := numericID(receipt)
	if err != nil {
		return "", err
	}
	if _, err = u.Resolve(ctx, target, receipt); err != nil {
		return "", err
	}
	file, err := v.files.GetByID(ctx, id)
	if err != nil {
		return "", err
	}
	if file.UserID == nil || file.ObjectID == nil || *file.UserID != binding.UserID ||
		file.ObjectID.Int64() != binding.ObjectID || file.ObjectType != binding.ObjectType {
		return "", resource.ErrNotFound
	}
	return claimInline(v.writer.Within(ctx).Context(ctx), binding, file, u.options.PendingTTL, create)
}

func claimInline(
	ctx context.Context, binding Binding, file host.File, ttl time.Duration, create func(context.Context, string) (string, error),
) (string, error) {
	return db.TransactionValue(ctx, func(tx context.Context) (string, error) {
		if err := recordInline(tx, file, ttl); err != nil {
			return "", err
		}
		q := inlineRows(binding).WhereEq("file_id", file.ID)
		row, err := q.LockForUpdate().Select("attachment_id", "expires_at").First[struct {
			Expires int64   `db:"expires_at"`
			ID      *string `db:"attachment_id"`
		}](tx)
		if err != nil {
			return "", err
		}
		if row.ID != nil {
			return *row.ID, nil
		}
		if row.Expires <= time.Now().Unix() {
			return "", resource.ErrNotFound
		}
		recordID, err := create(tx, file.OriginalFileName)
		if err != nil {
			return "", err
		}
		if recordID == "" {
			return "", errors.New("gouploads: missing attachment identifier after create")
		}
		affected, err := q.WhereNull("attachment_id").Update(tx, db.Values{"attachment_id": recordID})
		if err == nil && affected != 1 {
			return "", errors.New("gouploads: attachment claim changed while creating its record")
		}
		return recordID, err
	})
}

// CompleteRichTextOriginal is the durable after-finalization handler. The original
// remains discoverable if the host requires a live request to confirm its link.
func (u *Uploads) CompleteRichTextOriginal(ctx context.Context, file host.File) error {
	v, err := u.runtime()
	if err != nil {
		return err
	}
	if !v.targets[file.ObjectType].Inline {
		return nil
	}
	if !file.IsUploadCompleted() || file.ObjectID == nil || file.UserID == nil || *file.UserID <= 0 {
		return resource.ErrNotFound
	}
	ctx = v.writer.Context(ctx)
	if err := recordInline(ctx, file, u.options.PendingTTL); err != nil {
		return err
	}
	slot, err := v.target(ctx, file.ObjectType, file.ObjectID.Int64())
	if err != nil {
		return err
	}
	actor, err := v.principal(ctx, *file.UserID)
	if err != nil {
		return err
	}
	_, err = ext.Media(v.panel).CompleteRichTextUpload(flint.WithPrincipal(ctx, actor), slot, strconv.FormatInt(file.ID, 10))
	if errors.Is(err, resource.ErrForbidden) || errors.Is(err, resource.ErrNotFound) || errors.Is(err, flint.ErrUnauthenticated) {
		return nil
	}
	return err
}

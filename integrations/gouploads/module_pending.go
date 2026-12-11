package gouploads

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/assurrussa/gouploads/host"
	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/resource"
)

const replacements = "flint_gouploads_replacements"

var _ resource.UploadReplacementTracking = (*Uploads)(nil)

func replacementMigration() db.Migration {
	return db.Migration{Name: "2026_12_11_140002_flint_gouploads_replacements", Run: func(ctx context.Context) error {
		return schema.Create(ctx, replacements, func(t *schema.Blueprint) {
			t.BigInteger("file_id").Primary()
			t.String("object_type").Length(64)
			t.BigInteger("object_id")
			t.BigInteger("actor")
			t.Text("original_name")
			t.Text("object_key")
			t.BigInteger("expires_at")
			t.Boolean("claimed")
			t.Index("actor", "object_type", "object_id", "claimed", "file_id").Name("flint_uploads_pending_slot")
		})
	}}
}

// recordReplacement runs after storage commits. A foreground save can win the
// race with this job. Its claimed row must never be reset by a job replay.
func (v *moduleRuntime) recordReplacement(ctx context.Context, file host.File) error {
	_, key, ok := v.final.originalForResize(file)
	if !ok || file.UserID == nil || *file.UserID <= 0 {
		return resource.ErrNotFound
	}
	_, err := db.Table(replacements).On(v.writer.Within(ctx)).InsertOrIgnore(ctx, db.Values{
		fileIDColumn: file.ID, "object_type": file.ObjectType.String(), "object_id": file.ObjectID.Int64(),
		"actor": *file.UserID, "original_name": file.OriginalFileName, "object_key": key,
		expiresColumn: time.Now().UTC().Add(v.owner.options.PendingTTL).Unix(), "claimed": false,
	})
	return err
}

func (v *moduleRuntime) observeReplacement(ctx context.Context, receipt string) error {
	id, err := numericID(receipt)
	if err != nil {
		return err
	}
	if err := v.checkReplacement(ctx, id); !db.IsNotFound(err) {
		return err
	}
	file, err := v.files.GetByID(ctx, id)
	if err != nil {
		return err
	}
	// INSERT OR IGNORE never refreshes an old deadline or unclaims a row.
	if err := v.recordReplacement(ctx, file); err != nil {
		return err
	}
	return v.checkReplacement(ctx, id)
}

func (v *moduleRuntime) checkReplacement(ctx context.Context, id int64) error {
	row, err := db.Table(replacements).On(v.writer.Within(ctx)).WhereEq("file_id", id).
		Select("claimed", "expires_at").First[struct {
		Claimed bool  `db:"claimed"`
		Expires int64 `db:"expires_at"`
	}](ctx)
	if err == nil && !row.Claimed && row.Expires <= time.Now().Unix() {
		return resource.ErrNotFound
	}
	return err
}

type replacementRow struct {
	ID      int64  `db:"file_id"`
	Name    string `db:"original_name"`
	Key     string `db:"object_key"`
	Expires int64  `db:"expires_at"`
}

func (v *moduleRuntime) replacements(ctx context.Context, binding Binding) *db.Query {
	return db.Table(replacements).On(v.writer.Within(ctx)).
		WhereEq("object_type", binding.ObjectType.String()).WhereEq("object_id", binding.ObjectID).WhereEq("actor", binding.UserID)
}

// PendingReplacement returns the newest unclaimed, unexpired ready file for the
// authenticated author of this edit. An empty result is normal for a fresh field.
func (u *Uploads) PendingReplacement(ctx context.Context, target resource.UploadTarget) (resource.PendingReplacement, error) {
	v, err := u.runtime()
	if err != nil {
		return resource.PendingReplacement{}, err
	}
	b, err := v.binding(ctx, target)
	if err != nil {
		return resource.PendingReplacement{}, err
	}
	if v.targets[b.ObjectType].Inline {
		return resource.PendingReplacement{}, nil
	}
	live := db.Table(uploadFiles).WhereColumn(uploadFiles+".id", "=", replacements+".file_id").
		WhereNull("deleted_at").WhereNull("block_cause")
	q := v.replacements(ctx, b).WhereExists(live).WhereEq("claimed", false).WhereGt("expires_at", time.Now().Unix()).
		OrderByDesc("file_id").Select("file_id", "original_name", "object_key", "expires_at")
	var before int64
	for {
		page := q
		if before != 0 {
			page = page.WhereLt("file_id", before)
		}
		rows, err := page.Limit(16).Get[replacementRow](ctx)
		if err != nil {
			return resource.PendingReplacement{}, err
		}
		for _, row := range rows {
			receipt := strconv.FormatInt(row.ID, 10)
			resolved, err := v.bridge.Resolve(ctx, target, receipt)
			if err == nil && resolved.Key == row.Key {
				return resource.PendingReplacement{Receipt: receipt, Name: row.Name, ExpiresAt: time.Unix(row.Expires, 0).UTC()}, nil
			}
			if err != nil && !errors.Is(err, resource.ErrNotFound) {
				return resource.PendingReplacement{}, err
			}
			before = row.ID
		}
		if len(rows) < 16 {
			return resource.PendingReplacement{}, nil
		}
	}
}

// ClaimReplacement participates in the model update's writer transaction. An
// older receipt can be claimed even if it predates the completion-job ledger.
func (u *Uploads) ClaimReplacement(ctx context.Context, target resource.UploadTarget, receipt, key string) error {
	v, err := u.runtime()
	if err != nil {
		return err
	}
	if !v.writer.Within(ctx).InTransaction() {
		return errors.New("gouploads: claim requires the host model writer transaction")
	}
	b, err := v.binding(ctx, target)
	if err != nil {
		return err
	}
	id, err := numericID(receipt)
	if err != nil || v.targets[b.ObjectType].Inline {
		return resource.ErrNotFound
	}
	file, err := v.files.GetByID(ctx, id)
	if err != nil {
		return err
	}
	_, original, ok := v.final.originalForResize(file)
	if !ok || original != key || file.ID != id || file.ObjectType != b.ObjectType || file.ObjectID.Int64() != b.ObjectID ||
		value(file.UserID) != b.UserID || value(file.ManagerID) != b.ManagerID {
		return resource.ErrNotFound
	}
	if err := v.recordReplacement(ctx, file); err != nil {
		return err
	}
	affected, err := v.replacements(ctx, b).WhereEq("file_id", id).WhereEq("claimed", false).
		WhereGt("expires_at", time.Now().Unix()).Update(ctx, db.Values{"claimed": true})
	if err == nil && affected != 1 {
		return resource.ErrNotFound
	}
	return err
}

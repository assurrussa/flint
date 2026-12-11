package gouploads

import (
	"context"
	"errors"
	"time"

	"github.com/assurrussa/gouploads/host"
	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/resource"
)

const (
	fileIDColumn     = "file_id"
	expiresColumn    = "expires_at"
	stateColumn      = "state"
	managedOriginals = "flint_gouploads_managed_originals"
	ownedDestination = "flint_owned_original_v1"
	gcOwned          = "owned"
	gcProtected      = "protected"
	gcDeleting       = "deleting"
	gcDeleted        = "deleted"
)

type managedFileStore interface {
	host.OriginalFilePersistence
	host.TransactionRunner
}

func managedOriginalMigration() db.Migration {
	return db.Migration{Name: "2026_12_11_140003_flint_gouploads_managed_originals", Run: func(ctx context.Context) error {
		return schema.Create(ctx, managedOriginals, func(t *schema.Blueprint) {
			t.BigInteger("file_id").Primary()
			t.String("state").Length(16)
			t.Boolean("inline_upload").Default(false)
			t.Text("object_key").Nullable()
			t.Char("destination").Length(64).Nullable()
			t.Index("state", "file_id").Name("flint_uploads_managed_state")
		})
	}}
}

func (v *moduleRuntime) markOwned(ctx context.Context, file host.File, inline bool, destination string) error {
	_, key, ok := v.final.originalForResize(file)
	if !ok {
		return nil
	}
	_, err := db.Table(managedOriginals).On(v.writer.Within(ctx)).InsertOrIgnore(ctx, db.Values{
		fileIDColumn: file.ID, stateColumn: gcOwned, "destination": destination, "object_key": key, "inline_upload": inline,
	})
	return err
}

// Persist protection before a processor may consume this original, including
// when Retry races the ready job or fails after the remote submission.
func (v *moduleRuntime) retainForProcessing(ctx context.Context, id int64) error {
	return db.Transaction(v.writer.Within(ctx).Context(ctx), func(tx context.Context) error {
		rows := db.Table(managedOriginals)
		if _, err := rows.InsertOrIgnore(tx, db.Values{fileIDColumn: id, stateColumn: gcProtected}); err != nil {
			return err
		}
		q := rows.WhereEq("file_id", id)
		state, err := q.LockForUpdate().Value[string](tx, "state")
		if err != nil || state == gcProtected {
			return err
		}
		if state != gcOwned {
			return resource.ErrNotFound
		}
		_, err = q.Update(tx, db.Values{stateColumn: gcProtected})
		return err
	})
}

type expiredOriginal struct {
	ID          int64  `db:"file_id"`
	Destination string `db:"destination"`
	Kind        string `db:"object_type"`
	Record      int64  `db:"object_id"`
	Actor       int64  `db:"actor"`
	Key         string `db:"object_key"`
}

func (v *moduleRuntime) cleanReplacements(ctx context.Context) error {
	return errors.Join(v.cleanPending(ctx, false), v.cleanPending(ctx, true))
}

func pendingClaim(rows *db.Query, inline bool) *db.Query {
	if inline {
		return rows.WhereNull("attachment_id")
	}
	return rows.WhereEq("claimed", false)
}

func claimTable(inline bool) string {
	if inline {
		return inlineClaims
	}
	return replacements
}

func (v *moduleRuntime) cleanPending(ctx context.Context, inline bool) error {
	const batch = 64
	now := time.Now().Unix()
	var cursor int64
	var first error
	for {
		q := db.Table(managedOriginals).On(v.writer).
			Join(claimTable(inline), managedOriginals+".file_id", "=", claimTable(inline)+".file_id").
			WhereIn("state", []string{gcOwned, gcDeleting}).WhereEq("inline_upload", inline).WhereLe("expires_at", now).
			WhereGt(managedOriginals+".file_id", cursor).OrderBy(managedOriginals + ".file_id").Limit(batch)
		rows, err := pendingClaim(q, inline).
			Select(managedOriginals+".file_id", "object_type", "object_id", "actor", managedOriginals+".object_key", "destination").
			Get[expiredOriginal](ctx)
		if err != nil {
			return errors.Join(first, err)
		}
		for _, row := range rows {
			if err := v.retireOriginal(ctx, row, now, inline); err != nil && first == nil {
				first = err
			}
		}
		if len(rows) < batch || ctx.Err() != nil {
			return errors.Join(first, ctx.Err())
		}
		cursor = rows[len(rows)-1].ID
	}
}

func (v *moduleRuntime) retireOriginal(ctx context.Context, row expiredOriginal, now int64, inline bool) error {
	dest := v.final.finals[host.ObjectType(row.Kind)]
	if row.Destination == "" || row.Destination != dest.identity || v.targets[host.ObjectType(row.Kind)].Inline != inline {
		return nil
	}
	remove := false
	err := v.managed.RunInTx(ctx, func(tx context.Context) error {
		owners := db.Table(managedOriginals).WhereEq("file_id", row.ID)
		state, err := owners.LockForUpdate().Value[string](tx, "state")
		if err != nil {
			return err
		}
		if state == gcDeleting {
			remove = true
			return nil
		}
		if state != gcOwned {
			return nil
		}
		// The conditional update serializes with the host's model transaction.
		// Zero is a terminal deadline even if the wall clock moves backwards.
		pending := pendingClaim(db.Table(claimTable(inline)).WhereEq("file_id", row.ID).WhereLe("expires_at", now), inline)
		if !inline {
			pending = pending.WhereEq("object_key", row.Key)
		}
		file, err := v.managed.GetByIDForUpdate(tx, row.ID)
		if err != nil {
			return err
		}
		_, key, safe := v.final.originalForResize(file)
		if !safe || file.ID != row.ID || file.ObjectType.String() != row.Kind || file.ObjectID.Int64() != row.Record ||
			value(file.UserID) != row.Actor || key != row.Key || file.GetFullPath() != key || len(file.GetData().Presets) != 1 {
			return nil
		}
		n, err := pending.Update(tx, db.Values{expiresColumn: 0})
		if err != nil || n != 1 {
			return err
		}
		if err := v.managed.DeleteByID(tx, row.ID); err != nil {
			return err
		}
		_, err = owners.Update(tx, db.Values{stateColumn: gcDeleting})
		remove = err == nil
		return err
	})
	if err != nil || !remove {
		return err
	}
	// This exact private disk and unique key were validated before the native
	// file was hidden. Local and S3 deletes both tolerate an already absent key.
	if err := dest.disk.Delete(ctx, row.Key); err != nil {
		return err
	}
	_, err = db.Table(managedOriginals).On(v.writer).WhereEq("file_id", row.ID).
		WhereEq("state", gcDeleting).Update(ctx, db.Values{stateColumn: gcDeleted})
	return err
}

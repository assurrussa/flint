package gouploads

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/assurrussa/gouploads/host"
	"github.com/google/uuid"
	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/ext"
	"github.com/assurrussa/flint/resource"
)

const identityTable = "flint_gouploads_identities"

func mappingMigration() db.Migration {
	return db.Migration{Name: "2026_12_11_140000_flint_gouploads_identities", Run: func(ctx context.Context) error {
		exists, err := schema.HasTable(ctx, identityTable)
		if err != nil || exists {
			return err
		}
		return schema.Create(ctx, identityTable, func(t *schema.Blueprint) {
			t.ID()
			t.Char("identity_key").Length(64).Unique()
			t.Text("scope_name")
			t.Text("source_id")
		})
	}}
}

type identityRow struct {
	ID     int64  `db:"id"`
	Scope  string `db:"scope_name"`
	Source string `db:"source_id"`
}

// Prefix the scope length so arbitrary UTF-8 source IDs cannot collide at the boundary.
func identityKey(scope, source string) string {
	digest := sha256.Sum256([]byte(fmt.Sprintf("%d:%s%s", len(scope), scope, source)))
	return hex.EncodeToString(digest[:])
}

func (v *moduleRuntime) identity(ctx context.Context, scope, source string, create bool) (int64, error) {
	key := identityKey(scope, source)
	rows := db.Table(identityTable).On(v.writer.Within(ctx).Writer())
	lookup := func() (identityRow, error) { return rows.WhereEq("identity_key", key).First[identityRow](ctx) }
	row, err := lookup()
	if db.IsNotFound(err) && create {
		if _, err = rows.InsertOrIgnore(ctx, db.Values{"identity_key": key, "scope_name": scope, "source_id": source}); err != nil {
			return 0, err
		}
		row, err = lookup()
	}
	if db.IsNotFound(err) {
		return 0, resource.ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if row.ID <= 0 || row.Scope != scope || row.Source != source {
		return 0, errors.New("gouploads: inconsistent identity mapping")
	}
	return row.ID, nil
}

func (v *moduleRuntime) reverseIdentity(ctx context.Context, id int64) (identityRow, error) {
	row, err := db.Table(identityTable).On(v.writer.Within(ctx).Writer()).WhereEq("id", id).First[identityRow](ctx)
	if db.IsNotFound(err) {
		return identityRow{}, resource.ErrNotFound
	}
	return row, err
}

func numericID(value string) (int64, error) {
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != value {
		return 0, resource.ErrNotFound
	}
	return id, nil
}

func slotType(target resource.UploadTarget) host.ObjectType {
	digest := sha256.Sum256([]byte(target.Resource + "\x00" + target.Field))
	return host.ObjectType(fmt.Sprintf("flint_%x", digest[:24]))
}

// The released starter used numeric IDs directly. Distinct object types
// prevent a modern mapped ID from accepting a receipt in that legacy space.
func (v *moduleRuntime) slotType(target resource.UploadTarget) host.ObjectType {
	kind := slotType(target)
	if v.owner.options.LegacyStarter {
		return kind
	}
	return host.ObjectType("host_" + string(kind))
}

func (v *moduleRuntime) actorUUID(id int64) host.UserID {
	prefix := "flint/uploads/actor/"
	if v.owner.options.LegacyStarter {
		prefix = "flint-starter/admin/"
	}
	return host.UserID(uuid.NewSHA1(uuid.NameSpaceURL, []byte(prefix+strconv.FormatInt(id, 10))))
}

func (v *moduleRuntime) uploadActor(ctx context.Context, metadata map[string]string) (host.UploadContext, error) {
	p, ok := flint.PrincipalFrom(ctx)
	if !ok || !p.Valid() {
		return host.UploadContext{}, resource.ErrForbidden
	}
	var id int64
	var err error
	if v.owner.options.LegacyStarter {
		if p.Namespace != "flint-admin" {
			return host.UploadContext{}, resource.ErrForbidden
		}
		id, err = numericID(p.Subject)
		if err != nil {
			return host.UploadContext{}, resource.ErrForbidden
		}
	} else {
		id, err = v.identity(ctx, "actor/"+p.Namespace, p.Subject, true)
		if err != nil {
			return host.UploadContext{}, err
		}
	}
	// GoUploads' PostgreSQL files schema stores the uploader as integer.
	if v.writer.Dialect() == db.Postgres && id > math.MaxInt32 {
		return host.UploadContext{}, errors.New("gouploads: actor exceeds the PostgreSQL upload identity range")
	}
	return host.UploadContext{UserUUID: v.actorUUID(id), UserID: id, Metadata: metadata}, nil
}

func (v *moduleRuntime) principal(ctx context.Context, id int64) (flint.Principal, error) {
	if id <= 0 {
		return flint.Principal{}, resource.ErrNotFound
	}
	if v.owner.options.LegacyStarter {
		return flint.Principal{Namespace: "flint-admin", Subject: strconv.FormatInt(id, 10)}, nil
	}
	row, err := v.reverseIdentity(ctx, id)
	if err != nil {
		return flint.Principal{}, err
	}
	ns, ok := strings.CutPrefix(row.Scope, "actor/")
	p := flint.Principal{Namespace: ns, Subject: row.Source}
	if !ok || !p.Valid() {
		return flint.Principal{}, resource.ErrNotFound
	}
	return p, nil
}

func (v *moduleRuntime) recordID(ctx context.Context, target resource.UploadTarget, create bool) (int64, error) {
	var id int64
	var err error
	if v.owner.options.LegacyStarter {
		id, err = numericID(target.RecordID)
	} else {
		id, err = v.identity(ctx, "record/"+string(v.slotType(target)), target.RecordID, create)
	}
	if err == nil && v.writer.Dialect() == db.Postgres && id > math.MaxInt32 {
		return 0, errors.New("gouploads: record exceeds PostgreSQL upload identity range")
	}
	return id, err
}

func (v *moduleRuntime) target(ctx context.Context, kind host.ObjectType, id int64) (resource.UploadTarget, error) {
	field, ok := v.targets[kind]
	if !ok || id <= 0 {
		return resource.UploadTarget{}, resource.ErrNotFound
	}
	recordID := strconv.FormatInt(id, 10)
	if !v.owner.options.LegacyStarter {
		row, err := v.reverseIdentity(ctx, id)
		if err != nil {
			return resource.UploadTarget{}, err
		}
		if row.Scope != "record/"+string(kind) {
			return resource.UploadTarget{}, resource.ErrNotFound
		}
		recordID = row.Source
	}
	return resource.UploadTarget{Resource: field.Resource, Field: field.Field, RecordID: recordID}, nil
}

func (v *moduleRuntime) binding(ctx context.Context, target resource.UploadTarget) (Binding, error) {
	kind := v.slotType(target)
	if _, ok := v.targets[kind]; !ok {
		return Binding{}, resource.ErrNotFound
	}
	if _, err := ext.Media(v.panel).AuthorizeUpload(ctx, target); err != nil {
		return Binding{}, err
	}
	actor, err := v.uploadActor(ctx, nil)
	if err != nil {
		return Binding{}, err
	}
	id, err := v.recordID(ctx, target, true)
	if err != nil {
		return Binding{}, err
	}
	return Binding{ObjectType: kind, ObjectID: id, UserID: actor.UserID}, nil
}

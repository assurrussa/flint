package bootstrap

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/tags"
)

const (
	tagTable      = "personal_tags"
	tagLinkTable  = "personal_post_tags"
	tagDraftTable = "personal_tag_drafts"
	tagField      = "field_key"
	tagPost       = "post_id"
	tagID         = "tag_id"
	tagDigest     = "label_hash"
	tagExpires    = "expires_at"
	tagToken      = "token_hash"
	tagBinding    = "binding"
)

func postTagMigrations() []db.Migration {
	return []db.Migration{
		{Name: "2026_12_22_010001_personal_tags", Run: func(ctx context.Context) error {
			return schema.Create(ctx, tagTable, func(t *schema.Blueprint) {
				t.ID()
				t.String(demoCatalogNameKey)
				t.String("normalized")
				t.String(tagDigest).Unique()
			})
		}},
		{Name: "2026_12_22_010002_personal_post_tags", Run: func(ctx context.Context) error {
			return schema.Create(ctx, tagLinkTable, func(t *schema.Blueprint) {
				t.ID()
				t.ForeignID(tagPost).References("personal_posts").CascadeOnDelete()
				t.ForeignID(tagID).References(tagTable)
				t.String(tagField)
				t.Unique(tagPost, tagField, tagID).Name("personal_tag_link")
			})
		}},
		{Name: "2026_12_22_010003_personal_tag_drafts", Run: func(ctx context.Context) error {
			return schema.Create(ctx, tagDraftTable, func(t *schema.Blueprint) {
				t.ID()
				t.String(tagToken).Unique()
				t.String(tagBinding)
				t.String(demoCatalogNameKey)
				t.BigInteger(tagExpires)
				t.Index(tagExpires)
			})
		}},
	}
}

// One shared staff catalog. It never exposes post titles or their authors.
type postTagStore struct{}

func (postTagStore) Authorize(ctx context.Context, _ tags.Target) (string, error) {
	if !flint.Can(ctx, viewPostTags) || !flint.Can(ctx, createPostTags) {
		return "", resource.ErrForbidden
	}
	return "staff", nil
}

func hashTagKey(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}

func tagOwner(key tags.Key) string {
	// Quote each component separately to distinguish arbitrary embedded separators.
	return hashTagKey(fmt.Sprintf("%q", []string{
		key.Resource, key.Record, key.Field, key.Actor, key.Partition, key.Scope, key.Draft,
	}))
}

type tagRow struct {
	ID   int64
	Name string
}

// The unique key, not an initial lookup, arbitrates simultaneous submissions.
// Never change an existing tag's spelling in response to a second selection.
func (postTagStore) Create(ctx context.Context, _ tags.Key, label string) (resource.Choice, error) {
	name := strings.Join(strings.Fields(label), " ")
	normal := strings.ToLower(name)
	digest := hashTagKey(normal)
	_, err := db.Table(tagTable).InsertOrIgnore(ctx, db.Values{demoCatalogNameKey: name, "normalized": normal, tagDigest: digest})
	if err != nil {
		return resource.Choice{}, err
	}
	// A current, shared read sees the winning insert without upgrading a duplicate-key lock.
	row, err := db.Table(tagTable).WhereEq(tagDigest, digest).SharedLock().First[tagRow](ctx)
	if err != nil {
		return resource.Choice{}, err
	}
	return resource.Choice{Value: strconv.FormatInt(row.ID, 10), Label: row.Name}, nil
}

func (postTagStore) Keep(ctx context.Context, key tags.Key, label string) (string, error) {
	now := date.Now(ctx).UTC()
	if _, err := db.Table(tagDraftTable).WhereLe(tagExpires, now.Unix()).Delete(ctx); err != nil {
		return "", err
	}
	token := rand.Text()
	err := db.Table(tagDraftTable).Insert(ctx, db.Values{
		tagToken: hashTagKey(token), tagBinding: tagOwner(key), demoCatalogNameKey: label, tagExpires: now.Add(24 * time.Hour).Unix(),
	})
	return token, err
}

func draftQuery(key tags.Key, token string) *db.Query {
	return db.Table(tagDraftTable).WhereEq(tagToken, hashTagKey(token)).WhereEq(tagBinding, tagOwner(key))
}

func (postTagStore) Take(ctx context.Context, key tags.Key, token string) (string, error) {
	row, err := draftQuery(key, token).WhereGt(tagExpires, date.Now(ctx).Unix()).LockForUpdate().First[tagRow](ctx)
	if db.IsNotFound(err) {
		return "", resource.ErrForbidden
	}
	if err != nil {
		return "", err
	}
	n, err := draftQuery(key, token).Delete(ctx)
	if err != nil {
		return "", err
	}
	if n != 1 {
		return "", resource.ErrForbidden
	}
	return row.Name, nil
}

func (postTagStore) Discard(ctx context.Context, key tags.Key, token string) error {
	_, err := draftQuery(key, token).Delete(ctx)
	return err
}

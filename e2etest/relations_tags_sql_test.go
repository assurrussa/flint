package e2etest_test

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
	"github.com/assurrussa/flint/tags"
)

type rtTagPost struct {
	ID       int64        `db:"id,pk"`
	Title    string       `db:"title"`
	TitleEN  string       `db:"title_en"`
	Revision int64        `db:"revision"`
	Deleted  *time.Time   `db:"deleted_at"`
	Labels   []rtTagLabel `model:"belongs_to_many,table=rt_sql_post_labels,parent_column=post_id,related_column=label_id"`
}

func (rtTagPost) TableName() string { return "rt_sql_posts" }

type rtTagLabel struct {
	ID         int64  `db:"id,pk"`
	Name       string `db:"name"`
	Normalized string `db:"normalized"`
}

func (rtTagLabel) TableName() string { return "rt_sql_labels" }

type sqlTagStore struct{}

func (sqlTagStore) Authorize(context.Context, tags.Target) (string, error) {
	return "default", nil
}

func (sqlTagStore) Create(ctx context.Context, _ tags.Key, name string) (resource.Choice, error) {
	trimmed := strings.TrimSpace(name)
	norm := strings.ToLower(trimmed)
	if _, err := db.Table("rt_sql_labels").InsertOrIgnore(ctx, db.Values{
		"name": trimmed, "normalized": norm,
	}); err != nil {
		return resource.Choice{}, err
	}
	existing, err := db.Table("rt_sql_labels").WhereEq("normalized", norm).SharedLock().First[rtTagLabel](ctx)
	if err != nil {
		return resource.Choice{}, err
	}
	return resource.Choice{Value: strconv.FormatInt(existing.ID, 10), Label: existing.Name}, nil
}

func sqlDraftHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func (sqlTagStore) Keep(ctx context.Context, key tags.Key, name string) (string, error) {
	token := rand.Text()
	binding := sqlDraftHash(key.Actor + "\x00" + key.Partition + "\x00" + key.Scope + "\x00" + key.Field + "\x00" + key.Draft)
	if err := db.Table("rt_sql_tag_drafts").Insert(ctx, db.Values{
		"token_hash": sqlDraftHash(token),
		"binding":    binding,
		"name":       strings.TrimSpace(name),
		"expires_at": time.Now().Add(time.Hour).Unix(),
	}); err != nil {
		return "", err
	}
	return token, nil
}

func (sqlTagStore) Take(ctx context.Context, key tags.Key, token string) (string, error) {
	type draftRow struct {
		ID        int64  `db:"id"`
		Name      string `db:"name"`
		ExpiresAt int64  `db:"expires_at"`
	}
	binding := sqlDraftHash(key.Actor + "\x00" + key.Partition + "\x00" + key.Scope + "\x00" + key.Field + "\x00" + key.Draft)
	row, err := db.Table("rt_sql_tag_drafts").
		WhereEq("token_hash", sqlDraftHash(token)).
		WhereEq("binding", binding).
		First[draftRow](ctx)
	if err != nil {
		return "", resource.ErrForbidden
	}
	if _, err := db.Table("rt_sql_tag_drafts").WhereEq("id", row.ID).Delete(ctx); err != nil {
		return "", err
	}
	if row.ExpiresAt < time.Now().Unix() {
		return "", resource.ErrForbidden
	}
	return row.Name, nil
}

func (sqlTagStore) Discard(ctx context.Context, key tags.Key, token string) error {
	binding := sqlDraftHash(key.Actor + "\x00" + key.Partition + "\x00" + key.Scope + "\x00" + key.Field + "\x00" + key.Draft)
	_, err := db.Table("rt_sql_tag_drafts").
		WhereEq("token_hash", sqlDraftHash(token)).
		WhereEq("binding", binding).
		Delete(ctx)
	return err
}

func TestRelationsTagsSoftDeleteSQLDialects(t *testing.T) {
	t.Parallel()
	for _, target := range []struct {
		dialect string
		driver  db.Driver
		env     string
	}{
		{"sqlite", nil, ""},
		{"postgres", postgres.Driver, "FLINT_TEST_RELATIONS_TAGS_POSTGRES_URL"},
		{"mysql", mysql.Driver, "FLINT_TEST_RELATIONS_TAGS_MYSQL_URL"},
	} {
		t.Run(target.dialect, func(t *testing.T) {
			t.Parallel()
			dsn := ""
			if target.env != "" {
				dsn = os.Getenv(target.env)
				if dsn == "" {
					t.Skip("set " + target.env + " to a disposable empty database")
				}
			}
			checkRelationsTagsSoftDeleteSQL(t, target.driver, dsn)
		})
	}
}

func createRelTagsSchema(t *testing.T, ctx context.Context) {
	t.Helper()
	for _, table := range []string{"rt_sql_post_labels", "rt_sql_tag_drafts", "rt_sql_labels", "rt_sql_posts"} {
		if err := schema.DropIfExists(ctx, table); err != nil {
			t.Fatal(err)
		}
	}
	if err := schema.Create(ctx, "rt_sql_posts", func(b *schema.Blueprint) {
		b.ID()
		b.String("title")
		b.String("title_en").Default("")
		b.BigInteger("revision").Default(1)
		b.Timestamp("deleted_at").Nullable()
	}); err != nil {
		t.Fatal(err)
	}
	if err := schema.Create(ctx, "rt_sql_labels", func(b *schema.Blueprint) {
		b.ID()
		b.String("name")
		b.String("normalized").Unique()
	}); err != nil {
		t.Fatal(err)
	}
	if err := schema.Create(ctx, "rt_sql_post_labels", func(b *schema.Blueprint) {
		b.BigInteger("post_id")
		b.BigInteger("label_id")
		b.String("role").Default("tag")
		b.BigInteger("weight").Default(1)
		b.Unique("post_id", "label_id")
	}); err != nil {
		t.Fatal(err)
	}
	if err := schema.Create(ctx, "rt_sql_tag_drafts", func(b *schema.Blueprint) {
		b.ID()
		b.String("token_hash").Unique()
		b.String("binding")
		b.String("name")
		b.BigInteger("expires_at")
	}); err != nil {
		t.Fatal(err)
	}
}

func checkSQLTagPolicies(t *testing.T, ctx context.Context) string {
	t.Helper()
	storeImpl := sqlTagStore{}
	onEnter := tags.Policy{Mode: tags.OnEnter, Creator: storeImpl}
	session, err := onEnter.Open(ctx, tags.Target{Resource: "posts", Field: "labels"})
	if err != nil {
		t.Fatal(err)
	}
	labelName := "Catalog " + rand.Text()
	var results [2]resource.Choice
	var errs [2]error
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range 2 {
		wg.Go(func() {
			<-start
			errs[i] = db.Transaction(ctx, func(tx context.Context) error {
				choice, e := session.Apply(tx, tags.Request{Field: "labels", Name: labelName})
				results[i] = choice
				return e
			})
		})
	}
	close(start)
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || results[0].Value == "" || results[0].Value != results[1].Value {
		t.Fatalf("concurrent tag dedup failed: results=%+v errs=%v", results, errs)
	}
	tempPolicy := tags.Policy{Mode: tags.Temporary, Creator: storeImpl}
	tempSession, err := tempPolicy.Open(ctx, tags.Target{Resource: "posts", Field: "draftLabels"})
	if err != nil {
		t.Fatal(err)
	}
	draftKey := rand.Text()
	tempChoice, err := db.TransactionValue(ctx, func(tx context.Context) (resource.Choice, error) {
		return tempSession.Apply(tx, tags.Request{Field: "draftLabels", Draft: draftKey, Name: "Temp Label"})
	})
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := db.TransactionValue(ctx, func(tx context.Context) ([]string, error) {
		return tempPolicy.Resolve(tx, ctx, tags.Target{Resource: "posts", Field: "draftLabels"}, []string{tempChoice.Value}, true)
	})
	if err != nil || len(resolved) != 1 || resolved[0] == "" {
		t.Fatalf("temp tag resolve failed: %v, %v", resolved, err)
	}
	discardChoice, err := db.TransactionValue(ctx, func(tx context.Context) (resource.Choice, error) {
		return tempSession.Apply(tx, tags.Request{Field: "draftLabels", Draft: draftKey, Name: "Discard Me"})
	})
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimPrefix(discardChoice.Value, "~flint:temp:"+draftKey+":")
	if err := db.Transaction(ctx, func(tx context.Context) error {
		_, e := tempSession.Apply(tx, tags.Request{Field: "draftLabels", Draft: draftKey, Discard: token})
		return e
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.TransactionValue(ctx, func(tx context.Context) ([]string, error) {
		return tempPolicy.Resolve(tx, ctx, tags.Target{Resource: "posts", Field: "draftLabels"}, []string{discardChoice.Value}, true)
	}); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("discarded temp tag should fail resolve, got %v", err)
	}
	return results[0].Value
}

func checkRelationsTagsSoftDeleteSQL(t *testing.T, driver db.Driver, dsn string) {
	t.Helper()
	panel := flint.New(panelConfig())
	options := appearanceAppOptions(t, panel, "reltags_sql_")
	env := map[string]string{"SESSION_DRIVER": "memory"}
	if dsn == "" {
		env["DATABASE_URL"] = "sqlite:" + filepath.Join(t.TempDir(), "reltags.sqlite")
	} else {
		options.Drivers = []db.Driver{driver}
		env["DATABASE_URL"] = dsn
	}
	app := laraveltest.New(t, options, laraveltest.Env(env))
	app.Command("migrate --force").AssertSuccessful()
	ctx := flint.WithPrincipal(app.Context(), flint.Principal{Namespace: "e2e", Subject: "editor"})

	createRelTagsSchema(t, ctx)
	labelID := checkSQLTagPolicies(t, ctx)

	// 2. BelongsToMany PivotFields, Translations, and SoftDelete via laravelmodel.Compile.
	store, err := laravelmodel.Compile(resource.Definition[rtTagPost]{
		Key: "posts", Title: "Posts", SoftDelete: true, ForceDelete: true,
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("title", "Title", fields.Editable(), fields.Required()),
			fields.Text("title_en", "English title", fields.Editable(), fields.Column("title_en")),
		},
	}, laravelmodel.Options[rtTagPost]{
		Scope:     func(_ context.Context, q *model.Builder[rtTagPost]) *model.Builder[rtTagPost] { return q },
		Authorize: func(context.Context, resource.Operation, *rtTagPost) error { return nil },
		Relations: []laravelmodel.Relation[rtTagPost]{
			laravelmodel.BelongsToMany[rtTagPost](
				"labels", "Labels", "labels",
				func(_ context.Context, q *model.Builder[rtTagLabel]) *model.Builder[rtTagLabel] {
					return q.WhereGt("id", 0)
				},
				func(l rtTagLabel) string { return l.Name },
				fields.Editable(),
			).AllowAttach(func(context.Context, rtTagPost, rtTagLabel) error { return nil }).
				AllowDetach(func(context.Context, rtTagPost, rtTagLabel) error { return nil }).
				PivotFields(
					fields.Text("role", "Role", fields.Editable(), fields.Required()),
					fields.Integer("weight", "Weight", fields.Editable()),
				).Build(),
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	createMut := rawMutation(t, map[string]any{
		"title":    "Привет",
		"title_en": "Hello",
		"labels":   []string{labelID},
	})
	createMut.PivotValues = map[string]map[string]map[string]json.RawMessage{
		"labels": {
			labelID: {
				"role":   json.RawMessage(`"primary"`),
				"weight": json.RawMessage(`"5"`),
			},
		},
	}
	created, err := store.Create(ctx, createMut)
	if err != nil {
		t.Fatalf("create post with pivot failed: %v", err)
	}
	if created.Values["title_en"] != "Hello" {
		t.Fatalf("translation column not preserved: %+v", created.Values)
	}

	type pivotRow struct {
		Role   string `db:"role"`
		Weight int64  `db:"weight"`
	}
	pv, err := db.Table("rt_sql_post_labels").WhereEq("post_id", created.ID).First[pivotRow](ctx)
	if err != nil || pv.Role != "primary" || pv.Weight != 5 {
		t.Fatalf("pivot row = %+v, %v", pv, err)
	}

	if err := store.Delete(ctx, created.ID, created.Revision); err != nil {
		t.Fatalf("soft delete failed: %v", err)
	}
	active, err := store.List(ctx, resource.Query{Page: 1})
	if err != nil || len(active.Records) != 0 {
		t.Fatalf("expected 0 active records after soft delete, got %d, %v", len(active.Records), err)
	}
	onlyQuery := resource.Query{Page: 1, Filters: map[string]string{"deleted": string(resource.TrashedOnly)}}
	withQuery := resource.Query{Page: 1, Filters: map[string]string{"deleted": string(resource.TrashedWith)}}
	onlyTrashed, err := store.List(ctx, onlyQuery)
	if err != nil || len(onlyTrashed.Records) != 1 {
		t.Fatalf("expected 1 trashed record, got %d, %v", len(onlyTrashed.Records), err)
	}
	if err := store.Restore(ctx, created.ID, onlyTrashed.Records[0].Revision); err != nil {
		t.Fatalf("restore failed: %v", err)
	}
	withTrashed, err := store.List(ctx, withQuery)
	if err != nil || len(withTrashed.Records) != 1 {
		t.Fatalf("expected 1 restored record, got %d, %v", len(withTrashed.Records), err)
	}
	if err := store.Delete(ctx, created.ID, withTrashed.Records[0].Revision); err != nil {
		t.Fatalf("second soft delete failed: %v", err)
	}
	trashedAgain, err := store.List(ctx, onlyQuery)
	if err != nil || len(trashedAgain.Records) != 1 {
		t.Fatalf("expected 1 trashed record before force delete, got %d, %v", len(trashedAgain.Records), err)
	}
	fd, ok := store.(laravelmodel.ForceDeletable)
	if !ok {
		t.Fatal("expected ForceDeletable store")
	}
	if err := fd.ForceDelete(ctx, created.ID, trashedAgain.Records[0].Revision); err != nil {
		t.Fatalf("force delete failed: %v", err)
	}
	afterForce, err := store.List(ctx, withQuery)
	if err != nil || len(afterForce.Records) != 0 {
		t.Fatalf("expected 0 records after force delete, got %d, %v", len(afterForce.Records), err)
	}
}

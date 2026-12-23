package laravelmodel_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type article struct {
	ID       int64
	Name     string
	Broken   []comment    `model:"has_many,foreign_key=missing"`
	Comments []comment    `model:"has_many,scope=Published"`
	Tags     []articleTag `model:"belongs_to_many,table=post_tags,parent_column=post_id,related_column=tag_id"`
}
type comment struct {
	ID        int64
	ArticleID int64
	Body      string
	Hidden    bool
	Revision  int64
}

func (comment) Published(q *model.Builder[comment]) *model.Builder[comment] {
	return q.WhereEq("hidden", false)
}

type articleTag struct {
	ID    string
	Label string
}

type editorialAccess struct {
	denyWrite, denyList bool
	writes              int
}

func articleFixture(t *testing.T, queries *atomic.Int32) context.Context {
	t.Helper()
	if testing.Short() {
		t.Skip("full suite")
	}
	database, err := db.Open(db.Config{
		URL:      "sqlite:" + filepath.Join(t.TempDir(), "blog.sqlite"),
		Listener: func(context.Context, db.ExecutedQuery) { queries.Add(1) },
	}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	ctx := database.Context(t.Context())
	for _, sql := range []string{
		"CREATE TABLE articles (id INTEGER PRIMARY KEY, name TEXT)",
		"CREATE TABLE comments (id INTEGER PRIMARY KEY, article_id INTEGER, body TEXT, hidden BOOLEAN, revision INTEGER)",
		"CREATE TABLE article_tags (id TEXT PRIMARY KEY COLLATE NOCASE, label TEXT)",
		"CREATE TABLE post_tags (post_id INTEGER, tag_id TEXT, UNIQUE(post_id,tag_id))",
		"INSERT INTO articles VALUES (1,'Go'),(2,'Flint'),(3,'Hidden')",
		"INSERT INTO comments VALUES (1,1,'one',0,1),(2,2,'other',0,1),(3,1,'private',0,1),(4,1,'moderated',1,1)",
		"INSERT INTO article_tags VALUES ('A','alpha'),('B','beta'),('C','locked'),('D','private')",
	} {
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	return ctx
}

func articleResources(
	t *testing.T, access *editorialAccess, tabs ...laravelmodel.RelationManager[article],
) map[string]laravelmodel.Compiled {
	t.Helper()
	parent, err := laravelmodel.Compile(resource.Definition[article]{
		Key: "articles", Title: "Articles", Fields: []resource.Field{
			fields.Text("name", "Name"),
			fields.Text("comments.body", "Comments", fields.Searchable(), fields.Filterable()),
		},
	}, laravelmodel.Options[article]{
		Scope: func(_ context.Context, q *model.Builder[article]) *model.Builder[article] {
			return q.Where("id", "<", 3)
		},
		Authorize: func(_ context.Context, op resource.Operation, _ *article) error {
			if op != resource.List && access.denyWrite {
				return resource.ErrForbidden
			}
			return nil
		},
		RelationManagers: tabs,
	})
	if err != nil {
		t.Fatal(err)
	}
	child, err := laravelmodel.Compile(resource.Definition[comment]{
		Key: "comments", Title: "Comments", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Text("body", "Body", fields.Editable(), fields.Required(), fields.Searchable(), fields.Sortable()),
			fields.Boolean("hidden", "Hidden"),
		},
	}, laravelmodel.Options[comment]{
		Scope: func(_ context.Context, q *model.Builder[comment]) *model.Builder[comment] {
			return q.Where("body", "!=", "private").OrWhereEq("body", "other")
		},
		Authorize: func(_ context.Context, op resource.Operation, _ *comment) error {
			if op == resource.List && access.denyList {
				return resource.ErrForbidden
			}
			return nil
		},
		AfterWrite: func(_ context.Context, _ resource.Operation, row comment) error {
			if row.ArticleID != 1 {
				return fmt.Errorf("unexpected parent %d", row.ArticleID)
			}
			access.writes++
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	tags, err := laravelmodel.Compile(resource.Definition[articleTag]{
		Key: "tags", Title: "Tags", Fields: []resource.Field{fields.Text("label", "Label", fields.Searchable())},
	}, laravelmodel.Options[articleTag]{
		Scope: func(_ context.Context, q *model.Builder[articleTag]) *model.Builder[articleTag] {
			return q.Where("id", "!=", "D")
		},
		Authorize: func(_ context.Context, op resource.Operation, _ *articleTag) error {
			if op != resource.List {
				return resource.ErrForbidden
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return map[string]laravelmodel.Compiled{"articles": parent, "comments": child, "tags": tags}
}

func bindArticle(t *testing.T, access *editorialAccess, tab laravelmodel.RelationManager[article]) laravelmodel.Compiled {
	t.Helper()
	resources := articleResources(t, access, tab)
	if err := laravelmodel.BindManagers(resources); err != nil {
		t.Fatal(err)
	}
	return resources["articles"]
}

func TestManagerValidatesCatalogAtStartup(t *testing.T) {
	t.Parallel()
	comments := laravelmodel.Related[article, comment]("comments", "comments")
	tags := laravelmodel.Related[article, articleTag]("tags", "tags")
	for _, bad := range []laravelmodel.RelationManager[article]{
		nil, (*laravelmodel.Collection[article, comment])(nil),
		laravelmodel.Related[article, comment]("broken", "comments"),
		comments.Columns("missing"), comments.Columns("body", "body"), tags.AllowEdit(), tags.AllowAttach(nil),
		laravelmodel.Related[article, comment]("comments", "unknown"), laravelmodel.Related[article, articleTag]("comments", "tags"),
		laravelmodel.Related[article, comment]("not_a_relation", "comments"),
	} {
		err := laravelmodel.BindManagers(articleResources(t, new(editorialAccess), bad))
		if err == nil || !strings.Contains(err.Error(), "articles") {
			t.Errorf("invalid tab %+v returned %v", bad, err)
		}
	}
	if err := laravelmodel.BindManagers(articleResources(t, new(editorialAccess), comments, comments)); err == nil {
		t.Error("duplicate tab accepted")
	}
}

func TestManagerRejectsConditionalParentOnCreate(t *testing.T) {
	t.Parallel()
	comments := laravelmodel.Related[article, comment]("comments", "comments")
	when := &resource.When{Field: "body", Equals: "visible"}
	for _, rule := range []resource.FieldRules{{VisibleWhen: when}, {EditableWhen: when}, {RequiredWhen: when}} {
		child, err := laravelmodel.Compile(resource.Definition[comment]{
			Key: "comments", Title: "Comments", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
			Fields: []resource.Field{
				fields.Integer("article_id", "Article", fields.Editable()),
				fields.Text("body", "Body", fields.Editable()),
			},
			Presentation: resource.Presentation{Rules: map[string]resource.FieldRules{"article_id": rule}},
		}, laravelmodel.Options[comment]{
			Scope:     func(_ context.Context, q *model.Builder[comment]) *model.Builder[comment] { return q },
			Authorize: func(context.Context, resource.Operation, *comment) error { return nil },
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, create := range []bool{false, true} {
			tab := comments.AllowEdit()
			if create {
				tab = tab.AllowCreate()
			}
			resources := articleResources(t, new(editorialAccess), tab)
			resources["comments"] = child
			err := laravelmodel.BindManagers(resources)
			if create && rule.RequiredWhen == nil {
				if err == nil || !strings.Contains(err.Error(), "article_id") {
					t.Fatalf("conditional nested parent: %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestArticleManagerScopesCountsAndPages(t *testing.T) {
	t.Parallel()
	var queries atomic.Int32
	ctx := articleFixture(t, &queries)
	access := new(editorialAccess)
	source := bindArticle(t, access, laravelmodel.Related[article, comment]("comments", "comments").Columns("body"))
	mgrs := asCap[laravelmodel.ManagerHost](t, source)
	tab := mgrs.Managers()[0]
	info, err := mgrs.DescribeManagers(ctx, "1")
	item := info["comments"]
	if err != nil || item.Count == nil || *item.Count != 1 || item.CanCreate || item.Title != "Comments" {
		t.Fatalf("tab: %+v, %v", info, err)
	}
	if _, err := tab.Create(ctx, "1", resource.Mutation{}); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("read only: %v", err)
	}
	if _, err := tab.List(ctx, "3", resource.Query{}, false); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("parent: %v", err)
	}
	if _, err := db.Exec(ctx, `WITH RECURSIVE batch(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM batch WHERE n < 350)
 INSERT INTO comments(article_id,body,hidden,revision) SELECT 1,printf('reply %03d',n),0,1 FROM batch`); err != nil {
		t.Fatal(err)
	}
	queries.Store(0)
	page, err := tab.List(ctx, "1", resource.Query{
		Page: 2, PageSize: 25, Filters: map[string]string{"search": "reply"},
		Sort: resource.Sort{Key: "body", Direction: resource.Descending},
	}, false)
	if err != nil || page.Total != 350 || len(page.Records) != 25 || len(page.Records[0].Values) != 1 ||
		page.Records[0].Values["body"] != "reply 325" || page.Records[0].CanUpdate || queries.Load() > 3 {
		t.Fatalf("page: %+v, %v (%d queries)", page, err, queries.Load())
	}
	checkArticleSummaries(t, ctx, source)
	access.denyList = true
	info, err = mgrs.DescribeManagers(ctx, "1")
	if err != nil || len(info) != 0 {
		t.Fatalf("forbidden tab: %+v, %v", info, err)
	}
	if _, err := tab.List(ctx, "1", resource.Query{}, false); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("list: %v", err)
	}
}

func checkArticleSummaries(t *testing.T, ctx context.Context, source laravelmodel.Compiled) {
	t.Helper()
	page, err := source.List(ctx, resource.Query{})
	if err != nil || len(page.Records) != 2 {
		t.Fatalf("articles: %+v, %v", page, err)
	}
	labels := map[string]string{}
	for _, record := range page.Records {
		labels[record.ID], _ = record.Values["comments.body"].(string)
	}
	if strings.Count(labels["1"], ", ") != 49 || !strings.HasSuffix(labels["1"], "reply 049…") || labels["2"] != "other" {
		t.Fatalf("per-parent summary limit: %v", labels)
	}
	for _, key := range []string{"search", "comments.body"} {
		page, err := source.List(ctx, resource.Query{Filters: map[string]string{key: "reply 350"}})
		if err != nil || len(page.Records) != 1 || page.Records[0].ID != "1" {
			t.Fatalf("%s beyond the summary: %+v, %v", key, page, err)
		}
	}
}

func TestArticleManagerChildUsesResourceLifecycle(t *testing.T) {
	t.Parallel()
	ctx := articleFixture(t, new(atomic.Int32))
	access := new(editorialAccess)
	source := bindArticle(t, access, laravelmodel.Related[article, comment]("comments", "comments").AllowCreate().AllowEdit())
	tab := asCap[laravelmodel.ManagerHost](t, source).Managers()[0]
	for _, id := range []string{"2", "3", "4"} {
		if _, err := tab.Form(ctx, "1", id); !errors.Is(err, resource.ErrNotFound) {
			t.Errorf("unavailable child %s: %v", id, err)
		}
	}
	mutation := resource.Mutation{Values: map[string]json.RawMessage{"body": json.RawMessage(`"initial"`)}}
	row, err := tab.Create(ctx, "1", mutation)
	if err != nil || row.Revision != "1" || access.writes != 1 {
		t.Fatalf("child: %+v %v", row, err)
	}
	mutation.Revision = "1"
	mutation.Values["body"] = json.RawMessage(`"edited"`)
	edited, err := tab.Update(ctx, "1", row.ID, mutation)
	if err != nil || !edited.Changed || edited.Record.Revision != "2" || access.writes != 2 {
		t.Fatalf("edit: %+v %v", edited, err)
	}
	var conflict *resource.ConflictError
	if _, err := tab.Update(ctx, "1", row.ID, mutation); !errors.As(err, &conflict) {
		t.Fatalf("stale edit: %v", err)
	}
	access.denyWrite = true
	if _, err := tab.Form(ctx, "1", row.ID); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("revoked: %v", err)
	}
	access.denyWrite = false
	if _, err := db.Exec(ctx, "UPDATE comments SET article_id=2 WHERE id=?", row.ID); err != nil {
		t.Fatal(err)
	}
	mutation.Revision = "2"
	if _, err := tab.Update(ctx, "1", row.ID, mutation); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("moved child: %v", err)
	}
}

func allowTag(_ context.Context, _ article, tag articleTag) error {
	if tag.Label == "locked" {
		return resource.ErrForbidden
	}
	return nil
}

func TestArticleManagerAttachIsAtomicAndScoped(t *testing.T) {
	t.Parallel()
	ctx := articleFixture(t, new(atomic.Int32))
	source := bindArticle(t, new(editorialAccess), laravelmodel.Related[article, articleTag]("tags", "tags").
		AllowAttach(allowTag).AllowDetach(allowTag))
	tab := asCap[laravelmodel.ManagerHost](t, source).Managers()[0]
	if err := tab.Attach(ctx, "1", []string{"A", "C"}); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("locked tag: %v", err)
	}
	for _, id := range []string{"a", "D"} {
		if err := tab.Attach(ctx, "1", []string{id}); !errors.Is(err, resource.ErrNotFound) {
			t.Fatalf("invalid tag %q: %v", id, err)
		}
	}
	page, err := tab.List(ctx, "1", resource.Query{}, true)
	if err != nil || page.Total != 3 || !page.CanAttach["A"] || page.CanAttach["C"] {
		t.Fatalf("candidates: %+v %v", page, err)
	}
	if err := tab.Attach(ctx, "1", []string{"A", "A", "B"}); err != nil {
		t.Fatal(err)
	}
	if err := tab.Attach(ctx, "1", []string{"A"}); err == nil {
		t.Fatal("reattached an existing tag")
	}
	if err := tab.Detach(ctx, "2", "A"); !errors.Is(err, resource.ErrNotFound) {
		t.Fatalf("wrong parent: %v", err)
	}
	if err := tab.Detach(ctx, "1", "A"); err != nil {
		t.Fatal(err)
	}
	page, err = tab.List(ctx, "1", resource.Query{}, false)
	if err != nil || page.Total != 1 || !page.CanDetach["B"] {
		t.Fatalf("after detach: %+v %v", page, err)
	}
	if _, err := model.Query[articleTag]().Find(ctx, "A"); err != nil {
		t.Fatalf("detached tag: %v", err)
	}
}

func TestArticleManagerConcurrentAttach(t *testing.T) {
	t.Parallel()
	ctx := articleFixture(t, new(atomic.Int32))
	source := bindArticle(t, new(editorialAccess), laravelmodel.Related[article, articleTag]("tags", "tags").
		AllowAttach(allowTag))
	tab := asCap[laravelmodel.ManagerHost](t, source).Managers()[0]
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			results <- tab.Attach(ctx, "1", []string{"A"})
		}()
	}
	close(start)
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, resource.ErrNotFound) {
		t.Fatalf("concurrent attach: %v / %v", first, second)
	}
	page, err := tab.List(ctx, "1", resource.Query{}, false)
	if err != nil || page.Total != 1 || page.Records[0].ID != "A" {
		t.Fatalf("links after concurrent requests: %+v, %v", page, err)
	}
}

func TestManagerLimitsParentLabelsAndSearchToVisibleRows(t *testing.T) {
	t.Parallel()
	ctx := articleFixture(t, new(atomic.Int32))
	access := new(editorialAccess)
	source := bindArticle(t, access, laravelmodel.Related[article, comment]("comments", "comments"))
	for _, test := range []struct {
		deny      bool
		want      string
		forbidden string
	}{{false, "one", "private"}, {true, "", "one"}} {
		access.denyList = test.deny
		detail, err := source.ReadRecord(ctx, "1")
		if err != nil || detail.Values["comments.body"] != test.want {
			t.Fatalf("detail labels: %+v %v", detail, err)
		}
		for _, key := range []string{"search", "comments.body"} {
			result, err := source.List(ctx, resource.Query{Filters: map[string]string{key: test.forbidden}})
			if err != nil || result.Total != 0 {
				t.Fatalf("scoped %s: %+v %v", key, result, err)
			}
		}
	}
}

package crud_test

import (
	"context"
	"encoding/base64"
	"net/http"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type articleTeam struct {
	ID       int64
	Name     string
	Revision int64
	Articles []article `model:"has_many,foreign_key=team_id"`
	Topics   []topic   `model:"belongs_to_many,table=team_topics,parent_column=team_id,related_column=topic_id"`
}

type topic struct {
	ID   int64
	Name string
}

type relationAccess struct {
	readOnly, hideArticles bool
}

func (*relationAccess) Load(context.Context) (flint.AccessSnapshot, error) {
	actor := articleEditor()
	return flint.AccessSnapshot{
		Generation: 1, Members: []flint.Principal{actor}, Superusers: []flint.Principal{actor},
		Roles: []flint.AccessRole{{
			ID: "articles", Name: "Articles",
			Permissions: []string{
				flint.ResourcePermission("teams", resource.List), flint.ResourcePermission("teams", resource.Update),
				flint.ResourcePermission("articles", resource.List), flint.ResourcePermission("articles", resource.Update),
				flint.ResourcePermission("articles", resource.Create),
			},
		}},
	}, nil
}

func managedArticles(t *testing.T, access *relationAccess) *laraveltest.Client {
	t.Helper()
	version := flint.Concurrency{RevisionColumn: "revision"}
	check := func(_ context.Context, _ articleTeam, item topic) error {
		if item.ID == 3 {
			return resource.ErrForbidden
		}
		return nil
	}
	parent := flint.Model(flint.Resource[articleTeam]{
		Key: "teams", Title: "Teams", Concurrency: version,
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Editable()),
			fields.Text("topics.name", "Topics"),
		},
	}, flint.ModelOptions[articleTeam]{
		Scope: func(_ context.Context, q *model.Builder[articleTeam]) *model.Builder[articleTeam] {
			return q.Where("id", "!=", 2)
		},
		Authorize: func(_ context.Context, op resource.Operation, _ *articleTeam) error {
			if access.readOnly && op == resource.Update {
				return resource.ErrForbidden
			}
			return nil
		},
		RelationManagers: []flint.RelationManager[articleTeam]{
			flint.Related[articleTeam, article]("articles", "articles").Columns("name").AllowCreate().AllowEdit(),
			flint.Related[articleTeam, topic]("topics", "topics").WithCount(false).AllowAttach(check).AllowDetach(check),
		},
	})
	child := flint.Model(flint.Resource[article]{
		Key: "articles", Title: "Articles", Concurrency: version,
		Fields: []flint.Field{
			fields.Integer("team_id", "Team", fields.Editable(), fields.Required()),
			fields.Text("name", "Name", fields.Editable(), fields.Required(), fields.Searchable(), fields.Sortable()),
			fields.Boolean("active", "Active", fields.Filterable()),
		},
	}, flint.ModelOptions[article]{
		Scope: func(_ context.Context, q *model.Builder[article]) *model.Builder[article] { return q },
		Authorize: func(_ context.Context, op resource.Operation, _ *article) error {
			if access.hideArticles && op == resource.List {
				return resource.ErrForbidden
			}
			return nil
		},
	})
	topics := flint.Model(flint.Resource[topic]{
		Key: "topics", Title: "Topics", Fields: []flint.Field{fields.Text("name", "Name")},
	}, flint.ModelOptions[topic]{
		Scope:     func(_ context.Context, q *model.Builder[topic]) *model.Builder[topic] { return q },
		Authorize: func(context.Context, resource.Operation, *topic) error { return nil },
	})
	client := articlePanelClient(t, &flint.AccessConfig{Source: access}, flint.CRUD(parent, child, topics), flint.RolePreview())
	panel := flint.From(client.Context())
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := panel.Access().WaitReady(ctx); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		"CREATE TABLE article_teams (id INTEGER PRIMARY KEY, name TEXT, revision INTEGER)",
		"CREATE TABLE topics (id INTEGER PRIMARY KEY, name TEXT)",
		"CREATE TABLE team_topics (team_id INTEGER, topic_id INTEGER, UNIQUE(team_id, topic_id))",
		"INSERT INTO article_teams VALUES (1, 'Press', 1), (2, 'Other', 1)",
		"INSERT INTO topics VALUES (1, 'Travel'), (2, 'Sport'), (3, 'Locked')",
		"INSERT INTO team_topics VALUES (1, 1)",
		"INSERT INTO articles (id, team_id, name, active, revision) VALUES (1, 1, 'Local', true, 1), (2, 2, 'Other', true, 1)",
	} {
		if _, err := db.Exec(client.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	return client
}

func TestRelationTabsFollowRolePreview(t *testing.T) {
	c := managedArticles(t, &relationAccess{})
	base := "/office/access/preview/view/articles/" + base64.RawURLEncoding.EncodeToString([]byte("/office"))
	tabs := base + "/teams/1/relations"
	c.Get(base+"/teams").AssertOK().AssertProp("rows.0.relationsUrl", tabs)
	c.GetJSON(tabs).AssertOK().AssertJSONPath("relations.0.url", tabs+"/articles").
		AssertJSONMissingPath("relations.0.createUrl").AssertJSONMissingPath("relations.1")
	c.GetJSON(tabs+"/articles").AssertOK().AssertJSONPath("rows.0.values.name", "Local").
		AssertJSONMissingPath("rows.0.editUrl")
	c.GetJSON(tabs + "/topics").AssertStatus(http.StatusForbidden)
	c.PostJSON(tabs+"/articles/records", map[string]any{"values": map[string]string{"name": "Refused"}}).
		AssertStatus(http.StatusForbidden)
	c.GetJSON("/office/teams/1/relations").AssertOK().AssertJSONPath("relations.0.count", 1)
}

func TestRelationFormsShareCRUDAndRetainParent(t *testing.T) {
	const parent = "/office/teams"
	const tabs = parent + "/1/relations"
	const articles = tabs + "/articles"
	const records = articles + "/records"
	access := &relationAccess{}
	c := managedArticles(t, access)
	c.Get(parent).AssertOK().AssertProp("rows.0.relationsUrl", tabs)
	c.Get(parent+"/1/edit").AssertOK().AssertProp("relationsUrl", tabs)
	c.Get(parent+"/create").AssertOK().AssertProp("hasRelations", true)
	c.PostJSON(parent+"?continue=edit", map[string]any{"values": map[string]string{"name": "New"}}).
		AssertOK().AssertJSONPath("location", parent+"/3/edit")
	c.GetJSON(tabs).AssertOK().AssertJSONPath("relations.0.url", articles).AssertJSONPath("relations.0.count", 1).
		AssertJSONPath("relations.0.createUrl", articles+"/create").AssertJSONMissingPath("values")
	c.GetJSON(articles+"?filter.active=true&filter.search=Local&sort=name").AssertOK().
		AssertJSONPath("total", 1).AssertJSONPath("rows.0.editUrl", records+"/1/edit").
		AssertJSONPath("rows.0.values.name", "Local").AssertJSONMissingPath("rows.0.values.team_id").
		AssertJSONMissingPath("rows.0.values.active").AssertJSONMissingPath("rows.0.deleteUrl")
	c.GetJSON(articles+"/create").AssertOK().AssertJSONPath("submitUrl", records).
		AssertJSONPath("resource.fields.0.key", "name").AssertJSONMissingPath("hasRelations")
	c.GetJSON(records+"/1/edit").AssertOK().AssertJSONMissingPath("record.values.team_id").
		AssertJSONMissingPath("deleteUrl").AssertJSONPath("submitUrl", records+"/1")
	c.GetJSON(records + "/2/edit").AssertStatus(http.StatusNotFound)
	c.GetJSON(parent + "/2/relations").AssertStatus(http.StatusNotFound)
	c.GetJSON(tabs + "/unknown").AssertStatus(http.StatusNotFound)
	c.PostJSON(records, map[string]any{"values": map[string]string{"team_id": "2", "name": "Bad"}}).
		AssertStatus(http.StatusForbidden)
	c.PostJSON(records, map[string]any{"values": map[string]string{"name": ""}}).
		AssertStatus(http.StatusUnprocessableEntity)
	c.PostJSON(records, map[string]any{"values": map[string]string{"name": "New article"}}).
		AssertOK().AssertJSONPath("saved", true).AssertJSONMissingPath("location")
	change := map[string]any{"revision": "1", "values": map[string]string{"name": "Updated"}}
	c.PatchJSON(records+"/1", change).AssertOK().AssertJSONPath("saved", true)
	c.PatchJSON(records+"/1", change).AssertStatus(http.StatusConflict).
		AssertJSONPath("record.revision", "2").AssertJSONMissingPath("record.values.team_id")
	c.GetJSON(tabs).AssertOK().AssertJSONPath("relations.0.count", 2)
	c.Get(parent+"/1/edit").AssertOK().AssertProp("record.revision", "1")

	access.readOnly = true
	c.GetJSON(tabs).AssertOK().AssertJSONMissingPath("relations.0.createUrl")
	c.GetJSON(articles).AssertOK().AssertJSONMissingPath("rows.0.editUrl")
	c.GetJSON(articles + "/create").AssertStatus(http.StatusForbidden)
	c.PatchJSON(records+"/1", change).AssertStatus(http.StatusForbidden)
	access.hideArticles = true
	c.GetJSON(tabs).AssertOK().AssertJSONPath("relations.0.key", "topics").AssertJSONMissingPath("relations.1")
	c.GetJSON(articles).AssertStatus(http.StatusForbidden)
}

func TestRelationLinksRequireAuthorizedPairs(t *testing.T) {
	const tabs = "/office/teams/1/relations"
	const topics = tabs + "/topics"
	const records = topics + "/records"
	access := &relationAccess{}
	c := managedArticles(t, access)
	c.GetJSON(tabs).AssertOK().AssertJSONMissingPath("relations.1.count").
		AssertJSONPath("relations.1.candidatesUrl", topics+"/candidates").AssertJSONPath("relations.1.attachUrl", topics+"/attach")
	c.GetJSON(topics).AssertOK().AssertJSONPath("rows.0.detachUrl", records+"/1").
		AssertJSONMissingPath("rows.0.editUrl")
	c.GetJSON(topics+"/candidates").AssertOK().AssertJSONPath("total", 2).AssertJSONPath("rows.0.id", "2").
		AssertJSONPath("rows.0.canAttach", true).AssertJSONMissingPath("rows.1.canAttach")
	c.PostJSON(topics+"/attach", map[string][]string{"ids": {"2", "3"}}).AssertStatus(http.StatusForbidden)
	c.GetJSON(topics).AssertOK().AssertJSONPath("total", 1)
	c.PostJSON(topics+"/attach", map[string][]string{"ids": {"2"}}).AssertOK().AssertJSONPath("saved", true)
	c.GetJSON(topics).AssertOK().AssertJSONPath("total", 2)
	c.DeleteJSON(records+"/1").AssertOK().AssertJSONPath("saved", true)
	c.GetJSON(tabs + "?refresh=1").AssertOK().AssertJSONMissingPath("values.name").AssertSee("Sport")
	c.Get("/office/topics").AssertOK().AssertProp("total", 3)
	access.readOnly = true
	c.GetJSON(tabs).AssertOK().AssertJSONMissingPath("relations.1.attachUrl")
	c.GetJSON(topics).AssertOK().AssertJSONMissingPath("rows.0.detachUrl")
	c.DeleteJSON(records + "/2").AssertStatus(http.StatusForbidden)
	c.GetJSON(topics + "/candidates").AssertStatus(http.StatusForbidden)
}

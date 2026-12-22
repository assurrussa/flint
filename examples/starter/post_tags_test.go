package main_test

import (
	"crypto/rand"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/webtest"

	"github.com/assurrussa/flint/form"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/tags"
)

func postFieldPath(t *testing.T, page *webtest.Response, key string) string {
	t.Helper()
	for i, field := range page.Prop[[]form.Field]("form.fields") {
		if field.Key == key {
			return "form.fields." + strconv.Itoa(i)
		}
	}
	t.Fatalf("missing personal post field %q", key)
	return ""
}

func TestPersonalPostTags(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres", "mysql"} {
		t.Run(dialect, func(t *testing.T) {
			const list = "/office/posts"
			const endpoint = list + "/tags"
			app := postsPanel(t, dialect)
			editor := app.WithHeader("X-Test-Viewer", "editor")
			colleague := app.WithHeader("X-Test-Viewer", "colleague")
			chooser := app.WithHeader("X-Test-Viewer", "chooser")
			creator := app.WithHeader("X-Test-Viewer", "creator")
			writer := app.WithHeader("X-Test-Viewer", "author")
			writer.Get(endpoint).AssertForbidden()
			basic := writer.Get(list+"/create").AssertOK().AssertPropCount("form.fields", 3)
			basic.AssertProp(postFieldPath(t, basic, "summary")+".maxLength", 300)
			selectOnly := chooser.Get(list + "/create").AssertOK()
			for _, key := range []string{"tags", "instantTags", "draftTags"} {
				selectOnly.AssertPropMissing(postFieldPath(t, selectOnly, key) + ".tagCreate")
			}
			page := editor.Get(list + "/create").AssertOK()
			instantPath := postFieldPath(t, page, "instantTags") + ".tagCreate"
			temporaryPath := postFieldPath(t, page, "draftTags") + ".tagCreate"
			page.AssertProp(postFieldPath(t, page, "tags")+".tagCreate.mode", "save").
				AssertProp(instantPath+".mode", "enter").AssertProp(temporaryPath+".mode", "temporary").
				AssertProp(instantPath+".url", endpoint)
			draft := page.Prop[string](temporaryPath + ".draft")
			submit := func(field, id string) map[string]any {
				return map[string]any{"title": "Draft " + rand.Text(), "body": "A post", field: []string{id}}
			}
			label := "Catalog " + rand.Text()
			req := tags.Request{Field: "instantTags", Name: label}
			chooser.PostJSON(endpoint, req).AssertForbidden()
			var attempts [2]*webtest.Response
			var workers sync.WaitGroup
			start := make(chan struct{})
			workers.Go(func() { <-start; attempts[0] = editor.PostJSON(endpoint, req) })
			workers.Go(func() { <-start; attempts[1] = colleague.PostJSON(endpoint, req) })
			close(start)
			workers.Wait()
			instant := attempts[0].AssertOK().JSON[resource.Choice]()
			attempts[1].AssertOK().AssertJSONPath("value", instant.Value)
			if instant.Value == "" || instant.Label != label {
				t.Fatal(instant)
			}
			req.Name = " " + strings.ToUpper(label) + " "
			colleague.PostJSON(endpoint, req).AssertOK().AssertJSONPath("value", instant.Value)
			creator.PostJSON(list, submit("instantTags", instant.Value)).AssertForbidden()
			chooser.PostJSON(list, submit("instantTags", instant.Value)).AssertNoContent()
			chooser.PostJSON(list, submit("tags", "~flint:new:Denied")).AssertForbidden()
			writer.PostJSON(list, submit("tags", instant.Value)).AssertForbidden()
			hidden := "Hidden " + rand.Text()
			req = tags.Request{Field: "draftTags", Draft: draft, Name: hidden}
			temp := editor.PostJSON(endpoint, req).AssertOK().JSON[resource.Choice]()
			if !strings.HasPrefix(temp.Value, "~flint:temp:"+draft+":") {
				t.Fatal("missing private token")
			}
			colleague.PostJSON(list, submit("draftTags", temp.Value)).AssertForbidden()
			editor.PostJSON(list, submit("draftTags", strings.Replace(temp.Value, draft, rand.Text(), 1))).AssertForbidden()
			editor.PostJSON(list, submit("tags", temp.Value)).AssertStatus(http.StatusUnprocessableEntity)
			pending := "Winter " + rand.Text()
			attempt := submit("tags", "~flint:new:"+pending)
			attempt["draftTags"] = []string{temp.Value, "99999999"}
			editor.PostJSON(list, attempt).AssertStatus(http.StatusUnprocessableEntity)
			app.AssertDatabaseMissing("personal_tags", db.Values{"name": hidden})
			app.AssertDatabaseMissing("personal_tags", db.Values{"name": pending})
			app.AssertDatabaseMissing("personal_posts", db.Values{"title": attempt["title"]})
			attempt["draftTags"] = []string{temp.Value}
			attempt["instantTags"] = []string{instant.Value}
			editor.PostJSON(list, attempt).AssertNoContent()
			editor.PostJSON(list, attempt).AssertForbidden()
			post := list + "/" + editor.Get(list).AssertOK().Prop[string]("grid.rows.0.id")
			edit := editor.Get(post+"/edit").AssertOK().AssertPropCount("form.values.tags", 1).
				AssertPropCount("form.values.draftTags", 1).AssertProp("form.values.instantTags.0", instant.Value)
			temporaryPath = postFieldPath(t, edit, "draftTags") + ".tagCreate"
			edit.AssertProp(temporaryPath+".url", post+"/tags")
			colleague.PostJSON(post+"/tags", req).AssertNotFound()
			req.Draft = edit.Prop[string](temporaryPath + ".draft")
			req.Name = "Lost " + rand.Text()
			expired := editor.PostJSON(post+"/tags", req).AssertOK().JSON[resource.Choice]()
			editor.PostJSON(list, submit("draftTags", expired.Value)).AssertForbidden()
			expiry := db.Values{"expires_at": time.Now().Add(-time.Minute).Unix()}
			if _, err := db.Table("personal_tag_drafts").WhereEq("name", expired.Label).Update(app.Context(), expiry); err != nil {
				t.Fatal(err)
			}
			update := submit("draftTags", expired.Value)
			update["revision"] = "1"
			editor.PatchJSON(post, update).AssertForbidden()
			update["draftTags"] = []string{}
			editor.PatchJSON(post, update).AssertNoContent()
			editor.Get(post+"/edit").AssertPropCount("form.values.draftTags", 0).AssertPropCount("form.values.tags", 1)
			privateName := "Cancel " + rand.Text()
			req.Name = privateName
			cancel := editor.PostJSON(post+"/tags", req).AssertOK().JSON[resource.Choice]()
			// A lost discard request cannot leave an expired label usable or visible.
			app.AssertDatabaseMissing("personal_tag_drafts", db.Values{"name": expired.Label})
			app.AssertDatabaseMissing("personal_tags", db.Values{"name": expired.Label})
			token := strings.TrimPrefix(cancel.Value, "~flint:temp:"+req.Draft+":")
			editor.PostJSON(post+"/tags", tags.Request{Field: req.Field, Draft: req.Draft, Discard: token}).AssertOK()
			app.AssertDatabaseMissing("personal_tag_drafts", db.Values{"name": privateName})
			app.AssertDatabaseMissing("personal_tags", db.Values{"name": privateName})
		})
	}
}

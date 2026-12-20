// Package office demonstrates read-only sample data and a host-provided create handler.
package office

import (
	"net/http"
	"strings"

	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/dashboard"
	"github.com/assurrussa/flint/form"
)

// Report adds one read-only page. Use Posts instead to include the writing tools.
func Report(canRead func(*web.Request) error) flint.Module {
	return flint.Module{
		ID: "office.posts",
		Routes: flint.Routes{
			flint.GetGrid("/posts", func(r *web.Request) *web.Response {
				return flint.RenderGrid(r, postGrid())
			}).Menu("posts", "Posts").Policy(canRead),
		},
	}
}

func Posts(create web.Handler, canPublish func(*web.Request) error) flint.Module {
	return flint.Module{
		ID: "office.posts",
		Routes: flint.Prefix("/posts",
			flint.GetGrid("/", index).Menu("posts", "Posts").Icon("document"),
			flint.GetForm("/create", newPost).Child("posts", "posts.new", "New post"),
			flint.Post("/", create),
		).Policy(canPublish),
		Widgets:         postWidgets(canPublish),
		SearchProviders: []flint.SearchProvider{postSearch(canPublish)},
	}
}

func index(r *web.Request) *web.Response {
	grid := postGrid()
	grid.Links = []flint.GridAction{{Key: "new", Label: "New post", Path: "/posts/create"}}
	return flint.RenderGrid(r, grid)
}

func postGrid() flint.Grid {
	return flint.Grid{
		Columns: []flint.GridColumn{{Key: "title", Label: "Title"}},
		Rows: []flint.GridRow{
			{ID: "42", Values: map[string]any{"title": "A weekend by the coast"}},
		},
	}
}

func newPost(r *web.Request) *web.Response {
	return flint.RenderForm(r, http.MethodPost, "/posts", form.Form{
		Fields: []form.Field{
			form.Text("title", "Title"),
			form.Textarea("body", "Body"),
		},
		Submit:  "Create post",
		Success: "Post created.",
	})
}

func postWidgets(canPublish func(*web.Request) error) []flint.DashboardWidget {
	return []flint.DashboardWidget{
		dashboard.Actions("writing", "Writing").Items(
			dashboard.Link("posts", "All posts"),
		),
		dashboard.Metric("weekly-goal", "Weekly target").Authorize(canPublish).
			Value(func(_ *web.Request) (string, error) {
				return "3", nil
			}),
	}
}

func postSearch(canPublish func(*web.Request) error) flint.SearchProvider {
	return func(r *web.Request, query string) ([]flint.SearchItem, error) {
		if err := canPublish(r); err != nil {
			return nil, err
		}
		const title = "New post"
		if !strings.Contains(strings.ToLower(title), strings.ToLower(query)) {
			return nil, nil
		}
		return []flint.SearchItem{{
			ID: "posts.new", Title: title, Group: "Writing",
			URL: flint.PanelURL(r, "/posts/create"),
		}}, nil
	}
}

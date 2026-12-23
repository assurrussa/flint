package main

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"example.test/flint-consumer/database/seeders"
	"example.test/flint-consumer/models"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/inbox"
	"github.com/assurrussa/flint/resource"
)

// Review is an ordinary host model. Its team ID never reaches the browser.
type Review struct {
	ID        int64
	TeamID    int64
	Author    string
	Title     string
	Body      string
	Published bool
}

func createReviews(ctx context.Context) error {
	return schema.Create(ctx, "reviews", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("team_id")
		table.String("author")
		table.String("title")
		table.Text("body")
		table.Boolean("published")
	})
}

func seedReviews(ctx context.Context) error {
	for _, row := range []Review{
		{TeamID: 1, Author: "Alex Rivera", Title: "A quiet workspace", Body: "Light, spacious, and quiet even at lunchtime."},
		{TeamID: 1, Author: "Nina Park", Title: "Great coffee", Body: "The single origin espresso was my favorite."},
		{TeamID: 2, Author: "Sam Lee", Title: "Private team review", Body: "Another team's submission."},
	} {
		if err := model.Create(ctx, &row); err != nil {
			return err
		}
	}
	return nil
}

func canModerate(r *web.Request) error {
	user := auth.User[models.User](r)
	if user == nil || user.Email != seeders.DemoEmail {
		return resource.ErrForbidden
	}
	return nil
}

func teamReviews(r *web.Request) *model.Builder[Review] {
	return model.Query[Review]().WhereEq("team_id", auth.User[models.User](r).TeamID)
}

func reviewBadge(r *web.Request, destination string) flint.NavigationBadge {
	if destination != "reviews" || canModerate(r) != nil {
		return flint.NavigationBadge{}
	}
	pending, err := teamReviews(r).WhereEq("published", false).Count(r)
	if err != nil {
		return flint.NavigationBadge{}
	}
	return flint.NavigationBadge{Count: pending, Tone: "primary"}
}

type reviewView struct {
	Author     string `json:"author"`
	Title      string `json:"title"`
	URL        string `json:"url"`
	ApproveURL string `json:"approveUrl,omitempty"`
}

func reviewURL(r *web.Request, row Review) string {
	return flint.PanelURL(r, "/reviews/"+strconv.FormatInt(row.ID, 10))
}

func reviewsPage() flint.Module {
	return flint.Page(flint.PageOptions{
		ID: "reviews", Path: "/reviews", Title: "Reviews", Component: "Reviews/Index", Authorize: canModerate,
		Load: func(r *web.Request) (any, error) {
			rows, err := teamReviews(r).OrderBy("id").Get(r)
			if err != nil {
				return nil, err
			}
			views := make([]reviewView, 0, len(rows))
			for _, row := range rows {
				view := reviewView{Author: row.Author, Title: row.Title, URL: reviewURL(r, row)}
				if !row.Published {
					view.ApproveURL = flint.PanelMutationURL(r, "/reviews/"+strconv.FormatInt(row.ID, 10)+"/approve")
				}
				views = append(views, view)
			}
			return views, nil
		},
		API: []flint.Route{{Method: http.MethodPost, Path: "/reviews/{id}/approve", Handler: approveReview}},
	})
}

func findReview(r *web.Request, ref string) (Review, error) {
	id, err := strconv.ParseInt(ref, 10, 64)
	if err != nil || id <= 0 {
		return Review{}, resource.ErrNotFound
	}
	row, err := teamReviews(r).WhereEq("id", id).First(r)
	if db.IsNotFound(err) {
		return Review{}, resource.ErrNotFound
	}
	return row, err
}

func reviewDetailPage() flint.Module {
	return flint.Page(flint.PageOptions{
		ID: "reviews.detail", Parent: "reviews", Hidden: true, Path: "/reviews/{id}",
		Title: "Review details", Component: "Reviews/Show", Authorize: canModerate,
		Load: func(r *web.Request) (any, error) {
			row, err := findReview(r, r.PathValue("id"))
			if err != nil {
				return nil, err
			}
			return map[string]any{"title": row.Title, "author": row.Author, "body": row.Body, "published": row.Published}, nil
		},
	})
}

// Recheck access and the record's scope whenever a notification is displayed.
func reviewLink(r *web.Request, destination, reference string) string {
	if destination != "reviews" || canModerate(r) != nil {
		return ""
	}
	row, err := findReview(r, reference)
	if err != nil {
		return ""
	}
	return reviewURL(r, row)
}

var errReviewChanged = errors.New("review is no longer pending")

func approveReview(r *web.Request) *web.Response {
	row, err := findReview(r, r.PathValue("id"))
	if errors.Is(err, resource.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	id := strconv.FormatInt(row.ID, 10)
	// The change and the personal notice share the host's connection.
	err = db.Transaction(r.Context(), func(tx context.Context) error {
		n, err := teamReviews(r).WhereEq("id", row.ID).WhereEq("published", false).Update(tx, db.Values{"published": true})
		if err != nil {
			return err
		}
		if n == 0 {
			return errReviewChanged
		}
		return flint.From(tx).Inbox().Notify(tx, inbox.Message{
			IdempotencyKey: "review.published." + id, Kind: "review.published",
			Title: "Published · " + row.Title, Message: "The review is now visible to readers.",
			Destination: "reviews", Reference: id,
		})
	})
	if errors.Is(err, errReviewChanged) {
		return web.Abort(http.StatusConflict)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]bool{"published": true})
}

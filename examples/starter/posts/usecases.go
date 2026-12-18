package posts

import (
	"context"
	"errors"
	"math"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

var (
	errMissingAuthor = errors.New("missing post author")
	errConflict      = errors.New("post changed")
)

// Content is the text an author may change.
type Content struct {
	Title string
	Body  string
}

// Target combines the trusted author with the requested post and its expected revision.
type Target struct {
	Author   string
	ID       int64
	Revision int64
}

// Create stores a new post under the authenticated author.
func Create(ctx context.Context, author string, text Content) error {
	if author == "" {
		return errMissingAuthor
	}
	return model.Create(ctx, &Post{Author: author, Title: text.Title, Body: text.Body, Revision: 1})
}

// Update changes only the text of an active post.
func Update(ctx context.Context, target Target, text Content) error {
	return change(ctx, target, false, db.Values{"title": text.Title, "body": text.Body})
}

// Delete moves a post to the trash without removing its content.
func Delete(ctx context.Context, target Target) error {
	return change(ctx, target, false, db.Values{"deleted_at": date.Now(ctx).UTC()})
}

// Restore returns a trashed post to the author's active list.
func Restore(ctx context.Context, target Target) error {
	return change(ctx, target, true, db.Values{"deleted_at": nil})
}

func change(ctx context.Context, target Target, fromTrash bool, changes db.Values) error {
	if target.Author == "" {
		return errMissingAuthor
	}
	return db.Transaction(ctx, func(tx context.Context) error {
		post, err := model.Query[Post]().WhereEq("author", target.Author).LockForUpdate().Find(tx, target.ID)
		if err != nil {
			return err
		}
		if post.Revision != target.Revision || post.Revision == math.MaxInt64 || (post.DeletedAt != nil) != fromTrash {
			return errConflict
		}
		changes["revision"] = post.Revision + 1
		return model.Update(tx, &post, changes)
	})
}

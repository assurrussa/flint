package posts

import (
	"context"
	"errors"
	"math"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

const titleColumn = "title"

var (
	ErrTagAccess     = errors.New("tag access denied")
	ErrTagChoice     = errors.New("invalid tag choice")
	errMissingAuthor = errors.New("missing post author")
	errConflict      = errors.New("post changed")
)

// Content is the text an author may change.
type Content struct {
	Title string
	Body  string
	// A client that predates summaries must not erase an author's existing text.
	Summary *string
}

func (text Content) newPost(author string) Post {
	post := Post{Author: author, Title: text.Title, Body: text.Body, Revision: 1}
	if text.Summary != nil {
		post.Summary = *text.Summary
	}
	return post
}

func (text Content) changes() db.Values {
	values := db.Values{titleColumn: text.Title, "body": text.Body}
	if text.Summary != nil {
		values["summary"] = *text.Summary
	}
	return values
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
	post := text.newPost(author)
	return model.Create(ctx, &post)
}

// Update changes only the text of an active post.
func Update(ctx context.Context, target Target, text Content) error {
	return change(ctx, target, false, text.changes())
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
	return changeWith(ctx, target, fromTrash, changes, nil)
}

func (h Handlers) save(ctx context.Context, target Target, input CreateRequest, creating bool) error {
	if target.Author == "" {
		return errMissingAuthor
	}
	content := Content{Title: input.Title, Body: input.Body, Summary: input.Summary}
	if input.Tags == nil && input.InstantTags == nil && input.DraftTags == nil {
		if creating {
			return Create(ctx, target.Author, content)
		}
		return Update(ctx, target, content)
	}
	if h.SaveTags == nil {
		return ErrTagAccess
	}
	links := func(tx context.Context, post Post) error { return h.SaveTags(tx, post, input.TagInput, creating) }
	if !creating {
		return changeWith(ctx, target, false, content.changes(), links)
	}
	return db.Transaction(ctx, func(tx context.Context) error {
		post := content.newPost(target.Author)
		if err := model.Create(tx, &post); err != nil {
			return err
		}
		return links(tx, post)
	})
}

func changeWith(
	ctx context.Context, target Target, fromTrash bool, changes db.Values, links func(context.Context, Post) error,
) error {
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
		if err := model.Update(tx, &post, changes); err != nil {
			return err
		}
		if links != nil {
			return links(tx, post)
		}
		return nil
	})
}

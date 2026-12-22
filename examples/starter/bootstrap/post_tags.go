package bootstrap

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/posts"
	"github.com/assurrussa/flint/form"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/tags"
)

const (
	viewPostTags   = "posts.tags.view"
	createPostTags = "posts.tags.create"
	editPostTags   = "posts.tags.edit"
	attachPostTags = "posts.tags.attach"
	detachPostTags = "posts.tags.detach"
	postTagLimit   = 12
	postTagsOnSave = "tags"
	maxPostChoices = 50
)

type tagFieldSpec struct {
	key, label, hint string
	mode             tags.Mode
}

var postTagFields = []tagFieldSpec{
	{postTagsOnSave, "Tags on save", "New tags appear in the catalog when you save this post.", tags.OnSave},
	{"instantTags", "Instant tags", "Enter adds a permanent tag even if you cancel this post.", tags.OnEnter},
	{"draftTags", "Temporary tags", "Only you can see new tags until you save this post.", tags.Temporary},
}

func (f tagFieldSpec) policy() tags.Policy { return tags.Policy{Mode: f.mode, Creator: postTagStore{}} }

func (f tagFieldSpec) target(id int64) tags.Target {
	t := tags.Target{Resource: "posts", Field: f.key}
	if id > 0 {
		t.Record = strconv.FormatInt(id, 10)
	}
	return t
}

func postTagChoices(ctx context.Context, term string, selected []string) ([]form.Choice, error) {
	query := db.Table(tagTable)
	if term != "" {
		literal := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.ToLower(term))
		query = query.WhereRaw("normalized LIKE ? ESCAPE '!'", "%"+literal+"%")
	}
	rows, err := query.OrderBy(demoCatalogNameKey).OrderBy("id").Limit(maxPostChoices).Get[tagRow](ctx)
	if err != nil {
		return nil, err
	}
	if len(selected) > 0 {
		extra, err := db.Table(tagTable).WhereIn("id", selected).Get[tagRow](ctx)
		if err != nil {
			return nil, err
		}
		rows = append(rows, extra...)
	}
	result := make([]form.Choice, 0, len(rows))
	seen := map[int64]bool{}
	for _, row := range rows {
		if !seen[row.ID] {
			result = append(result, form.Choice{Value: strconv.FormatInt(row.ID, 10), Label: row.Name})
			seen[row.ID] = true
		}
	}
	return result, nil
}

func searchPostTags(r *web.Request) *web.Response {
	term := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(term) > 100 {
		return web.Abort(http.StatusBadRequest)
	}
	choices, err := postTagChoices(r, term, nil)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{choicesKey: choices}).WithHeader("Cache-Control", "private, no-store")
}

func createPostTag(r *web.Request) *web.Response {
	var input tags.Request
	if err := r.JSONInto(&input); err != nil {
		return web.Fail(err)
	}
	var id int64
	if r.PathValue("id") != "" {
		if !flint.Can(r, updatePost) {
			return web.Abort(http.StatusForbidden)
		}
		number, err := r.PathInt("id")
		if err != nil || number <= 0 {
			return web.Abort(http.StatusBadRequest)
		}
		id = number
	} else if !flint.Can(r, createPost) {
		return web.Abort(http.StatusForbidden)
	}
	for _, field := range postTagFields {
		if field.key != input.Field || field.mode == tags.OnSave {
			continue
		}
		session, err := field.policy().Open(r, field.target(id))
		if err != nil {
			return web.Abort(http.StatusForbidden)
		}
		choice, err := applyPostTag(r, id, session, input)
		if errors.Is(err, resource.ErrForbidden) {
			return web.Abort(http.StatusForbidden)
		}
		if errors.Is(err, resource.ErrInvalidQuery) {
			return web.Abort(http.StatusUnprocessableEntity)
		}
		if err != nil {
			return web.Fail(err)
		}
		return web.JSON(choice).WithHeader("Cache-Control", "private, no-store")
	}
	return web.Abort(http.StatusForbidden)
}

func applyPostTag(r *web.Request, id int64, session tags.Session, input tags.Request) (resource.Choice, error) {
	author := postAuthor(r)
	return db.TransactionValue(r, func(tx context.Context) (resource.Choice, error) {
		if id != 0 {
			// Keep the owner's active post stable while issuing a draft or catalog choice.
			_, err := db.Table(posts.Post{}.TableName()).Select("id").WhereEq("id", id).WhereEq("author", author).
				WhereNull("deleted_at").SharedLock().First[struct{ ID int64 }](tx)
			if err != nil {
				return resource.Choice{}, err
			}
		}
		return session.Apply(tx, input)
	})
}

func (f tagFieldSpec) allowCreation(r *web.Request, id int64, control form.Field) form.Field {
	var path, draft string
	if f.mode != tags.OnSave {
		path = flint.To(r, createPostTags).URL()
		if id != 0 {
			path = flint.To(r, editPostTags, id).URL()
		}
	}
	if f.mode == tags.Temporary {
		draft = tags.NewDraft()
	}
	return control.CreateTags(string(f.mode), path, draft).Hint(f.hint).Placeholder("Search or create a tag")
}

func renderPostForm(r *web.Request, route flint.RouteTarget, id int64, editor form.Form) *web.Response {
	if !flint.Can(r, viewPostTags) {
		return route.RenderForm(editor)
	}
	if editor.Values == nil {
		editor.Values = map[string]any{}
	}
	canAttach := flint.Can(r, attachPostTags)
	readOnly := !canAttach && !flint.Can(r, detachPostTags)
	canCreate := canAttach && flint.Can(r, createPostTags)
	for _, field := range postTagFields {
		selected, err := postLinks(r, id, field.key)
		if err != nil {
			return web.Fail(err)
		}
		choices, err := postTagChoices(r, "", selected)
		if err != nil {
			return web.Fail(err)
		}
		control := form.MultiSelect(field.key, field.label, choices...).Placeholder("Search tags")
		control.MaxItems = postTagLimit
		if field.mode == tags.OnSave && len(choices) < maxPostChoices {
			control = control.LocalChoices()
		} else {
			control = control.SearchChoicesAt(flint.To(r, viewPostTags).URL())
		}
		if readOnly {
			control = control.ReadOnly()
		} else if canCreate {
			control = field.allowCreation(r, id, control)
		}
		editor.Fields = append(editor.Fields, control)
		editor.Values[field.key] = selected
	}
	return route.RenderForm(editor)
}

func postLinks(ctx context.Context, id int64, field string) ([]string, error) {
	if id == 0 {
		return []string{}, nil
	}
	rows, err := db.Table(tagLinkTable).WhereEq(tagPost, id).WhereEq(tagField, field).OrderBy("id").Get[struct{ TagID int64 }](ctx)
	if err != nil {
		return nil, err
	}
	selected := make([]string, len(rows))
	for i, row := range rows {
		selected[i] = strconv.FormatInt(row.TagID, 10)
	}
	return selected, nil
}

func savePostTags(ctx context.Context, post posts.Post, input posts.TagInput, creating bool) error {
	if !flint.Can(ctx, viewPostTags) {
		return posts.ErrTagAccess
	}
	values := map[string][]string{postTagsOnSave: input.Tags, "instantTags": input.InstantTags, "draftTags": input.DraftTags}
	for _, f := range postTagFields {
		list := values[f.key]
		if list == nil {
			continue
		}
		if len(list) > postTagLimit {
			return posts.ErrTagChoice
		}
		record := post.ID
		if creating {
			record = 0
		}
		ids, err := f.policy().Resolve(ctx, ctx, f.target(record), list, true)
		if errors.Is(err, resource.ErrForbidden) {
			return posts.ErrTagAccess
		}
		if _, bad := errors.AsType[*resource.ValidationError](err); bad {
			return posts.ErrTagChoice
		}
		if err != nil {
			return err
		}
		if err = replacePostLinks(ctx, post.ID, f.key, ids); err != nil {
			return err
		}
	}
	return nil
}

func replacePostLinks(ctx context.Context, postID int64, key string, ids []string) error {
	current, err := postLinks(ctx, postID, key)
	if err != nil {
		return err
	}
	for i, id := range ids {
		number, err := strconv.ParseInt(id, 10, 64)
		if err != nil || number <= 0 || strconv.FormatInt(number, 10) != id || slices.Contains(ids[:i], id) {
			return posts.ErrTagChoice
		}
		if slices.Contains(current, id) {
			continue
		}
		if !flint.Can(ctx, attachPostTags) {
			return posts.ErrTagAccess
		}
		_, err = db.Table(tagTable).WhereEq("id", number).SharedLock().First[tagRow](ctx)
		if db.IsNotFound(err) {
			return posts.ErrTagChoice
		}
		if err != nil {
			return err
		}
		if err = db.Table(tagLinkTable).Insert(ctx, db.Values{tagPost: postID, tagField: key, tagID: number}); err != nil {
			return err
		}
	}
	for _, id := range current {
		if slices.Contains(ids, id) {
			continue
		}
		if !flint.Can(ctx, detachPostTags) {
			return posts.ErrTagAccess
		}
		if _, err = db.Table(tagLinkTable).WhereEq(tagPost, postID).WhereEq(tagField, key).WhereEq(tagID, id).Delete(ctx); err != nil {
			return err
		}
	}
	return nil
}

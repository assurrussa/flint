package posts

import (
	"context"
	"errors"
	"net/http"

	"go.laravel.com/web"
)

// Handlers reads the author key from the host's verified identity.
type Handlers struct {
	Author   func(*web.Request) string
	SaveTags func(context.Context, Post, TagInput, bool) error
}

func (h Handlers) author(r *web.Request) string {
	if h.Author == nil {
		return ""
	}
	return h.Author(r)
}

// Create handles POST /posts.
func (h Handlers) Create(r *web.Request) *web.Response {
	input, err := r.Validate[CreateRequest]()
	if err != nil {
		return web.Fail(err)
	}
	return respond(h.save(r.Context(), Target{Author: h.author(r)}, input, true))
}

// Update handles PATCH /posts/{id}.
func (h Handlers) Update(r *web.Request) *web.Response {
	input, err := r.Validate[UpdateRequest]()
	if err != nil {
		return web.Fail(err)
	}
	// Laravel can normalize an empty input to nil. Only an explicitly
	// submitted field clears the summary. Older forms omit it entirely.
	if input.Summary == nil && r.IsJSON() {
		fields, err := r.JSON[map[string]any]()
		if err != nil {
			return web.Fail(err)
		}
		if _, present := fields["summary"]; present {
			input.Summary = new(string)
		}
	}
	id, err := r.PathInt("id")
	if err != nil {
		return web.Fail(err)
	}
	target := Target{Author: h.author(r), ID: id, Revision: input.Revision}
	return respond(h.save(r.Context(), target, input.CreateRequest, false))
}

// Delete handles DELETE /posts/{id}.
func (h Handlers) Delete(r *web.Request) *web.Response {
	target, err := h.target(r)
	if err != nil {
		return web.Fail(err)
	}
	return respond(Delete(r.Context(), target))
}

// Restore handles POST /posts/{id}/restore.
func (h Handlers) Restore(r *web.Request) *web.Response {
	target, err := h.target(r)
	if err != nil {
		return web.Fail(err)
	}
	return respond(Restore(r.Context(), target))
}

func (h Handlers) target(r *web.Request) (Target, error) {
	input, err := r.Validate[RevisionRequest]()
	if err != nil {
		return Target{}, err
	}
	id, err := r.PathInt("id")
	return Target{Author: h.author(r), ID: id, Revision: input.Revision}, err
}

func respond(err error) *web.Response {
	switch {
	case err == nil:
		return web.NoContent()
	case errors.Is(err, errMissingAuthor):
		return web.Abort(http.StatusForbidden)
	case errors.Is(err, ErrTagAccess):
		return web.Abort(http.StatusForbidden)
	case errors.Is(err, ErrTagChoice):
		return web.JSON(map[string]string{"message": "Check the selected tags and try again."}).
			WithStatus(http.StatusUnprocessableEntity)
	case errors.Is(err, errConflict):
		return web.Abort(http.StatusConflict)
	default:
		return web.Fail(err)
	}
}

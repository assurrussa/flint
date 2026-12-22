package posts

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

// TagInput distinguishes omitted fields (keep existing links) from an empty selection.
type TagInput struct {
	Tags        []string `json:"tags"`
	InstantTags []string `json:"instantTags"`
	DraftTags   []string `json:"draftTags"`
}

const SummaryLimit = 300

// CreateRequest contains the editable content and optional tag selections.
type CreateRequest struct {
	Title   string  `json:"title"`
	Body    string  `json:"body"`
	Summary *string `json:"summary"`
	TagInput
}

// Rules checks the text with Laravel's validator.
func (f *CreateRequest) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Max(255)),
		rule.Field(&f.Body, rule.Required, rule.Max(10000)),
		rule.Field(&f.Summary, rule.Max(SummaryLimit)),
	)
}

// RevisionRequest is the entire request for moving a post to or from trash.
type RevisionRequest struct {
	Revision int64 `json:"revision"`
}

// Rules requires the version last seen by the author.
func (f *RevisionRequest) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Revision, rule.Required, rule.Min(1)))
}

// UpdateRequest reuses both sets of Laravel rules on the same flat JSON object.
type UpdateRequest struct {
	CreateRequest
	RevisionRequest
}

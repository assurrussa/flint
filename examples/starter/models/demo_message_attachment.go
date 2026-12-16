package models

import "go.laravel.com/model"

// DemoMessageAttachment is an attachment to an existing message, not part of its body.
type DemoMessageAttachment struct {
	ID       int64
	PostID   int64
	Post     *DemoMessage `model:"belongs_to"`
	Label    string
	FileKey  string
	Revision int64
}

func (DemoMessageAttachment) TableName() string { return "demo_message_attachments" }

// AttachmentsForPost restricts the query to files belonging to one saved post.
func AttachmentsForPost(id int64) func(*model.Builder[DemoMessageAttachment]) *model.Builder[DemoMessageAttachment] {
	return func(q *model.Builder[DemoMessageAttachment]) *model.Builder[DemoMessageAttachment] {
		return q.WhereEq("post_id", id)
	}
}

// ImageAttachments selects image formats allowed by the attachment field.
func ImageAttachments(q *model.Builder[DemoMessageAttachment]) *model.Builder[DemoMessageAttachment] {
	return q.WhereLike("file_key", "%.jpg", false).
		OrWhereLike("file_key", "%.jpeg", false).
		OrWhereLike("file_key", "%.png", false).
		OrWhereLike("file_key", "%.webp", false)
}

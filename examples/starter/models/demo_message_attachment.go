package models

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

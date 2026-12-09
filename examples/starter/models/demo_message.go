package models

// DemoMessage demonstrates an ordinary Laravel model with a formatted body.
type DemoMessage struct {
	ID       int64
	Subject  string
	Body     string
	Revision int64
	SeedKey  *string
	VideoKey *string
}

// TableName returns the starter's opt-in message table.
func (DemoMessage) TableName() string { return "demo_messages" }

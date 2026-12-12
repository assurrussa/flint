package models

import "time"

// DemoMessage demonstrates an ordinary Laravel model with a formatted body.
type DemoMessage struct {
	ID             int64
	Subject        string
	Body           string
	HTMLAnnotation *string
	Revision       int64
	SeedKey        *string
	VideoKey       *string
	DeletedAt      *time.Time
}

// TableName returns the starter's demo message table.
func (DemoMessage) TableName() string { return "demo_messages" }

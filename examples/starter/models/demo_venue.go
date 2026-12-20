package models

// DemoVenue can be listed without an owner. The application owns the relation.
type DemoVenue struct {
	ID       int64
	OwnerID  *int64
	Name     string
	Address  string
	Contacts bool
	Phone    string
	Website  string
	Revision int64
	Owner    *DemoSeller `model:"belongs_to,foreign_key=owner_id"`
}

func (DemoVenue) TableName() string { return "demo_venues" }

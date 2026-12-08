package models

// AdminProfile is host-owned business data. It does not extend Flint's account
// or session records and a store assignment does not grant panel access.
type AdminProfile struct {
	ID       int64
	UserID   int64
	StoreID  int64
	Title    string
	Revision int64
	User     *User      `model:"belongs_to"`
	Store    *DemoStore `model:"belongs_to"`
}

package models

// DemoClient is a customer record, never a site or administrator account.
type DemoClient struct {
	ID         int64
	SeedKey    string
	Name       string
	MakeID     int64
	ModelID    int64
	Year       int64
	Note       string
	Quality    int64
	Service    int64
	Review     int64
	FollowUp   int64
	RateBefore int64
	Revision   int64
	Make       *CarMake  `model:"belongs_to,foreign_key=make_id"`
	Model      *CarModel `model:"belongs_to,foreign_key=model_id"`
}

func (DemoClient) TableName() string { return "demo_clients" }

type CarMake struct {
	ID   int64
	Name string
}

func (CarMake) TableName() string { return "demo_car_makes" }

type CarModel struct {
	ID     int64
	MakeID int64
	Name   string
}

func (CarModel) TableName() string { return "demo_car_models" }

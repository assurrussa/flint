package resource

// RatingOptions configures the presentation and update policy of an integer.
// The stored value zero (or a nil pointer) means that nobody has rated it.
type RatingOptions struct {
	Stars   int  `json:"stars"`
	Confirm bool `json:"confirm,omitempty"`
	Once    bool `json:"once,omitempty"`
	CanRate any  `json:"-"`
}

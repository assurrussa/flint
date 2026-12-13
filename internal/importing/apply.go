package importing

import "errors"

// ErrStale requires the caller to review the current file and catalogue again.
var ErrStale = errors.New("flint: import confirmation is stale or invalid")

// ApplyRequest repeats the input of an approved preview, including its mapping.
type ApplyRequest struct {
	Request
	Confirmation string
}

// Result describes one source record. It never contains stored values or IDs.
type Result struct {
	Number int    `json:"number"`
	Status string `json:"status"`
}

// Report contains all outcomes in source order. Counts reflect committed changes only.
type Report struct {
	Total      int       `json:"total"`
	Created    int       `json:"created"`
	Updated    int       `json:"updated"`
	Unchanged  int       `json:"unchanged"`
	Rows       []Result  `json:"rows"`
	ErrorCount int       `json:"errorCount,omitzero"`
	Errors     []Problem `json:"errors"`
}

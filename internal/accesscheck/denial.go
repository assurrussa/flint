package accesscheck

import (
	"errors"

	"github.com/assurrussa/flint/internal/rbac"
)

// PolicyFailure returns nil for a pure denial so the caller can hide a
// capability or map the denial to its transport status. A combined failure
// must surface before a transport sees the denial in its error chain.
func PolicyFailure(err error, denied func(error) bool) error {
	if err == nil || errors.Is(err, rbac.ErrUnavailable) || !denied(err) {
		return err
	}
	if onlyDenials(err, denied) {
		return nil
	}
	return errors.Join(rbac.ErrUnavailable, err)
}

func onlyDenials(err error, denied func(error) bool) bool {
	switch wrapped := err.(type) {
	case interface{ Unwrap() []error }:
		causes := wrapped.Unwrap()
		for _, cause := range causes {
			if !onlyDenials(cause, denied) {
				return false
			}
		}
		return len(causes) != 0
	case interface{ Unwrap() error }:
		return onlyDenials(wrapped.Unwrap(), denied)
	default:
		return denied(err)
	}
}

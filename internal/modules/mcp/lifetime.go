package mcp

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/assurrussa/flint/resource"
)

// A day is exactly 24 hours. Stored grants keep their absolute deadline even if
// the defaults or limits for subsequent grants change.
type grantPolicy struct {
	DefaultDays int `json:"defaultDays"`
	MaxDays     int `json:"maxDays"`
}

func newGrantPolicy(cfg Config) (grantPolicy, error) {
	p := grantPolicy{DefaultDays: cfg.DefaultGrantDays, MaxDays: cfg.MaxGrantDays}
	if p.MaxDays == 0 {
		p.MaxDays = 90
	}
	if p.DefaultDays == 0 {
		p.DefaultDays = min(30, p.MaxDays)
	}
	const durationLimit = int((1<<63 - 1) / (24 * time.Hour))
	if p.MaxDays < 1 || p.MaxDays > durationLimit || p.DefaultDays < 1 || p.DefaultDays > p.MaxDays {
		return grantPolicy{}, errors.New("flint: invalid MCP grant lifetime")
	}
	return p, nil
}

func (p grantPolicy) lifetime(raw json.RawMessage) (time.Duration, error) {
	days := 0
	if raw == nil {
		days = p.DefaultDays // Older clients omit this field.
	} else if err := json.Unmarshal(raw, &days); err != nil {
		return 0, resource.ErrInvalidQuery
	}
	if days < 1 || days > p.MaxDays {
		return 0, resource.ErrInvalidQuery
	}
	return time.Duration(days) * 24 * time.Hour, nil
}

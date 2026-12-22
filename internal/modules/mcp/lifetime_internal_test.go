package mcp

import (
	"testing"
	"time"
)

func TestGrantLifetimeBounds(t *testing.T) {
	for _, cfg := range []Config{
		{DefaultGrantDays: 8, MaxGrantDays: 7},
		{MaxGrantDays: -1},
		{DefaultGrantDays: -1},
		{MaxGrantDays: 200000},
	} {
		if _, err := newGrantPolicy(cfg); err == nil {
			t.Fatalf("invalid policy accepted: %#v", cfg)
		}
	}
	for i, cfg := range []Config{{}, {MaxGrantDays: 7}, {DefaultGrantDays: 15, MaxGrantDays: 180}} {
		days := []int{30, 7, 15}[i]
		p, err := newGrantPolicy(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if d, err := p.lifetime(nil); err != nil || d != time.Duration(days)*24*time.Hour {
			t.Fatal(d, err)
		}
		for _, v := range []string{"null", "0", "1.1", "`1`", "100000000000000000000"} {
			if _, err := p.lifetime([]byte(v)); err == nil {
				t.Fatalf("accepted %s", v)
			}
		}
	}
}

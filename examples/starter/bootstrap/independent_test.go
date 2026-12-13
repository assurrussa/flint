package bootstrap //nolint:testpackage // Starter environment parsing is internal to bootstrap.

import (
	"math"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/config"

	"github.com/assurrussa/flint"
)

func TestStarterBackgroundOperations(t *testing.T) {
	for _, tc := range []struct {
		mode, driver               string
		editable, enabled, invalid bool
	}{
		{"", "database", true, true, false},
		{"auto", "sync", true, false, false},
		{"auto", "database", false, false, false},
		{"true", "database", true, true, false},
		{"false", "database", true, false, false},
		{"true", "database", false, false, true},
		{"true", "sync", true, false, true},
		{"other", "database", true, false, true},
	} {
		env := map[string]string{"QUEUE_CONNECTION": tc.driver}
		if tc.mode != "" {
			env["FLINT_BACKGROUND_OPERATIONS"] = tc.mode
		}
		enabled, err := starterOperations(config.NewEnv(env), tc.editable)
		if enabled != tc.enabled || (err != nil) != tc.invalid {
			t.Errorf("starter operations for %+v: %v, %v", tc, enabled, err)
		}
	}
}

func TestConfigureIndependentAuthPasswordResetMinutes(t *testing.T) {
	const key = "FLINT_PASSWORD_RESET_MINUTES"
	const maxMinutes = int(math.MaxInt64 / int64(time.Minute))
	for raw, want := range map[string]int{"": 0, "30": 30, strconv.Itoa(maxMinutes): maxMinutes} {
		var panel flint.Config
		if err := configureIndependentAuth(config.NewEnv(map[string]string{key: raw}), &panel); err != nil {
			t.Fatalf("reset minutes %q: %v", raw, err)
		}
		if panel.AdminSecurity.PasswordResetMinutes != want {
			t.Errorf("reset minutes for %q = %d, want %d", raw, panel.AdminSecurity.PasswordResetMinutes, want)
		}
	}
	for _, raw := range []string{"0", "-1", "+1", "1.5", "1m", strconv.Itoa(maxMinutes + 1)} {
		var panel flint.Config
		if err := configureIndependentAuth(config.NewEnv(map[string]string{key: raw}), &panel); err == nil {
			t.Errorf("invalid reset minutes %q must be rejected", raw)
		}
	}
}

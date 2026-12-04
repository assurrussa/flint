package bootstrap //nolint:testpackage // The command selector is an internal starter detail.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestServesHTTPKeepsLaravelCommandSelection(t *testing.T) {
	for _, test := range starterInvocations() {
		t.Run(test.name, func(t *testing.T) {
			if got := servesHTTP(test.args); got != test.want {
				t.Fatalf("servesHTTP(%q) = %v, want %v", test.args, got, test.want)
			}
		})
	}
}

func starterInvocations() []struct {
	name string
	args []string
	want bool
} {
	return []struct {
		name string
		args []string
		want bool
	}{
		{name: "default", want: true},
		{name: "explicit", args: []string{"serve", "--port=8080"}, want: true},
		{name: "implicit", args: []string{"--port", "8080"}, want: true},
		{name: "verbosity", args: []string{"--verbose=2", "serve"}, want: true},
		{name: "migration", args: []string{"-vv", "migrate", "--force"}},
		{name: "password command", args: []string{"flint:admin:password", "admin@example.test"}},
		{name: "help", args: []string{"serve", "-help"}},
	}
}

func TestContainerEntrypointAndStarterAgreeOnMigrations(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("POSIX shell is needed to test the container entrypoint")
	}
	bin := t.TempDir()
	script := filepath.Join(bin, "flint-starter")
	const fixture = "#!/bin/sh\nprintf 'starter command\\n'"
	if err := os.WriteFile(script, []byte(fixture), 0o700); err != nil { // #nosec G306 -- owner-only test executable.
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("APP_KEY", "")
	for _, test := range starterInvocations() {
		t.Run(test.name, func(t *testing.T) {
			args := append([]string{"../docker-entrypoint.sh"}, test.args...)
			out, err := exec.CommandContext(t.Context(), sh, args...).CombinedOutput()
			text := string(out)
			if test.want {
				if err == nil || !strings.Contains(text, "set APP_KEY") {
					t.Fatalf("serve path should stop at the missing key before migrations: %v %s", err, text)
				}
			} else if err != nil || !strings.Contains(text, "starter command") {
				t.Fatalf("CLI path should skip serve setup: %v %s", err, text)
			}
		})
	}
}

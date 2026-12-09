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
			if got := ServesHTTP(test.args); got != test.want {
				t.Fatalf("ServesHTTP(%q) = %v, want %v", test.args, got, test.want)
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
		{name: "queue worker", args: []string{"queue:work"}},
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
	const fixture = "#!/bin/sh\nprintf 'starter command: %s\\n' \"$*\""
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
			} else if err != nil || text != "starter command: "+strings.Join(test.args, " ")+"\n" {
				t.Fatalf("CLI path should skip serve setup: %v %s", err, text)
			}
		})
	}
}

// Reuse Laravel's command in the container, exactly once before serve, and
// stop before accepting traffic if that command fails.
func TestEntrypointAutoMigrationPolicy(t *testing.T) {
	dir := t.TempDir()
	cat := filepath.Join(dir, "cat")
	starter := filepath.Join(dir, "flint-starter")
	for path, body := range map[string]string{
		cat:     "#!/bin/sh\nprintf 'test-revision\\n'\n",
		starter: "#!/bin/sh\nprintf 'command: %s\\n' \"$*\"\n[ \"$1\" != migrate ] || [ \"${TEST_MIGRATION_FAIL:-0}\" = 0 ]\n",
	} {
		if err := os.WriteFile(path, []byte(body), 0o700); err != nil { // #nosec G306 -- owner-only test executable.
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("APP_KEY", "test-key")
	t.Setenv("FLINT_STARTER_VIDEO", "")
	for _, tt := range []struct {
		name, value                   string
		fail, migrate, serve, success bool
	}{
		{"default", "", false, true, true, true},
		{"explicit on", "true", false, true, true, true},
		{"off", "false", false, false, true, true},
		{"bad value", "typo", false, false, false, false},
		{"migration failed", "true", true, true, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("FLINT_AUTO_MIGRATE", tt.value)
			t.Setenv("TEST_MIGRATION_FAIL", "0")
			if tt.fail {
				t.Setenv("TEST_MIGRATION_FAIL", "1")
			}
			out, err := exec.CommandContext(t.Context(), "sh", "../docker-entrypoint.sh", "serve").CombinedOutput()
			output := string(out)
			migrations := strings.Count(output, "command: migrate --force")
			servers := strings.Count(output, "command: serve")
			if (err == nil) != tt.success || migrations != boolCount(tt.migrate) || servers != boolCount(tt.serve) {
				t.Fatalf("command policy: %v, output %s", err, output)
			}
			if tt.migrate && tt.serve && strings.Index(output, "command: migrate") > strings.Index(output, "command: serve") {
				t.Fatal("server started before migration")
			}
		})
	}
}

func boolCount(v bool) int {
	if v {
		return 1
	}
	return 0
}

func TestEntrypointVideoUsesServingProcessOnly(t *testing.T) {
	dir := t.TempDir()
	starter := filepath.Join(dir, "flint-starter")
	video := filepath.Join(dir, "flint-starter-video")
	for path, body := range map[string]string{
		filepath.Join(dir, "cat"): "#!/bin/sh\nprintf 'test-revision\\n'\n",
		starter:                   "#!/bin/sh\nprintf 'starter: %s\\n' \"$*\"\n",
		video:                     "#!/bin/sh\nprintf 'video: %s\\n' \"$*\"\n",
	} {
		if err := os.WriteFile(path, []byte(body), 0o700); err != nil { // #nosec G306 -- owner-only test executable.
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("APP_KEY", "test-key")
	t.Setenv("FLINT_AUTO_MIGRATE", "true")
	for _, tc := range []struct {
		name, value, want string
		args              []string
		wantError         bool
	}{
		{name: "default", args: []string{"serve"}, want: "starter: migrate --force\nstarter: serve"},
		{name: "web", value: "true", args: []string{"-q", "serve"}, want: "video: migrate --force\nvideo: -q serve"},
		{name: "queue stays separate", value: "true", args: []string{"queue:work"}, want: "starter: queue:work"},
		{name: "migration stays stock", value: "true", args: []string{"migrate"}, want: "starter: migrate"},
		{name: "invalid flag", value: "on", args: []string{"serve"}, want: "must be true or false", wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("FLINT_STARTER_VIDEO", tc.value)
			args := append([]string{"../docker-entrypoint.sh"}, tc.args...)
			out, err := exec.CommandContext(t.Context(), "sh", args...).CombinedOutput()
			if (err != nil) != tc.wantError || !strings.Contains(string(out), tc.want) {
				t.Fatalf("video command selection: %v %s", err, out)
			}
		})
	}
	if err := os.Remove(video); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FLINT_STARTER_VIDEO", "true")
	out, err := exec.CommandContext(t.Context(), "sh", "../docker-entrypoint.sh", "serve").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "Rebuild the image with FLINT_STARTER_VIDEO=true") ||
		strings.Contains(string(out), "migrate") {
		t.Fatalf("missing optional binary should fail before migration: %v %s", err, out)
	}
}

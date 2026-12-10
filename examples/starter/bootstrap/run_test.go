package bootstrap //nolint:testpackage // The command selector is an internal starter detail.

import (
	"log"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/locks"
)

func TestStarterRuntimeWithEarlierHostPackage(t *testing.T) {
	args, logger := os.Args, slog.Default()
	writer, flags := log.Writer(), log.Flags()
	t.Cleanup(func() {
		os.Args = args
		slog.SetDefault(logger)
		log.SetOutput(writer)
		log.SetFlags(flags)
	})
	root := t.TempDir()
	options, panel := Build(config.NewEnv(map[string]string{
		"APP_BASE_PATH": root, "APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
		"DATABASE_URL": "sqlite:" + filepath.Join(root, "starter.sqlite"),
	}), DemoVideo{})
	options.Packages = append([]laravel.Package{locks.Package{}}, options.Packages...)
	client := laraveltest.New(t, options)
	client.Command("migrate --force").AssertSuccessful()

	// Let the real Laravel runner return after it opens the migrated database.
	os.Args = []string{args[0], "migrate:status", "--quiet"}
	if err := runIndependentStarter(options, panel); err != nil {
		t.Fatal(err)
	}
}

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

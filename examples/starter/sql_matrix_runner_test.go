package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runSQLMatrix(t *testing.T, extraEnv map[string]string, args ...string) (string, error) {
	t.Helper()
	repoRoot, err := filepath.Abs("../..")
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	script := filepath.Join(repoRoot, "scripts", "test-sql-matrix.sh")
	cmd := exec.CommandContext(t.Context(), "sh", append([]string{script}, args...)...) //nolint:gosec // Repo test script.
	cmd.Dir = repoRoot

	// Start from current environment but strip any host-level SQL matrix fixture overrides
	// so tests control fixture variables deterministically.
	env := make([]string, 0, len(os.Environ())+len(extraEnv))
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(name, "FLINT_TEST_SECTIONS_") ||
			strings.HasPrefix(name, "FLINT_TEST_ACTION_FORMS_") ||
			strings.HasPrefix(name, "FLINT_TEST_BATCH_EDIT_") ||
			name == "FLINT_TEST_STARTER_BIN" ||
			name == "FLINT_TEST_BROWSER_ASSETS_READY" {
			continue
		}
		env = append(env, entry)
	}
	for k, v := range extraEnv {
		env = append(env, k+"="+v)
	}
	cmd.Env = env

	out, err := cmd.CombinedOutput()
	return string(out), err
}

func validMatrixEnv(group string) map[string]string {
	return map[string]string{
		"FLINT_TEST_" + group + "_REACT_POSTGRES_URL": "postgres://127.0.0.1:5432/flint_react_pg",
		"FLINT_TEST_" + group + "_VUE_POSTGRES_URL":   "postgresql://127.0.0.1:5432/flint_vue_pg",
		"FLINT_TEST_" + group + "_REACT_MYSQL_URL":    "mysql://127.0.0.1:3306/flint_react_my",
		"FLINT_TEST_" + group + "_VUE_MYSQL_URL":      "mysql://127.0.0.1:3306/flint_vue_my",
	}
}

func TestBrowserFixtureNames(t *testing.T) {
	for _, group := range []string{"SECTIONS", "ACTION_FORMS", "BATCH_EDIT"} {
		for key, dsn := range validMatrixEnv(group) {
			t.Run(key, func(t *testing.T) {
				t.Setenv("FLINT_TEST_SQL_FIXTURE", key)
				t.Setenv(key, dsn)
				t.Setenv("DATABASE_URL", dsn)
				if got := browserFixtureDSN(t); got != dsn {
					t.Fatalf("wrong browser database for %s", key)
				}
			})
		}
	}
}

func TestSQLMatrixRunnerRejectsInvalidArguments(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing suite", []string{"--dry-run"}, "Missing suite name"},
		{"unknown suite", []string{"--dry-run", "unknown"}, "Unknown suite: unknown"},
		{"unknown engine", []string{"--dry-run", "--engines", "oracle", "sections"}, "Unsupported engine: oracle"},
		{"duplicate engine", []string{"--dry-run", "--engines", "sqlite,sqlite", "sections"}, "Duplicate engine: sqlite"},
		{"unknown client", []string{"--dry-run", "--clients", "svelte", "sections"}, "Unsupported client: svelte"},
		{"duplicate client", []string{"--dry-run", "--clients", "react,react", "sections"}, "Duplicate client: react"},
		{"unknown flag", []string{"--bogus", "sections"}, "Unknown option: --bogus"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			out, err := runSQLMatrix(t, nil, tc.args...)
			if err == nil {
				t.Fatalf("expected failure for %v, got output:\n%s", tc.args, out)
			}
			if !strings.Contains(out, tc.want) {
				t.Fatalf("output %q did not contain %q", out, tc.want)
			}
		})
	}
}

func TestSQLMatrixRunnerValidatesFixtureURLsAndDistinctDBNames(t *testing.T) {
	t.Parallel()

	t.Run("missing postgres env", func(t *testing.T) {
		t.Parallel()
		out, err := runSQLMatrix(t, nil, "--dry-run", "--engines", "sql", "sections")
		if err == nil || !strings.Contains(out, "Set FLINT_TEST_SECTIONS_REACT_POSTGRES_URL") {
			t.Fatalf("expected missing URL error, err=%v out=%q", err, out)
		}
	})

	t.Run("wrong scheme for mysql", func(t *testing.T) {
		t.Parallel()
		env := validMatrixEnv("SECTIONS")
		env["FLINT_TEST_SECTIONS_REACT_MYSQL_URL"] = "postgres://127.0.0.1:5432/flint_react_my"
		out, err := runSQLMatrix(t, env, "--dry-run", "--engines", "sql", "sections")
		if err == nil || !strings.Contains(out, "disposable mysql URL") {
			t.Fatalf("expected mysql scheme rejection, err=%v out=%q", err, out)
		}
	})

	t.Run("nested db path rejected", func(t *testing.T) {
		t.Parallel()
		env := validMatrixEnv("ACTION_FORMS")
		env["FLINT_TEST_ACTION_FORMS_VUE_POSTGRES_URL"] = "postgres://127.0.0.1:5432/bad/path"
		out, err := runSQLMatrix(t, env, "--dry-run", "--engines", "sql", "action-forms")
		if err == nil || !strings.Contains(out, "Invalid database name") {
			t.Fatalf("expected nested DB path rejection, err=%v out=%q", err, out)
		}
	})

	t.Run("duplicate react and vue database name rejected", func(t *testing.T) {
		t.Parallel()
		env := validMatrixEnv("SECTIONS")
		env["FLINT_TEST_SECTIONS_VUE_POSTGRES_URL"] = "postgres://127.0.0.1:5432/flint_react_pg"
		out, err := runSQLMatrix(t, env, "--dry-run", "--engines", "sql", "sections")
		if err == nil || !strings.Contains(out, "Use distinct postgres database names") {
			t.Fatalf("expected duplicate DB rejection, err=%v out=%q", err, out)
		}
	})
}

func TestSQLMatrixRunnerDryRunPlansFullAndPartialMatrices(t *testing.T) {
	t.Parallel()

	t.Run("sections all 6 cells", func(t *testing.T) {
		t.Parallel()
		env := validMatrixEnv("SECTIONS")
		out, err := runSQLMatrix(t, env, "--dry-run", "--engines", "all", "sections")
		if err != nil {
			t.Fatalf("dry-run sections failed: %v\n%s", err, out)
		}
		for _, want := range []string{
			"=== Flint SQL Matrix Summary (suite: sections) ===",
			"starter binary:",
			"Dry run: 6 selected cells planned, 0 unselected.",
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("missing %q in output:\n%s", want, out)
			}
		}
	})

	t.Run("sections sqlite react only marks unselected explicitly", func(t *testing.T) {
		t.Parallel()
		out, err := runSQLMatrix(t, map[string]string{
			"FLINT_TEST_STARTER_BIN":          "/tmp/prebuilt-starter",
			"FLINT_TEST_BROWSER_ASSETS_READY": "1",
		}, "--dry-run", "--engines", "sqlite", "--clients", "react", "sections")
		if err != nil {
			t.Fatalf("dry-run partial sections failed: %v\n%s", err, out)
		}
		for _, want := range []string{
			"starter assets: reuse (FLINT_TEST_BROWSER_ASSETS_READY=1)",
			"starter binary: reuse (/tmp/prebuilt-starter)",
			"SKIPPED (unselected)",
			"Dry run: 1 selected cells planned, 5 unselected.",
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("missing %q in output:\n%s", want, out)
			}
		}
	})

	t.Run("action-forms single consumer build across all engines", func(t *testing.T) {
		t.Parallel()
		env := validMatrixEnv("ACTION_FORMS")
		out, err := runSQLMatrix(t, env, "--dry-run", "--engines", "sql", "action-forms")
		if err != nil {
			t.Fatalf("dry-run action-forms failed: %v\n%s", err, out)
		}
		for _, want := range []string{
			"test-clean-consumer.sh action-forms-matrix",
			"=== Flint SQL Matrix Summary (suite: action-forms) ===",
			"Dry run: 4 selected cells planned, 2 unselected.",
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("missing %q in output:\n%s", want, out)
			}
		}
	})
}

func TestSQLMatrixRunnerPreflightFailsFastOnUnreachableDatabase(t *testing.T) {
	t.Parallel()

	env := validMatrixEnv("SECTIONS")
	// Closed loopback port guarantees immediate connection refusal during preflight.
	env["FLINT_TEST_SECTIONS_REACT_POSTGRES_URL"] = "postgres://127.0.0.1:1/flint_react_pg?sslmode=disable"
	out, err := runSQLMatrix(t, env, "--preflight-only", "--engines", "postgres", "--clients", "react", "sections")
	if err == nil {
		t.Fatalf("expected live preflight failure on closed port, got:\n%s", out)
	}
	if !strings.Contains(out, "Preflight FAILED for FLINT_TEST_SECTIONS_REACT_POSTGRES_URL") {
		t.Fatalf("expected clear failing env var diagnostic, got:\n%s", out)
	}
}

func TestSQLMatrixRunnerRejectsWrongSuiteReport(t *testing.T) {
	t.Parallel()
	// Substitute only the browser invocation. Exercise the real selector and report handling.
	npm := filepath.Join(t.TempDir(), "npm")
	const browser = `#!/bin/sh
set -eu
test -z "${FLINT_TEST_ACTION_FORMS:-}"
test -z "${FLINT_TEST_BATCH_EDIT:-}"
test "$FLINT_TEST_SECTIONS" = sqlite
cat >"$PLAYWRIGHT_JSON_OUTPUT_NAME" <<EOF
{"suites":[{"specs":[
  {"file":"sections.spec.js","tests":[{"projectName":"react","status":"expected"}]},
  {"file":"$TEST_SPEC.spec.js","tests":[{"projectName":"react","status":"expected"}]}
]}]}
EOF
`
	if err := os.WriteFile(npm, []byte(browser), 0o700); err != nil { // #nosec G306 -- owner-only test executable.
		t.Fatal(err)
	}
	for _, spec := range []string{"slug", "sections", "action-forms"} {
		out, err := runSQLMatrix(t, map[string]string{
			"NPM": npm, "TEST_SPEC": spec, "FLINT_TEST_BROWSER_ASSETS_READY": "1", "FLINT_TEST_STARTER_BIN": "unused",
			"FLINT_TEST_ACTION_FORMS": "sqlite", "FLINT_TEST_BATCH_EDIT": "mysql",
		}, "--engines", "sqlite", "--clients", "react", "sections")
		if (err == nil) != (spec == "slug") {
			t.Fatalf("report for %s returned %v:\n%s", spec, err, out)
		}
	}
}

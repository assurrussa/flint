#!/bin/sh
set -eu

# Unified runner for Flint browser SQL matrix suites across
# (sqlite, postgres, mysql) x (react, vue).
#
# Key guarantees:
# - Validates fixture URLs, distinct React/Vue database names, and database
#   emptiness BEFORE building starter assets, Go binaries, or consumer bundles.
# - Builds starter web assets and starter Go binary at most once per run
#   (and reuses caller-provided FLINT_TEST_STARTER_BIN / FLINT_TEST_BROWSER_ASSETS_READY).
# - Prints an explicit 6-cell matrix summary table with zero silent skips.

workspace="$(CDPATH='' cd -- "$(dirname "$0")/.." && pwd)"
GO="${GO:-go}"
NPM="${NPM:-npm}"

usage() {
    cat <<'EOF'
Usage: scripts/test-sql-matrix.sh [options] <suite>

Suites:
  sections       Embedded React & Vue independent sections and slug browser suite
  action-forms   Packaged consumer React & Vue action-forms browser suite
  batch-edit     Packaged consumer React & Vue batch-edit browser suite

Options:
  --engines <list>   Comma-separated engines: sqlite,postgres,mysql
                     Aliases: all (sqlite,postgres,mysql), sql (postgres,mysql)
                     Default: sqlite,postgres,mysql
  --clients <list>   Comma-separated clients: react,vue (default: react,vue)
  --preflight-only   Validate SQL fixture URLs and verify databases are empty, then exit
  --dry-run          Validate arguments and fixture URLs, print planned matrix, then exit
  --keep-going       Continue remaining cells after a cell failure (still exits non-zero)
  -h, --help         Show this help text
EOF
}

engines_arg="all"
clients_arg="react,vue"
preflight_only=0
dry_run=0
keep_going=0
suite=""

while [ $# -gt 0 ]; do
    case "$1" in
        --engines)
            [ $# -ge 2 ] || { printf 'Missing value for --engines\n' >&2; exit 2; }
            engines_arg="$2"
            shift 2
            ;;
        --engines=*)
            engines_arg="${1#--engines=}"
            shift
            ;;
        --clients)
            [ $# -ge 2 ] || { printf 'Missing value for --clients\n' >&2; exit 2; }
            clients_arg="$2"
            shift 2
            ;;
        --clients=*)
            clients_arg="${1#--clients=}"
            shift
            ;;
        --preflight-only)
            preflight_only=1
            shift
            ;;
        --dry-run)
            dry_run=1
            shift
            ;;
        --keep-going)
            keep_going=1
            shift
            ;;
        -h|--help)
            usage
            exit 0
            ;;
        -*)
            printf 'Unknown option: %s\n' "$1" >&2
            usage >&2
            exit 2
            ;;
        *)
            if [ -n "$suite" ]; then
                printf 'Unexpected extra argument: %s\n' "$1" >&2
                usage >&2
                exit 2
            fi
            suite="$1"
            shift
            ;;
    esac
done

if [ -z "$suite" ]; then
    printf 'Missing suite name.\n' >&2
    usage >&2
    exit 2
fi

# Add new suites here and to the fixture allowlists in the browser server
# and administrator_directory_fixture_test.go before enabling SQL engines.
suite_mode=""
fixture_group=""
suite_env_var=""
case "$suite" in
    sections)
        suite_mode="starter"
        fixture_group="SECTIONS"
        suite_env_var="FLINT_TEST_SECTIONS"
        ;;
    action-forms)
        suite_mode="consumer"
        fixture_group="ACTION_FORMS"
        suite_env_var="FLINT_TEST_ACTION_FORMS"
        ;;
    batch-edit)
        suite_mode="consumer"
        fixture_group="BATCH_EDIT"
        suite_env_var="FLINT_TEST_BATCH_EDIT"
        ;;
    *)
        printf 'Unknown suite: %s (expected sections, action-forms, or batch-edit)\n' "$suite" >&2
        exit 2
        ;;
esac

case "$engines_arg" in
    all) engines_arg="sqlite,postgres,mysql" ;;
    sql) engines_arg="postgres,mysql" ;;
esac

# Validate and normalize comma-separated lists strictly (no silent drops or duplicates).
engines=""
old_ifs="$IFS"
IFS=","
for raw in $engines_arg; do
    case "$raw" in
        sqlite|postgres|mysql) ;;
        *)
            IFS="$old_ifs"
            printf 'Unsupported engine: %s (expected sqlite, postgres, or mysql)\n' "$raw" >&2
            exit 2
            ;;
    esac
    case " $engines " in
        *" $raw "*)
            IFS="$old_ifs"
            printf 'Duplicate engine: %s\n' "$raw" >&2
            exit 2
            ;;
    esac
    engines="${engines:+$engines }$raw"
done
IFS="$old_ifs"
if [ -z "$engines" ]; then
    printf 'Select at least one engine.\n' >&2
    exit 2
fi

clients=""
clients_csv=""
old_ifs="$IFS"
IFS=","
for raw in $clients_arg; do
    case "$raw" in
        react|vue) ;;
        *)
            IFS="$old_ifs"
            printf 'Unsupported client: %s (expected react or vue)\n' "$raw" >&2
            exit 2
            ;;
    esac
    case " $clients " in
        *" $raw "*)
            IFS="$old_ifs"
            printf 'Duplicate client: %s\n' "$raw" >&2
            exit 2
            ;;
    esac
    clients="${clients:+$clients }$raw"
    clients_csv="${clients_csv:+$clients_csv,}$raw"
done
IFS="$old_ifs"
if [ -z "$clients" ]; then
    printf 'Select at least one client.\n' >&2
    exit 2
fi

upper() {
    printf '%s' "$1" | tr '[:lower:]' '[:upper:]'
}

fixture_var_name() {
    # $1 = client (react|vue), $2 = engine (postgres|mysql)
    printf 'FLINT_TEST_%s_%s_%s_URL' "$fixture_group" "$(upper "$1")" "$(upper "$2")"
}

# Validate DSN scheme and extract single-segment database name without external tools.
extract_db_name() {
    dsn="$1"
    engine="$2"
    var="$3"
    case "$engine" in
        postgres)
            case "$dsn" in
                postgres://*) rest="${dsn#postgres://}" ;;
                postgresql://*) rest="${dsn#postgresql://}" ;;
                *)
                    printf 'Set %s to a disposable postgres URL (postgres:// or postgresql://).\n' "$var" >&2
                    return 1
                    ;;
            esac
            ;;
        mysql)
            case "$dsn" in
                mysql://*) rest="${dsn#mysql://}" ;;
                *)
                    printf 'Set %s to a disposable mysql URL (mysql://).\n' "$var" >&2
                    return 1
                    ;;
            esac
            ;;
        *)
            printf 'Unsupported SQL fixture engine: %s\n' "$engine" >&2
            return 1
            ;;
    esac

    case "$rest" in
        */*) ;;
        *)
            printf 'Set %s to include a single disposable database name in the URL path.\n' "$var" >&2
            return 1
            ;;
    esac

    authority="${rest%%/*}"
    path_and_more="/${rest#*/}"
    dbpath="${path_and_more%%\?*}"
    dbpath="${dbpath%%#*}"
    dbname="${dbpath#/}"

    if [ -z "$authority" ] || [ -z "$dbname" ]; then
        printf 'Set %s to a valid disposable %s URL with host and database name.\n' "$var" "$engine" >&2
        return 1
    fi
    case "$dbname" in
        */*|*[!A-Za-z0-9_-]*)
            printf 'Invalid database name in %s: use a single [A-Za-z0-9_-] segment.\n' "$var" >&2
            return 1
            ;;
    esac
    printf '%s' "$dbname"
}

tmpdir="$(mktemp -d "${TMPDIR:-/tmp}/flint-sql-matrix.XXXXXXXX")"
results_file="$tmpdir/results.tsv"
: > "$results_file"
summary_printed=0
execution_started=0

record_cell() {
    # $1=engine $2=client $3=status $4=passed $5=failed $6=skipped
    printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$1" "$2" "$3" "$4" "$5" "$6" >> "$results_file"
}

print_summary() {
    [ "$summary_printed" = 0 ] || return 0
    summary_printed=1
    python3 - "$suite" "$engines" "$clients" "$results_file" "$dry_run" <<'PY'
import sys
from pathlib import Path

suite, engines_raw, clients_raw, results_path, dry_run = sys.argv[1:6]
selected_engines = set(engines_raw.split())
selected_clients = set(clients_raw.split())

cells = {}
for line in Path(results_path).read_text(encoding="utf-8").splitlines():
    if not line.strip():
        continue
    parts = line.split("\t")
    if len(parts) < 3:
        continue
    engine, client, status = parts[0], parts[1], parts[2]
    passed = int(parts[3]) if len(parts) > 3 and parts[3].isdigit() else 0
    failed = int(parts[4]) if len(parts) > 4 and parts[4].isdigit() else 0
    skipped = int(parts[5]) if len(parts) > 5 and parts[5].isdigit() else 0
    cells[(engine, client)] = (status, passed, failed, skipped)

def format_cell(engine, client):
    if engine not in selected_engines or client not in selected_clients:
        return "SKIPPED (unselected)", "unselected"
    if dry_run == "1":
        return "PLANNED", "planned"
    entry = cells.get((engine, client))
    if not entry:
        return "NOT RUN", "not_run"
    status, passed, failed, skipped = entry
    total = passed + failed + skipped
    if status == "PASS":
        if total > 0:
            return f"PASS ({passed}/{total})", "pass"
        return "PASS", "pass"
    if status == "FAIL":
        if total > 0:
            return f"FAIL ({passed}/{total}, {failed} fail, {skipped} skip)", "fail"
        return "FAIL", "fail"
    return status, "fail"

print()
print(f"=== Flint SQL Matrix Summary (suite: {suite}) ===")
print(f"{'Engine':<10} | {'React':<28} | {'Vue':<28}")
print(f"{'-'*10}-+-{'-'*28}-+-{'-'*28}")

selected_total = 0
passed_cells = 0
failed_cells = 0
unselected_cells = 0
not_run_cells = 0
planned_cells = 0

for engine in ("sqlite", "postgres", "mysql"):
    r_text, r_kind = format_cell(engine, "react")
    v_text, v_kind = format_cell(engine, "vue")
    print(f"{engine:<10} | {r_text:<28} | {v_text:<28}")
    for kind in (r_kind, v_kind):
        if kind == "unselected":
            unselected_cells += 1
        else:
            selected_total += 1
            if kind == "pass":
                passed_cells += 1
            elif kind == "fail":
                failed_cells += 1
            elif kind == "not_run":
                not_run_cells += 1
            elif kind == "planned":
                planned_cells += 1

if dry_run == "1":
    print(f"Dry run: {planned_cells} selected cells planned, {unselected_cells} unselected.")
else:
    print(
        f"Result: {passed_cells}/{selected_total} selected cells passed "
        f"({failed_cells} failed, {not_run_cells} not run, {unselected_cells} unselected)."
    )
PY
}

cleanup() {
    rc=$?
    if [ "$execution_started" = 1 ]; then
        print_summary || true
    fi
    rm -rf "$tmpdir"
    exit "$rc"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# Step 1: Fail-fast preflight for all selected external SQL fixtures.
preflight_sql_fixtures() {
    sql_checked=0
    preflight_jobs=""
    for engine in $engines; do
        [ "$engine" != "sqlite" ] || continue
        seen_dbs=""
        for client in $clients; do
            var="$(fixture_var_name "$client" "$engine")"
            dsn="$(printenv "$var" || true)"
            if [ -z "$dsn" ]; then
                printf 'Set %s to a disposable %s test database.\n' "$var" "$engine" >&2
                return 1
            fi
            dbname="$(extract_db_name "$dsn" "$engine" "$var")"
            case " $seen_dbs " in
                *" $dbname "*)
                    printf 'Use distinct %s database names for React and Vue (collision on %s via %s).\n' \
                        "$engine" "$dbname" "$var" >&2
                    return 1
                    ;;
            esac
            seen_dbs="${seen_dbs:+$seen_dbs }$dbname"

            if [ "$dry_run" = 1 ]; then
                printf '[dry-run] preflight %s (%s/%s, db=%s)\n' "$var" "$engine" "$client" "$dbname"
            else
                preflight_jobs="${preflight_jobs}${preflight_jobs:+ }${engine}:${client}:${var}"
            fi
            sql_checked=$((sql_checked + 1))
        done
    done
    if [ "$sql_checked" -gt 0 ] && [ "$dry_run" = 0 ]; then
        preflight_bin="$tmpdir/preflight.test"
        "$GO" -C "$workspace/examples/starter" test -c -o "$preflight_bin" .
        pids=""
        for entry in $preflight_jobs; do
            engine="${entry%%:*}"
            rest="${entry#*:}"
            client="${rest%%:*}"
            var="${rest#*:}"
            dsn="$(printenv "$var")"
            printf 'Preflight: checking %s (%s/%s) is reachable and empty...\n' "$var" "$engine" "$client"
            log="$tmpdir/preflight-$engine-$client.log"
            (
                cd "$workspace/examples/starter" && \
                FLINT_TEST_SQL_FIXTURE="$var" \
                DATABASE_URL="$dsn" \
                FLINT_TEST_CHECK_BROWSER_DB=1 \
                "$preflight_bin" -test.count=1 -test.v -test.run '^TestCheckBrowserDatabase$'
            ) >"$log" 2>&1 &
            pids="${pids}${pids:+ }$!:${engine}:${client}:${var}"
        done
        preflight_failed=0
        for entry in $pids; do
            pid="${entry%%:*}"
            rest="${entry#*:}"
            engine="${rest%%:*}"
            rest="${rest#*:}"
            client="${rest%%:*}"
            var="${rest#*:}"
            log="$tmpdir/preflight-$engine-$client.log"
            if ! wait "$pid" || ! grep -q '^--- PASS: TestCheckBrowserDatabase (' "$log"; then
                printf 'Preflight FAILED for %s (%s/%s):\n' "$var" "$engine" "$client" >&2
                cat "$log" >&2
                preflight_failed=1
            fi
        done
        if [ "$preflight_failed" -ne 0 ]; then
            return 1
        fi
        printf 'Preflight passed: %d disposable SQL database(s) verified empty.\n' "$sql_checked"
    fi
}

preflight_sql_fixtures

if [ "$preflight_only" = 1 ]; then
    exit 0
fi

execution_started=1

if [ "$dry_run" = 1 ]; then
    if [ "$suite_mode" = "starter" ]; then
        if [ "${FLINT_TEST_BROWSER_ASSETS_READY:-0}" = 1 ]; then
            printf '[dry-run] starter assets: reuse (FLINT_TEST_BROWSER_ASSETS_READY=1)\n'
        else
            printf '[dry-run] starter assets: %s --prefix examples/starter/web run build\n' "$NPM"
        fi
        if [ -n "${FLINT_TEST_STARTER_BIN:-}" ]; then
            printf '[dry-run] starter binary: reuse (%s)\n' "$FLINT_TEST_STARTER_BIN"
        else
            printf '[dry-run] starter binary: %s -C examples/starter build (once for all cells)\n' "$GO"
        fi
    else
        printf '[dry-run] consumer build: sh examples/starter/web/test-clean-consumer.sh %s-matrix (engines=%s clients=%s)\n' \
            "$suite" "$engines" "$clients"
    fi
    for engine in $engines; do
        for client in $clients; do
            printf '[dry-run] cell: suite=%s engine=%s client=%s\n' "$suite" "$engine" "$client"
        done
    done
    print_summary
    exit 0
fi

# Parse Playwright JSON report for one or more clients and append to $results_file.
# Returns non-zero if any expected client failed or executed zero passing tests.
ingest_playwright_report() {
    report_path="$1"
    engine="$2"
    expected_clients="$3"
    exit_code="$4"
    python3 - "$report_path" "$engine" "$expected_clients" "$exit_code" "$results_file" "$suite" <<'PY'
import json
import sys
from pathlib import Path

report_path, engine, expected_raw, exit_code_raw, results_path, expected_suite = sys.argv[1:7]
expected_clients = expected_raw.split()
exit_code = int(exit_code_raw)

counts = {client: [0, 0, 0] for client in expected_clients}  # [passed, failed, skipped]
required = {f"{expected_suite}.spec.js"}
if expected_suite == "sections":
    required.add("slug.spec.js")
missing = {client: required.copy() for client in expected_clients}

def normalize_project(name: str) -> str:
    if name.startswith("custom-"):
        return name[len("custom-"):]
    return name

def walk_suite(suite):
    for spec in suite.get("specs", []):
        for test in spec.get("tests", []):
            project = normalize_project(test.get("projectName", ""))
            if project not in counts:
                continue
            filename = Path(spec.get("file", "")).name
            if filename not in required:
                counts[project][1] += 1
                continue
            status = test.get("status", "")
            if status in ("expected", "flaky"):
                missing[project].discard(filename)
                counts[project][0] += 1
            elif status == "skipped":
                counts[project][2] += 1
            else:
                counts[project][1] += 1
    for child in suite.get("suites", []):
        walk_suite(child)

report_file = Path(report_path)
parsed = False
if report_file.is_file() and report_file.stat().st_size > 0:
    try:
        data = json.loads(report_file.read_text(encoding="utf-8"))
        for root_suite in data.get("suites", []):
            walk_suite(root_suite)
        parsed = True
    except Exception:
        parsed = False

overall_ok = True
with Path(results_path).open("a", encoding="utf-8") as out:
    for client in expected_clients:
        passed, failed, skipped = counts[client]
        if missing[client]:
            print(f"{engine}/{client} missing passing specs: {', '.join(sorted(missing[client]))}", file=sys.stderr)
            overall_ok = False
        # Fail closed on non-zero exit, failed tests, or silent 0-pass skips.
        if parsed and exit_code == 0 and failed == 0 and not missing[client] and skipped == 0:
            status = "PASS"
        else:
            status = "FAIL"
            overall_ok = False
        out.write(f"{engine}\t{client}\t{status}\t{passed}\t{failed}\t{skipped}\n")

sys.exit(0 if overall_ok else 1)
PY
}

# Only the selected suite can choose the database and the Playwright spec.
# Keep its client/engine URL variables intact for preflight and the server.
unset FLINT_TEST_ACTION_FORMS FLINT_TEST_BATCH_EDIT FLINT_TEST_SECTIONS
unset FLINT_TEST_STAFF_PROFILES FLINT_TEST_TREE_PICKER FLINT_TEST_GALLERY

# Clean browser environment matching Makefile BROWSER_ENV.
export DB_WRITE_URL=
export DB_READ_HOSTS=
export FLINT_SSO_ISSUER= FLINT_OIDC_ISSUER=
export FLINT_AUTH_MAILER=
export FLINT_REALTIME=false
export MAIL_MAILER=log
export QUEUE_CONNECTION=sync

overall_status=0

if [ "$suite_mode" = "starter" ]; then
    if [ "${FLINT_TEST_BROWSER_ASSETS_READY:-0}" != 1 ]; then
        printf 'Building starter web assets once...\n'
        "$NPM" --prefix "$workspace/examples/starter/web" run build
        export FLINT_TEST_BROWSER_ASSETS_READY=1
    fi
    if [ -z "${FLINT_TEST_STARTER_BIN:-}" ]; then
        printf 'Building starter binary once...\n'
        "$GO" -C "$workspace/examples/starter" build -o "$tmpdir/starter" .
        export FLINT_TEST_STARTER_BIN="$tmpdir/starter"
    fi

    engine_count=0
    for _e in $engines; do engine_count=$((engine_count + 1)); done

    if [ "$engine_count" -gt 1 ] && [ "${FLINT_TEST_SERIAL:-0}" != 1 ]; then
        ports_raw="$(python3 - "$engine_count" <<'PY'
import socket, sys
n = int(sys.argv[1]) * 2
socks = []
try:
    out = []
    for _ in range(n):
        s = socket.socket()
        s.bind(('127.0.0.1', 0))
        socks.append(s)
        out.append(str(s.getsockname()[1]))
    print(' '.join(out))
finally:
    for s in socks:
        s.close()
PY
)"
        set -- $ports_raw
        base_profile="${FLINT_CHECK_PROFILE:-sqlmatrix_$$}"
        pids=""
        for engine in $engines; do
            rport="$1"; vport="$2"; shift 2
            report="$tmpdir/report-$engine.json"
            log="$tmpdir/engine-$engine.log"
            rm -f "$report"
            (
                env "$suite_env_var=$engine" \
                    FLINT_TEST_CLIENTS="$clients_csv" \
                    FLINT_REACT_PORT="$rport" \
                    FLINT_VUE_PORT="$vport" \
                    FLINT_CHECK_PROFILE="${base_profile}_${engine}" \
                    PLAYWRIGHT_JSON_OUTPUT_NAME="$report" \
                    "$NPM" --prefix "$workspace/examples/starter/web" run test:browser -- --reporter=list,json
            ) >"$log" 2>&1 &
            pids="${pids}${pids:+ }$!:${engine}"
        done
        for entry in $pids; do
            pid="${entry%%:*}"
            engine="${entry#*:}"
            rc=0
            wait "$pid" || rc=$?
            printf '\n--- Running %s on %s (%s) ---\n' "$suite" "$engine" "$clients_csv"
            cat "$tmpdir/engine-$engine.log"
            if ! ingest_playwright_report "$tmpdir/report-$engine.json" "$engine" "$clients" "$rc"; then
                overall_status=1
            fi
        done
    else
        for engine in $engines; do
            printf '\n--- Running %s on %s (%s) ---\n' "$suite" "$engine" "$clients_csv"
            report="$tmpdir/report-$engine.json"
            rm -f "$report"
            rc=0
            env "$suite_env_var=$engine" \
                FLINT_TEST_CLIENTS="$clients_csv" \
                PLAYWRIGHT_JSON_OUTPUT_NAME="$report" \
                "$NPM" --prefix "$workspace/examples/starter/web" run test:browser -- --reporter=list,json || rc=$?
            if ! ingest_playwright_report "$report" "$engine" "$clients" "$rc"; then
                overall_status=1
                if [ "$keep_going" = 0 ]; then
                    break
                fi
            fi
        done
    fi
else
    # Packaged consumer suite (builds consumer binary and React/Vue SDK bundles once).
    rc=0
    FLINT_CONSUMER_ENGINES="$engines" \
        FLINT_CONSUMER_CLIENTS="$clients" \
        FLINT_MATRIX_RESULTS_FILE="$results_file" \
        FLINT_MATRIX_KEEP_GOING="$keep_going" \
        sh "$workspace/examples/starter/web/test-clean-consumer.sh" "${suite}-matrix" || rc=$?
    if [ "$rc" -ne 0 ]; then
        overall_status=1
    fi
fi

print_summary
exit "$overall_status"

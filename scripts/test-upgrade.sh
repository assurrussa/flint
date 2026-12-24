#!/bin/sh
set -eu

root="$(CDPATH='' cd -- "$(dirname "$0")/.." && pwd)"
unset FLINT_MATRIX_ENGINES
rc_source=
rc_target=
case "${1:-}" in
    --matrix)
        : "${FLINT_TEST_UPGRADE_TO:=HEAD}"
        FLINT_TEST_UPGRADE_FROM="$(python3 -B "$root/scripts/release_policy.py" "${FLINT_TEST_UPGRADE_FROM:-}" "$FLINT_TEST_UPGRADE_TO")"
        case "$FLINT_TEST_UPGRADE_FROM" in
            refs/tags/v*-rc.*)
                rc_source="${FLINT_TEST_UPGRADE_FROM#refs/tags/}"
                case "$FLINT_TEST_UPGRADE_TO" in
                    refs/tags/*|v[0-9]*)
                        rc_target="${FLINT_TEST_UPGRADE_TO#refs/tags/}"
                        FLINT_TEST_UPGRADE_TO="refs/tags/$rc_target" ;;
                esac ;;
        esac
        if [ "$#" -gt 2 ]; then
            echo 'Use --matrix for all engines or specify exactly one engine' >&2
            exit 1
        fi
        if [ -n "${FLINT_TEST_UPGRADE_FIXTURE_KEEP_SDK:-}" ]; then
            echo 'The matrix requires two unmodified releases' >&2
            exit 1
        fi
        case "${2:-}" in
            '') export FLINT_MATRIX_ENGINES='sqlite postgres mysql' ;;
            sqlite|postgres|mysql) export FLINT_MATRIX_ENGINES="$2" ;;
            *) echo 'Expected sqlite, postgres or mysql' >&2; exit 1 ;;
        esac
        ;;
    '') : "${FLINT_TEST_UPGRADE_FROM:?Select a trusted local Flint commit to upgrade from}" ;;
    *) echo 'Expected --matrix [sqlite|postgres|mysql]' >&2; exit 1 ;;
esac
work="$(mktemp -d "${TMPDIR:-/tmp}/flint-upgrade.XXXXXXXX")"
trap 'rm -rf "$work"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
cd "$root"
python3 -B scripts/test_upgrade_client.py

checkout() {
    commit="$(git rev-parse --verify --end-of-options "$1^{commit}")"
    printf '%s: %s\n' "$2" "$commit"
    git archive --output="$work/$2.tar" "$commit"
    mkdir "$work/$2"
    tar -C "$work/$2" -xf "$work/$2.tar"
}

checkout "$FLINT_TEST_UPGRADE_FROM" previous
export FLINT_TEST_UPGRADE_FROM="$commit"
current="$root"
if [ -n "${FLINT_TEST_UPGRADE_TO:-}" ]; then
    checkout "$FLINT_TEST_UPGRADE_TO" current
    export FLINT_TEST_UPGRADE_TO="$commit"
    current="$work/current"
else
    printf 'current: working tree at %s\n' "$(git rev-parse HEAD)"
fi

# Mixed test fixtures are deliberately separate from a real release pair.
if [ -n "${FLINT_TEST_UPGRADE_FIXTURE_KEEP_SDK:-}" ]; then
    : "${FLINT_TEST_UPGRADE_TO:?A mixed SDK fixture needs a pinned target}"
    keep="$FLINT_TEST_UPGRADE_FIXTURE_KEEP_SDK"
    case "$keep" in react) change=vue ;; vue) change=react ;; *) echo "Expected react or vue" >&2; exit 1 ;; esac
    if cmp -s "$work/previous/ui/sdk/flint-$change.tgz" "$current/ui/sdk/flint-$change.tgz"; then
        echo "Mixed SDK fixture requires a changed $change archive" >&2
        exit 1
    fi
    printf 'Synthetic fixture: keeping %s SDK from previous, changing %s only\n' "$keep" "$change"
    cp "$work/previous/ui/sdk/flint-$keep.tgz" "$current/ui/sdk/"
    cp "$work/previous/ui/scaffold/$keep/package-lock.json" "$current/ui/scaffold/$keep/"
fi

# Keep the toolchain outside the scratch cache. Only our two virtual releases
# bypass sumdb. Third-party dependencies still use their normal checksums.
export GOWORK=off
toolchain="$(go env GOROOT)"
shared="$(go env GOMODCACHE)"
export PATH="$toolchain/bin:$PATH"
export GOPROXY="file://$work/proxy,file://$shared/cache/download,${GOPROXY:-https://proxy.golang.org}"
export GONOPROXY=none GONOSUMDB="github.com/assurrussa/flint,github.com/assurrussa/flint/*"
export GOMODCACHE="$work/mod" GOFLAGS="${GOFLAGS:-} -modcacherw -trimpath"
python3 -B -u scripts/test-upgrade.py "$work" "$current" "$rc_source" "$rc_target"

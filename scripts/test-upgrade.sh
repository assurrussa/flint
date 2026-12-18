#!/bin/sh
set -eu

: "${FLINT_TEST_UPGRADE_FROM:?Select a trusted local Flint commit to upgrade from}"
root="$(CDPATH='' cd -- "$(dirname "$0")/.." && pwd)"
work="$(mktemp -d "${TMPDIR:-/tmp}/flint-upgrade.XXXXXXXX")"
trap 'rm -rf "$work"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
cd "$root"
export GOCACHE="$work/build"
python3 -B scripts/test_upgrade_client.py

checkout() {
    commit="$(git rev-parse --verify --end-of-options "$1^{commit}")"
    printf '%s: %s\n' "$2" "$commit"
    git archive --output="$work/$2.tar" "$commit"
    mkdir "$work/$2"
    tar -C "$work/$2" -xf "$work/$2.tar"
}

checkout "$FLINT_TEST_UPGRADE_FROM" previous
current="$root"
if [ -n "${FLINT_TEST_UPGRADE_TO:-}" ]; then
    checkout "$FLINT_TEST_UPGRADE_TO" current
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
export GONOPROXY=none GONOSUMDB=github.com/assurrussa/flint
export GOMODCACHE="$work/mod" GOFLAGS="${GOFLAGS:-} -modcacherw -trimpath"
python3 -B -u scripts/test-upgrade.py "$work" "$current"

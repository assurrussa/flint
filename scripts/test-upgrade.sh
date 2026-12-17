#!/bin/sh
set -eu

: "${FLINT_TEST_UPGRADE_FROM:?Select a trusted local Flint commit to upgrade from}"
root="$(CDPATH='' cd -- "$(dirname "$0")/.." && pwd)"
work="$(mktemp -d "${TMPDIR:-/tmp}/flint-upgrade.XXXXXXXX")"
trap 'rm -rf "$work"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
cd "$root"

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

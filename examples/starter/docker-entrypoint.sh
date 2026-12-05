#!/bin/sh
set -eu

# Keep the serve decision aligned with bootstrap.servesHTTP and Laravel CLI
# argument handling so valid server flags cannot skip startup migrations.
starts_server() {
    for arg do
        case "$arg" in
            --help|-help|-h) return 1 ;;
        esac
    done
    for arg do
        case "$arg" in
            serve) return 0 ;;
            -*) ;;
            *) return 1 ;;
        esac
        flag=${arg#-}
        flag=${flag#-}
        case "${flag%%=*}" in
            q|quiet|v|vv|vvv|verbose|n|no-interaction) ;;
            *) return 0 ;;
        esac
    done
    return 0
}

if [ "$#" -eq 0 ]; then
    set -- serve
fi

if starts_server "$@"; then
    : "${APP_KEY:?set APP_KEY to a stable encryption key}"
    printf 'Flint starter revision %s\n' "$(cat /app/revision)"
    case "${FLINT_AUTO_MIGRATE:-true}" in
        true) flint-starter migrate --force ;;
        false) ;;
        *) printf 'FLINT_AUTO_MIGRATE must be true or false\n' >&2; exit 2 ;;
    esac
fi

exec flint-starter "$@"

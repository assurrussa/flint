#!/bin/sh
set -eu

# Keep the serve decision aligned with bootstrap.ServesHTTP and Laravel CLI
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

binary=flint-starter
if starts_server "$@"; then
    : "${APP_KEY:?set APP_KEY to a stable encryption key}"
    case "${FLINT_STARTER_VIDEO:-false}" in
        true)
            binary=flint-starter-video
            command -v "$binary" >/dev/null 2>&1 || {
                printf '%s\n' 'Rebuild the image with FLINT_STARTER_VIDEO=true before enabling video.' >&2
                exit 2
            }
            ;;
        false) ;;
        *) printf '%s\n' 'FLINT_STARTER_VIDEO must be true or false' >&2; exit 2 ;;
    esac
    printf 'Flint starter revision %s\n' "$(cat /app/revision)"
    case "${FLINT_AUTO_MIGRATE:-true}" in
        true) "$binary" migrate --force ;;
        false) ;;
        *) printf 'FLINT_AUTO_MIGRATE must be true or false\n' >&2; exit 2 ;;
    esac
fi

exec "$binary" "$@"

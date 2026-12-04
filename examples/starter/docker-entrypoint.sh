#!/bin/sh
set -eu

if [ "$#" -eq 0 ]; then
    set -- serve
fi

if [ "$1" = serve ]; then
    : "${APP_KEY:?set APP_KEY to a stable encryption key}"
    printf 'Flint starter revision %s\n' "$(cat /app/revision)"
    flint-starter migrate --force
fi

exec flint-starter "$@"

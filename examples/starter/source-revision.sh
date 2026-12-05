#!/bin/sh
set -eu

requested=${1:-}
branch_file=${2:-}
requested_branch=${3:-}
revision=''
branch=''
if [ -f .git/HEAD ]; then
    IFS= read -r head < .git/HEAD
    case "$head" in
        'ref: '*)
            ref=${head#ref: }
            case "$ref" in refs/heads/*) branch=${ref#refs/heads/} ;; esac
            if [ -f ".git/$ref" ]; then
                IFS= read -r revision < ".git/$ref"
            elif [ -f .git/packed-refs ]; then
                revision=$(awk -v ref="$ref" '$2 == ref {print $1}' .git/packed-refs)
            fi
            ;;
        *) revision=$head ;;
    esac
fi

if [ -z "$revision" ]; then
    revision=$requested
elif [ -n "$requested" ] && [ "$requested" != "$revision" ]; then
    printf '%s\n' 'FLINT_SOURCE_REVISION differs from the checkout being built.' >&2
    exit 1
fi

case "$revision" in
    ''|*[!0-9a-f]*) revision='' ;;
esac
if [ "${#revision}" -ne 40 ]; then
    printf '%s\n' 'A Git checkout or a full FLINT_SOURCE_REVISION is required to build the Flint starter.' >&2
    exit 1
fi
if [ -n "$branch_file" ]; then
    printf '%s\n' "${branch:-$requested_branch}" > "$branch_file"
fi
printf '%s\n' "$revision"

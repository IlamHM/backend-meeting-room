#!/bin/sh
set -eu

cd "$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
provider=${1:-}
if [ "$#" -ne 1 ] || { [ "$provider" != docker ] && [ "$provider" != podman ]; }; then
    echo 'Usage: sh deploy.sh docker|podman' >&2
    exit 1
fi
if ! command -v "$provider" >/dev/null 2>&1; then
    echo 'Selected container provider is not installed or not in PATH.' >&2
    exit 1
fi
if ! "$provider" compose version >/dev/null 2>&1; then
    echo 'Compose is unavailable for the selected provider.' >&2
    exit 1
fi
SEED_PASSWORD=${SEED_PASSWORD:-}
if [ "${#SEED_PASSWORD}" -lt 12 ]; then
    echo 'Set SEED_PASSWORD in the environment to at least 12 characters.' >&2
    exit 1
fi
export SEED_PASSWORD
if ! "$provider" compose -f compose.yaml config --quiet >/dev/null 2>&1; then
    echo 'Compose configuration validation failed; check .env and provider compatibility.' >&2
    exit 1
fi
exec "$provider" compose -f compose.yaml up --build -d

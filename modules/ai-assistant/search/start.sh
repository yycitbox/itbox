#!/bin/sh
# Nothing is signed that outlives the container, so a new key each start will do.
SEARXNG_SECRET=$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')
export SEARXNG_SECRET
export SEARXNG_SETTINGS_PATH=/usr/local/searxng/itbox-settings.yml
exec /usr/local/searxng/entrypoint.sh "$@"

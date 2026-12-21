#!/bin/sh
# Puts the real public URLs into a web app image built with placeholders.
#
# Next.js inlines NEXT_PUBLIC_* values at build time. The image is built with
# placeholder URLs (see the Dockerfile), and this script replaces them when the
# container starts, so one image serves any domain:
#
#   TEXAU_APP_URL      public URL of the web app       -> NEXT_PUBLIC_APP_URL
#   TEXAU_API_URL      public URL of the backend       -> NEXT_PUBLIC_API_URL (+ /api/v1)
#   TEXAU_STORAGE_URL  public URL of object storage    -> NEXT_PUBLIC_STORAGE_URL
#                      (optional; defaults to TEXAU_API_URL)
#
# Each is an origin: scheme, host and optional port, no path. An image built
# with real URLs (build args) has no placeholders, and this script changes
# nothing. A container keeps the URLs it first started with; compose
# recreates the container when they change.
set -eu

APP_PLACEHOLDER=http://texau-app-url.invalid
API_PLACEHOLDER=http://texau-api-url.invalid
STORAGE_PLACEHOLDER=http://texau-storage-url.invalid
DIR=/app/apps/app
STAMP=$DIR/.texau-runtime-urls

fail() {
  echo "texau-entrypoint: $*" >&2
  exit 1
}

# Origin only: strip one trailing slash; reject a path, query or other scheme.
origin() {
  value=${2%/}
  case "$value" in
    http://* | https://*) ;;
    *) fail "$1 must start with http:// or https:// (got '$2')" ;;
  esac
  rest=${value#*://}
  case "$rest" in
    '' | */* | *\?* | *#* | *' '*) fail "$1 must be an origin like https://app.example.com, with no path (got '$2')" ;;
  esac
  printf '%s' "$value"
}

host_of() {
  printf '%s' "${1#*://}"
}

# Escape a replacement for sed's s|…|…|.
esc() {
  printf '%s' "$1" | sed 's/[|&\\]/\\&/g'
}

app=""
api=""
storage=""
if [ -n "${TEXAU_APP_URL:-}" ]; then app=$(origin TEXAU_APP_URL "$TEXAU_APP_URL"); fi
if [ -n "${TEXAU_API_URL:-}" ]; then api=$(origin TEXAU_API_URL "$TEXAU_API_URL"); fi
if [ -n "${TEXAU_STORAGE_URL:-}" ]; then storage=$(origin TEXAU_STORAGE_URL "$TEXAU_STORAGE_URL"); else storage=$api; fi
wanted="$app $api $storage"

if [ -f "$STAMP" ]; then
  # Restart of a container that already has its URLs.
  if [ "$(cat "$STAMP")" != "$wanted" ]; then
    fail "this container already holds other URLs. Recreate it: docker compose up -d --force-recreate frontend"
  fi
elif grep -rqlF -e "$APP_PLACEHOLDER" -e "$API_PLACEHOLDER" -e "$STORAGE_PLACEHOLDER" "$DIR" 2>/dev/null; then
  [ -n "$app" ] || fail "set TEXAU_APP_URL: this image was built without a fixed app URL"
  [ -n "$api" ] || fail "set TEXAU_API_URL: this image was built without a fixed API URL"

  # Full origins first, then bare hosts (a host shown without its scheme).
  script="s|$APP_PLACEHOLDER|$(esc "$app")|g"
  script="$script;s|$API_PLACEHOLDER|$(esc "$api")|g"
  script="$script;s|$STORAGE_PLACEHOLDER|$(esc "$storage")|g"
  script="$script;s|$(host_of "$APP_PLACEHOLDER")|$(esc "$(host_of "$app")")|g"
  script="$script;s|$(host_of "$API_PLACEHOLDER")|$(esc "$(host_of "$api")")|g"
  script="$script;s|$(host_of "$STORAGE_PLACEHOLDER")|$(esc "$(host_of "$storage")")|g"

  grep -rlF \
    -e "$(host_of "$APP_PLACEHOLDER")" \
    -e "$(host_of "$API_PLACEHOLDER")" \
    -e "$(host_of "$STORAGE_PLACEHOLDER")" \
    "$DIR" | while IFS= read -r file; do
    sed -i "$script" "$file"
  done
  printf '%s' "$wanted" > "$STAMP"
  echo "texau-entrypoint: app $app, api $api, storage $storage"
else
  # Built with real URLs: nothing to replace.
  printf '%s' "$wanted" > "$STAMP"
fi

# Server code that reads these at runtime sees the same values.
if [ -n "$app" ]; then export NEXT_PUBLIC_APP_URL="$app"; fi
if [ -n "$api" ]; then export NEXT_PUBLIC_API_URL="$api/api/v1"; fi
if [ -n "$storage" ]; then export NEXT_PUBLIC_STORAGE_URL="$storage"; fi

exec "$@"

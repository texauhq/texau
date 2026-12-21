#!/bin/bash
# make restore f=backups/<file>.dump: put the database back to a backup taken by make upgrade.
#
#   scripts/restore.sh backups/texau-v0.2.3-20261201T101500Z.dump
#
# Migrations are forward-only (there are no down migrations), so this is the only way back to an
# older version. It stops the app services, DROPS and recreates the database, restores the dump
# into the empty database, and leaves the apps STOPPED. Every write made after the backup is lost.
# YES=1 skips the question. Exit codes: 0 restored, 1 refused or failed.
set -euo pipefail

# Resolve the dump path from where the command was run, before changing to the repository root.
file=${1:-}
[ -n "$file" ] || { echo "usage: scripts/restore.sh backups/<file>.dump" >&2; exit 1; }
case "$file" in /*) ;; *) file="$PWD/$file" ;; esac
[ -f "$file" ] && [ -s "$file" ] || { echo "restore: $file not found or empty" >&2; exit 1; }

root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
cd "$root"

APP_SERVICES="backend workflow frontend"
lock_dir=tmp/upgrade/lock
mkdir -p tmp/upgrade
if ! mkdir "$lock_dir" 2>/dev/null; then
  echo "restore: an upgrade or another restore seems to be running (remove $lock_dir if it is not)" >&2
  exit 1
fi
trap 'rmdir "$lock_dir" 2>/dev/null || true' EXIT

env_value() {
  eval "val=\${$1:-}"
  if [ -z "$val" ] && [ -f .env ]; then
    val=$(grep -E "^$1=" .env | tail -n 1 | cut -d= -f2- || true)
  fi
  printf '%s' "$val" | tr -d '\r' | sed -e 's/^"\(.*\)"$/\1/' -e "s/^'\(.*\)'\$/\1/"
}
db=$(env_value POSTGRES_DB); db=${db:-texaudb}
user=$(env_value POSTGRES_USER); user=${user:-texau}

docker compose version >/dev/null 2>&1 || { echo "restore: Docker Compose v2 is not available" >&2; exit 1; }

if [ "${YES:-0}" != 1 ]; then
  [ -t 0 ] || { echo "restore: not a terminal; set YES=1 to continue" >&2; exit 1; }
  echo "This DROPS the database '$db' and restores $file. Every write made after the backup is lost."
  printf 'Type "restore" to continue: '
  read -r answer || answer=""
  [ "$answer" = restore ] || { echo "restore: cancelled" >&2; exit 1; }
fi

fail() {
  echo "restore: FAILED: $*" >&2
  echo "The app services are stopped and the database may be empty or partly restored. Fix the cause and run this again with the same file; nothing else was changed." >&2
  exit 1
}

echo "Stopping the app services."
# shellcheck disable=SC2086
docker compose stop $APP_SERVICES || fail "could not stop the app services"
docker compose up -d --wait postgres || fail "postgres did not start"
# Read the whole archive before dropping anything: a truncated dump must not cost the database.
docker compose exec -T postgres pg_restore -f /dev/null < "$file" || { echo "restore: $file cannot be read as a pg_dump archive; the database was not touched (the app services are stopped)" >&2; exit 1; }
docker compose exec -T postgres dropdb -U "$user" --force --if-exists "$db" || fail "dropdb failed"
docker compose exec -T postgres createdb -U "$user" "$db" || fail "createdb failed"
docker compose exec -T postgres pg_restore -U "$user" -d "$db" --exit-on-error --single-transaction < "$file" || fail "pg_restore failed"

# The resume record of an upgrade (tmp/upgrade/pending) is left alone: it still names this backup,
# so a later `make upgrade` to the same target within 24 hours can reuse it.

version=$(basename "$file" | sed -n 's/^texau-\(v[0-9][0-9.]*\)-.*\.dump$/\1/p')
echo ""
echo "Restored $file. The app services are stopped."
if [ -n "$version" ]; then
  echo "The backup was taken on $version. Start that version:"
  echo "  git checkout --detach $version"
  echo "  set TEXAU_VERSION=${version#v} in .env"
  echo "  docker compose pull && docker compose up -d --no-build"
  echo "(if that release was built from source because its images are not published, run docker compose build instead of pull and drop --no-build)"
else
  echo "Start the version the backup was taken on (check out its tag and set TEXAU_VERSION in .env), then:"
  echo "  docker compose pull && docker compose up -d --no-build"
fi

#!/bin/sh
# Apply pending SQL migrations and seeds (plain psql, no migration framework).
#
#   DATABASE_URL=postgres://user:pass@host:5432/texaudb scripts/db/migrate.sh
#
# - db/migrations/*.sql run once each, in file-name order, each in its own transaction.
#   A file containing the line "-- migrate:no-transaction" runs outside a transaction
#   (needed for CREATE INDEX CONCURRENTLY).
# - db/seeds/*.sql are idempotent; each runs again whenever its content changes.
# - Applied files are recorded in the schema_migrations table.
#
# Env:
#   DATABASE_URL          required
#   DB_DIR                directory holding migrations/ and seeds/ (default: <repo>/db)
#   MIGRATE_MARK_APPLIED  comma-separated migration file names to record as applied
#                         without running them, e.g. "0001_baseline.sql" when adopting an
#                         existing database whose schema already matches the baseline
#   MIGRATE_KEY_PREFIX    prefix for recorded migration and seed names (default: empty)
#   SKIP_MIGRATIONS       set to 1 to run only seeds
#   SEEDS_ALWAYS          set to 1 to run seeds even when their checksums match
#   SKIP_SEEDS            set to 1 to skip seeds
set -eu

: "${DATABASE_URL:?set DATABASE_URL}"
SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
DB_DIR="${DB_DIR:-$SCRIPT_DIR/../../db}"
key_prefix="${MIGRATE_KEY_PREFIX:-}"
case "$key_prefix" in
  *[!a-zA-Z0-9._/-]*)
    echo "migrate: invalid MIGRATE_KEY_PREFIX" >&2
    exit 1
    ;;
esac

export PGOPTIONS="${PGOPTIONS:-} -c client_min_messages=warning"
run_psql() { psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -q -X "$@"; }
run_file() { run_psql -o /dev/null "$@"; }
query() { run_psql -At -c "$1"; }

run_psql -c "CREATE TABLE IF NOT EXISTS public.schema_migrations (
  name text PRIMARY KEY,
  checksum text NOT NULL,
  applied_at timestamptz NOT NULL DEFAULT now()
)"

apply_migrations() {
  if [ -n "${MIGRATE_MARK_APPLIED:-}" ]; then
    echo "$MIGRATE_MARK_APPLIED" | tr ',' '\n' | while read -r name; do
      [ -z "$name" ] && continue
      file="$DB_DIR/migrations/$name"
      [ -f "$file" ] || { echo "migrate: $file not found" >&2; exit 1; }
      sum=$(md5sum "$file" | cut -d' ' -f1)
      key="${key_prefix}migrations/$name"
      query "INSERT INTO public.schema_migrations (name, checksum) VALUES ('$key', '$sum') ON CONFLICT (name) DO NOTHING" >/dev/null
      echo "migrate: marked $key as applied"
    done
  fi

  # Refuse to run the baseline over a database that already has a schema but no history.
  applied_count=$(query "SELECT count(*) FROM public.schema_migrations WHERE starts_with(name, '${key_prefix}migrations/')")
  has_schema=$(query "SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'User'")
  if [ "$applied_count" = "0" ] && [ "$has_schema" != "0" ]; then
    echo "migrate: database already has tables but no migration history." >&2
    echo "migrate: if its schema matches the baseline, rerun with MIGRATE_MARK_APPLIED=0001_baseline.sql" >&2
    exit 1
  fi

  for file in "$DB_DIR"/migrations/*.sql; do
    [ -f "$file" ] || continue
    name="${key_prefix}migrations/$(basename "$file")"
    if [ -n "$(query "SELECT 1 FROM public.schema_migrations WHERE name = '$name'")" ]; then
      continue
    fi
    sum=$(md5sum "$file" | cut -d' ' -f1)
    echo "migrate: applying $name"
    if grep -q '^-- migrate:no-transaction' "$file"; then
      run_file -f "$file"
    else
      run_file --single-transaction -f "$file"
    fi
    query "INSERT INTO public.schema_migrations (name, checksum) VALUES ('$name', '$sum')" >/dev/null
  done
}

if [ "${SKIP_MIGRATIONS:-0}" != "1" ]; then
  apply_migrations
fi

if [ "${SKIP_SEEDS:-0}" != "1" ]; then
  for file in "$DB_DIR"/seeds/*.sql; do
    [ -f "$file" ] || continue
    name="${key_prefix}seeds/$(basename "$file")"
    sum=$(md5sum "$file" | cut -d' ' -f1)
    if [ "${SEEDS_ALWAYS:-0}" != "1" ] &&
       [ "$(query "SELECT checksum FROM public.schema_migrations WHERE name = '$name'")" = "$sum" ]; then
      continue
    fi
    echo "migrate: seeding $name"
    run_file --single-transaction -f "$file"
    query "INSERT INTO public.schema_migrations (name, checksum) VALUES ('$name', '$sum')
           ON CONFLICT (name) DO UPDATE SET checksum = EXCLUDED.checksum, applied_at = now()" >/dev/null
  done
fi

echo "migrate: up to date"

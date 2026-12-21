#!/bin/bash
# Tests for scripts/restore.sh with a stub docker. Run: bash scripts/tests/restore.test.sh
set -u
# Nothing from the caller's environment may change a result.
unset YES POSTGRES_USER POSTGRES_DB
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "${tmp:?}"' EXIT
fail=0
ok() { echo "ok - $1"; }
bad() { echo "not ok - $1" >&2; fail=1; }

repo="$tmp/repo"; mkdir -p "$repo/scripts" "$repo/backups" "$repo/tmp/upgrade" "$tmp/bin"
cp "$root/scripts/restore.sh" "$repo/scripts/"
cat > "$tmp/bin/docker" <<'STUB'
#!/bin/bash
echo "docker $*" >> "$LOG"
case "$*" in
  *"exec -T postgres pg_restore -f /dev/null"*) cat > /dev/null; [ -n "${STUB_BADARCHIVE:-}" ] && exit 1 ;;
  *"exec -T postgres pg_restore"*) cat > /dev/null; [ -n "${STUB_RESTORE_FAIL:-}" ] && exit 1 ;;
  *dropdb*) [ -n "${STUB_DROP_FAIL:-}" ] && exit 1 ;;
  *"compose stop"*) [ -n "${STUB_STOP_FAIL:-}" ] && exit 1 ;;
esac
exit 0
STUB
chmod +x "$tmp/bin/docker"
printf 'PGDMP' > "$repo/backups/texau-v0.2.3-20261201T101500Z.dump"
: > "$repo/backups/empty.dump"
export LOG="$tmp/log"
run() { : > "$LOG"; touch "$repo/tmp/upgrade/pending"; (cd "$repo" && PATH="$tmp/bin:$PATH" YES=1 bash scripts/restore.sh "$@") < /dev/null > "$tmp/out" 2>&1; CODE=$?; }
rm -rf "${repo:?}/tmp/upgrade/lock"
line_of() { grep -n -- "$1" "$LOG" | head -n 1 | cut -d: -f1; }

run backups/texau-v0.2.3-20261201T101500Z.dump
a=$(line_of "compose stop"); b=$(line_of "up -d --wait postgres"); v=$(line_of "pg_restore -f /dev/null"); c=$(line_of "dropdb"); d=$(line_of "createdb"); e=$(line_of "pg_restore -U")
if [ "$CODE" -eq 0 ] && [ -n "$v" ] && [ -n "$e" ] && [ "$a" -lt "$b" ] && [ "$b" -lt "$v" ] && [ "$v" -lt "$c" ] && [ "$c" -lt "$d" ] && [ "$d" -lt "$e" ]; then ok "order: stop, postgres up, verify archive, dropdb, createdb, pg_restore"; else bad "order: $CODE $a,$b,$v,$c,$d,$e $(cat "$tmp/out")"; fi
if grep -q -- "--exit-on-error --single-transaction" "$LOG" && grep -q -- "dropdb -U texau --force" "$LOG" && ! grep -q "compose up -d --no-build" "$LOG"; then ok "strict pg_restore flags, apps not started"; else bad "flags: $(cat "$LOG")"; fi
if grep -q "git checkout --detach v0.2.3" "$tmp/out" && grep -q "TEXAU_VERSION=0.2.3" "$tmp/out" && grep -q "from source" "$tmp/out" && [ -e "$repo/tmp/upgrade/pending" ]; then ok "names the version to start (including source-built), keeps the resume record"; else bad "message: $(cat "$tmp/out")"; fi

run backups/missing.dump
if [ "$CODE" -eq 1 ] && ! grep -q "docker" "$LOG"; then ok "missing file refused before touching docker"; else bad "missing: $CODE"; fi
run backups/empty.dump
if [ "$CODE" -eq 1 ] && ! grep -q "docker" "$LOG"; then ok "empty file refused"; else bad "empty: $CODE"; fi

export STUB_RESTORE_FAIL=1
run backups/texau-v0.2.3-20261201T101500Z.dump
if [ "$CODE" -eq 1 ] && grep -q "pg_restore failed" "$tmp/out" && grep -q "stopped" "$tmp/out" && [ -e "$repo/tmp/upgrade/pending" ]; then ok "failed pg_restore: exit 1, true state reported"; else bad "restorefail: $CODE $(cat "$tmp/out")"; fi
unset STUB_RESTORE_FAIL
export STUB_DROP_FAIL=1
run backups/texau-v0.2.3-20261201T101500Z.dump
if [ "$CODE" -eq 1 ] && ! grep -q "createdb" "$LOG" && ! grep -q "pg_restore -U" "$LOG"; then ok "failed dropdb: nothing after it runs"; else bad "dropfail: $CODE"; fi
unset STUB_DROP_FAIL

: > "$LOG"
(cd "$repo" && PATH="$tmp/bin:$PATH" bash scripts/restore.sh backups/texau-v0.2.3-20261201T101500Z.dump) < /dev/null > "$tmp/out" 2>&1; CODE=$?
if [ "$CODE" -eq 1 ] && grep -q "YES=1" "$tmp/out" && ! grep -q "compose stop" "$LOG"; then ok "no terminal and no YES=1: refused"; else bad "noyes: $CODE"; fi

# A relative path is resolved from where the command was run.
: > "$LOG"
(cd "$repo/backups" && PATH="$tmp/bin:$PATH" YES=1 bash ../scripts/restore.sh texau-v0.2.3-20261201T101500Z.dump) < /dev/null > "$tmp/out" 2>&1; CODE=$?
if [ "$CODE" -eq 0 ] && grep -q "pg_restore" "$LOG"; then ok "relative dump path resolved from the caller's directory"; else bad "relative: $CODE $(cat "$tmp/out")"; fi

# The upgrade lock is honoured, and released afterwards.
mkdir -p "$repo/tmp/upgrade/lock"
run backups/texau-v0.2.3-20261201T101500Z.dump
if [ "$CODE" -eq 1 ] && grep -q "seems to be running" "$tmp/out" && ! grep -q "docker" "$LOG" && [ -d "$repo/tmp/upgrade/lock" ]; then ok "refuses while the upgrade lock exists and leaves it alone"; else bad "lock: $CODE $(cat "$tmp/out")"; fi
rmdir "$repo/tmp/upgrade/lock"
run backups/texau-v0.2.3-20261201T101500Z.dump
[ "$CODE" -eq 0 ] && [ ! -d "$repo/tmp/upgrade/lock" ] && ok "lock released after a restore" || bad "lock not released: $CODE"

# A directory is refused before touching docker, and a corrupt archive is refused before dropdb.
mkdir -p "$repo/backups/adir"
run backups/adir
if [ "$CODE" -eq 1 ] && ! grep -q "docker" "$LOG"; then ok "directory refused before touching docker"; else bad "dir: $CODE $(cat "$LOG")"; fi
export STUB_BADARCHIVE=1
run backups/texau-v0.2.3-20261201T101500Z.dump
if [ "$CODE" -eq 1 ] && grep -q "pg_restore -f /dev/null" "$LOG" && ! grep -q "dropdb" "$LOG" && grep -q "not touched" "$tmp/out"; then ok "unreadable archive refused before dropdb, database not touched"; else bad "badarchive: $CODE $(cat "$LOG") $(cat "$tmp/out")"; fi
unset STUB_BADARCHIVE

# Variables from the caller's environment do not leak in (the test unsets them above).
exit "$fail"

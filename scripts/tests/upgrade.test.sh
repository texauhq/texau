#!/bin/bash
# Tests for scripts/upgrade.sh with stub git, docker, curl and sleep on PATH, so no Docker, git
# remote or running stack is needed. Run: bash scripts/tests/upgrade.test.sh
# The file runs its cases once per awk found on the machine (the script uses awk).
set -u

root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)

# Only the upgrade-notes extraction uses awk, so the whole suite runs under the first awk found
# and only the cases up to the happy path (TEST_AWK_SUBSET=1) under the others.
if [ -z "${TEST_AWK_NAME:-}" ]; then
  shim=$(mktemp -d)
  trap 'rm -rf "${shim:?}"' EXIT
  status=0
  ran=0
  for impl in gawk mawk original-awk nawk busybox; do
    bin=$(command -v "$impl" 2>/dev/null) || continue
    if [ "$impl" = busybox ]; then "$bin" awk 'BEGIN{exit 0}' >/dev/null 2>&1 || continue; fi
    ran=$((ran + 1))
    mkdir "$shim/bin$ran"
    if [ "$impl" = busybox ]; then
      printf '#!/bin/sh\nexec %s awk "$@"\n' "$bin" > "$shim/bin$ran/awk"; chmod +x "$shim/bin$ran/awk"
    else
      ln -s "$bin" "$shim/bin$ran/awk"
    fi
    subset=""
    [ "$ran" -gt 1 ] && subset=1
    echo "== awk: $impl ($bin)${subset:+ (awk-dependent cases only)}"
    PATH="$shim/bin$ran:$PATH" TEST_AWK_NAME=$impl TEST_AWK_SUBSET=$subset bash "$0" || status=1
  done
  if [ "$ran" -eq 0 ]; then
    echo "== awk: system default"
    TEST_AWK_NAME=default bash "$0" || status=1
  fi
  exit "$status"
fi

# Nothing from the caller's environment may change a result.
unset YES FORCE DRY_RUN SKIP_BACKUP NO_CHECKOUT POSTGRES_USER POSTGRES_DB BACKEND_PORT TEXAU_VERSION \
  TEXAU_SKIP_MEMORY_CHECK UPGRADE_WAIT_SECONDS UPGRADE_POLL_SECONDS

tmp=$(mktemp -d)
trap 'rm -rf "${tmp:?}"' EXIT
fail=0
ok() { echo "ok - $1"; }
bad() { echo "not ok - $1" >&2; fail=1; }
umask 022

repo="$tmp/repo"
mkdir -p "$repo/scripts" "$tmp/bin"
cp "$root/scripts/upgrade.sh" "$root/scripts/changelog-section.sh" "$repo/scripts/"

cat > "$tmp/CHANGELOG.md" <<'FIXTURE'
# Changelog

## v0.10.0

### Upgrade notes
Run the new thing by hand.

## v0.3.0

### Upgrade notes
Rename SETTING_A to SETTING_B.

## v0.2.3

### Upgrade notes
None.

## v0.2.2

### Upgrade notes
Old notes that must not be shown.
FIXTURE

cat > "$tmp/bin/git" <<'STUB'
#!/bin/bash
echo "git $*" >> "$LOG"
[ -n "${STUB_INTERRUPT_ON_GIT:-}" ] && [ "$1" = "$STUB_INTERRUPT_ON_GIT" ] && kill -INT "$PPID"
case "$1" in
  status) cat "$STUB_DIRTY" 2>/dev/null ;;
  fetch) ;;
  tag) cat "$STUB_TAGS" ;;
  describe) cat "$STUB_HEAD_TAG" 2>/dev/null || exit 1 ;;
  rev-list) cat "$STUB_REVLIST" 2>/dev/null ;;
  merge-base) [ -n "${STUB_NOT_ANCESTOR:-}" ] && exit 1 ;;
  symbolic-ref) cat "$STUB_BRANCH" 2>/dev/null || exit 1 ;;
  rev-parse) echo 0123456789abcdef ;;
  ls-tree) cat "$STUB_TREE" ;;
  show)
    case "$2" in
      *:CHANGELOG.md) cat "$STUB_CHANGELOG" ;;
      *) exit 1 ;;
    esac ;;
  checkout) echo "umask $(umask)" >> "$LOG"; [ -n "${STUB_CHECKOUT_FAIL:-}" ] && exit 1 ;;
esac
exit 0
STUB
cat > "$tmp/bin/docker" <<'STUB'
#!/bin/bash
echo "docker $*" >> "$LOG"
[ -n "${STUB_INTERRUPT_ON_DOCKER:-}" ] && [ "${2:-}" = "$STUB_INTERRUPT_ON_DOCKER" ] && kill -INT "$PPID"
case "$1" in
  info) echo "${STUB_MEM:-17179869184}"; exit 0 ;;
  manifest) [ -n "${STUB_MANIFEST_MISSING:-}" ] && exit 1; exit 0 ;;
esac
[ "$1" = compose ] || exit 0
shift
case "$1" in
  version) ;;
  ps) if [ -z "${STUB_PG_DOWN:-}" ] || [ -e "$STUB_PGFLAG" ]; then echo postgres; echo redis; fi ;;
  config) echo "ghcr.io/texauhq/texau-backend:0.3.0" ;;
  exec)
    case "$*" in
      *psql*) [ -n "${STUB_PSQL_FAIL:-}" ] && exit 1; cat "$STUB_APPLIED" ;;
      *"pg_restore -f /dev/null"*) cat > /dev/null; [ -n "${STUB_BADARCHIVE:-}" ] && exit 1 ;;
      *"pg_restore -l"*) cat > /dev/null ;;
      *pg_dump*) [ -n "${STUB_PGDUMP_FAIL:-}" ] && exit 1; [ -n "${STUB_PGDUMP_EMPTY:-}" ] || echo "PGDMP" ;;
    esac ;;
  pull) [ -n "${STUB_PULL_FAIL:-}" ] && exit 1 ;;
  build) [ -n "${STUB_BUILD_FAIL:-}" ] && exit 1 ;;
  stop) [ -n "${STUB_STOP_FAIL:-}" ] && exit 1 ;;
  run) [ -n "${STUB_MIGRATE_FAIL:-}" ] && exit 1 ;;
  up) case "$*" in *"--wait postgres"*) touch "$STUB_PGFLAG"; [ -n "${STUB_PGUP_FAIL:-}" ] && exit 1; exit 0 ;; esac
      [ -n "${STUB_UP_FAIL:-}" ] && exit 1; [ -n "${STUB_NEW_VERSION:-}" ] && echo "$STUB_NEW_VERSION" > "$STUB_RUNNING" ;;
esac
exit 0
STUB
cat > "$tmp/bin/curl" <<'STUB'
#!/bin/bash
[ -s "$STUB_RUNNING" ] || exit 7
printf '{"edition":"oss","version":"%s","auth":{}}' "$(cat "$STUB_RUNNING")"
STUB
cat > "$tmp/bin/sleep" <<'STUB'
#!/bin/bash
[ -n "${STUB_INTERRUPT_ON_SLEEP:-}" ] && kill -INT "$PPID"
exit 0
STUB
chmod +x "$tmp/bin/"*

scenario() {
  rm -rf "${repo:?}/backups" "${repo:?}/tmp" "${repo:?}/.env" "${repo:?}/env.real"
  export LOG="$tmp/log.$1"; : > "$LOG"
  export STUB_DIRTY="$tmp/dirty"; : > "$STUB_DIRTY"
  export STUB_TAGS="$tmp/tags"; printf 'v0.2.2\nv0.2.3\nv0.10.0\nv0.9.1\nv1.0.0-rc.1\nv0.3.0\n' > "$STUB_TAGS"
  export STUB_HEAD_TAG="$tmp/headtag"; rm -f "$STUB_HEAD_TAG"
  export STUB_REVLIST="$tmp/revlist"; : > "$STUB_REVLIST"
  export STUB_BRANCH="$tmp/branch"; echo main > "$STUB_BRANCH"
  export STUB_TREE="$tmp/tree"; printf 'db/migrations/0001_baseline.sql\ndb/migrations/0002_a.sql\ndb/migrations/0003_b.sql\n' > "$STUB_TREE"
  export STUB_APPLIED="$tmp/applied"; printf 'migrations/0001_baseline.sql\nmigrations/0002_a.sql\n' > "$STUB_APPLIED"
  export STUB_CHANGELOG="$tmp/CHANGELOG.md"
  export STUB_RUNNING="$tmp/running"; rm -f "$STUB_RUNNING"
  export STUB_PGFLAG="$tmp/pgflag"; rm -f "$STUB_PGFLAG"
  chmod 600 "$repo/.env" 2>/dev/null || true
  rm -f "${repo:?}/a"
  unset STUB_PGUP_FAIL STUB_INTERRUPT_ON_GIT STUB_PG_DOWN STUB_INTERRUPT_ON_DOCKER STUB_PGDUMP_FAIL STUB_PGDUMP_EMPTY STUB_PULL_FAIL STUB_MIGRATE_FAIL STUB_UP_FAIL STUB_NEW_VERSION \
    STUB_CHECKOUT_FAIL STUB_STOP_FAIL STUB_BUILD_FAIL STUB_MANIFEST_MISSING STUB_PSQL_FAIL STUB_BADARCHIVE \
    STUB_MEM STUB_NOT_ANCESTOR STUB_INTERRUPT_ON_SLEEP DRY_RUN SKIP_BACKUP FORCE NO_CHECKOUT TEXAU_SKIP_MEMORY_CHECK
  export YES=1 UPGRADE_WAIT_SECONDS=2 UPGRADE_POLL_SECONDS=1
  OUT="$tmp/out.$1"
}
# A runner may start us with SIGINT ignored (CodeBuild does), and bash cannot trap a signal ignored at
# entry, so reset it for the script under test.
go() { (cd "$repo" && PATH="$tmp/bin:$PATH" perl -e '$SIG{INT}="DEFAULT"; exec @ARGV' bash scripts/upgrade.sh "$@") < /dev/null > "$OUT" 2>&1; CODE=$?; }
called() { grep -q -- "$1" "$LOG"; }
line_of() { grep -n -- "$1" "$LOG" | head -n 1 | cut -d: -f1; }
mode() { stat -c %a "$1" 2>/dev/null || stat -f %Lp "$1"; }
size() { wc -c < "$1" | tr -d ' '; }
mkmarker() { # from target backup-file backup-size started
  mkdir -p "$repo/tmp/upgrade"
  printf 'from=%s\ntarget=%s\nbackup=%s\nbackup_size=%s\nstarted=%s\nbranch=main\n' "$1" "$2" "$3" "$4" "$5" > "$repo/tmp/upgrade/pending"
}
mkbackup() { mkdir -p "$repo/backups"; printf 'PGDMP-old' > "$repo/backups/$1"; }
changed() { called "checkout" || called "compose pull" || called "compose stop" || called "compose run" || called "compose up" || called "compose build"; }

# 1. Dirty tree: refused, names the file, points at the override file, nothing changed.
scenario dirty
echo " M docker-compose.yml" > "$STUB_DIRTY"; echo v0.2.2 > "$STUB_RUNNING"
go v0.2.3
if [ "$CODE" -eq 1 ] && grep -q "docker-compose.yml" "$OUT" && grep -q "docker-compose.override.yml" "$OUT" && ! grep -qi "commit or stash" "$OUT" && ! changed && ! called "pg_dump"; then ok "dirty tree refused with the override-file advice"; else bad "dirty: code=$CODE $(cat "$OUT")"; fi

# 2. Downgrade.
scenario downgrade
echo v0.3.0 > "$STUB_RUNNING"
go v0.2.3
if [ "$CODE" -eq 1 ] && grep -q "Downgrade is not supported" "$OUT" && ! changed; then ok "downgrade refused"; else bad "downgrade: code=$CODE $(cat "$OUT")"; fi

# 3. Equal.
scenario equal
echo 0.2.3 > "$STUB_RUNNING"
go v0.2.3
if [ "$CODE" -eq 0 ] && grep -q "Already on v0.2.3" "$OUT" && ! changed; then ok "already current"; else bad "equal: code=$CODE $(cat "$OUT")"; fi

# 4. Latest stable by version order.
scenario latest
echo v0.2.3 > "$STUB_RUNNING"; export STUB_NEW_VERSION=0.10.0
go
if [ "$CODE" -eq 0 ] && called "checkout --detach v0.10.0"; then ok "no argument picks v0.10.0"; else bad "latest: code=$CODE $(cat "$OUT")"; fi

# 5. Happy path: order, notes, artefacts, permissions.
scenario happy
echo v0.2.3 > "$STUB_RUNNING"; export STUB_NEW_VERSION=0.3.0
go v0.3.0
a=$(line_of "pg_dump"); b=$(line_of "checkout --detach v0.3.0"); c=$(line_of "compose pull"); d=$(line_of "compose stop"); e=$(line_of "compose run --rm migrate"); f=$(line_of "compose up -d --no-build")
if [ "$CODE" -eq 0 ] && [ -n "$a" ] && [ -n "$f" ] && [ "$a" -lt "$b" ] && [ "$b" -lt "$c" ] && [ "$c" -lt "$d" ] && [ "$d" -lt "$e" ] && [ "$e" -lt "$f" ]; then ok "happy path call order"; else bad "happy: code=$CODE order=$a,$b,$c,$d,$e,$f $(cat "$OUT")"; fi
if grep -q "Rename SETTING_A" "$OUT" && ! grep -q "Old notes that must not" "$OUT" && ! grep -q "Run the new thing" "$OUT"; then ok "notes cover versions after current up to target"; else bad "notes: $(cat "$OUT")"; fi
if ls "$repo"/backups/texau-v0.2.3-*.dump >/dev/null 2>&1 && [ ! -e "$repo/tmp/upgrade/pending" ] && grep -q '^TEXAU_VERSION=0.3.0$' "$repo/.env"; then ok "backup named by current version, marker cleared, .env pinned"; else bad "happy artefacts"; fi
if [ "$(mode "$repo/backups")" = 700 ] && [ "$(mode "$(ls "$repo"/backups/*.dump | head -n 1)")" = 600 ] && called "pg_restore -f /dev/null"; then ok "backup dir 700, dump 600, archive read back"; else bad "backup perms: $(mode "$repo/backups") $(ls -l "$repo/backups")"; fi

if [ -n "${TEST_AWK_SUBSET:-}" ]; then exit "$fail"; fi

# 6. Failed migration.
scenario migfail
echo v0.2.3 > "$STUB_RUNNING"; export STUB_MIGRATE_FAIL=1
go v0.3.0
if [ "$CODE" -eq 2 ] && grep -q "backups/texau-v0.2.3-" "$OUT" && grep -q "scripts/restore.sh" "$OUT" && ! grep -q "pg_restore --clean" "$OUT" && called "compose stop" && ! called "compose up"; then ok "failed migration: exit 2, restore.sh named, apps not started"; else bad "migfail: code=$CODE $(cat "$OUT")"; fi
[ -e "$repo/tmp/upgrade/pending" ] && ok "failed run leaves the resume marker" || bad "no resume marker after failure"

# 7. compose up fails.
scenario upfail
echo v0.2.3 > "$STUB_RUNNING"; export STUB_UP_FAIL=1
go v0.3.0
if [ "$CODE" -eq 2 ] && grep -q "scripts/restore.sh" "$OUT"; then ok "failed compose up: exit 2"; else bad "upfail: code=$CODE $(cat "$OUT")"; fi

# 8. Re-run with a valid marker resumes and reuses the backup.
scenario resume
echo v0.2.3 > "$STUB_RUNNING"; export STUB_MIGRATE_FAIL=1
go v0.3.0
rm -f "$STUB_RUNNING"; unset STUB_MIGRATE_FAIL; export STUB_NEW_VERSION=0.3.0
echo v0.3.0 > "$STUB_HEAD_TAG"
: > "$LOG"
go v0.3.0
if [ "$CODE" -eq 0 ] && grep -q "Resuming" "$OUT" && grep -q "Reusing the backup" "$OUT" && ! called "pg_dump" && called "compose run --rm migrate" && [ ! -e "$repo/tmp/upgrade/pending" ]; then ok "re-run resumes an interrupted upgrade"; else bad "resume: code=$CODE $(cat "$OUT")"; fi

# 9. DRY_RUN changes nothing.
scenario dry
echo v0.2.3 > "$STUB_RUNNING"; export DRY_RUN=1
go v0.3.0
if [ "$CODE" -eq 0 ] && ! called "pg_dump" && ! called "checkout" && ! grep -Eq "compose (pull|stop|run|up|build)|pg_dump|pg_restore" "$LOG" && [ ! -e "$repo/.env" ] && [ ! -e "$repo/tmp/upgrade/pending" ] && [ ! -e "$repo/backups" ] && grep -q "dry run" "$OUT"; then ok "dry run changes nothing"; else bad "dry: code=$CODE $(cat "$OUT") log=$(cat "$LOG")"; fi

# 10. Empty backup, failed pg_dump, unreadable archive: refused before any change; no partial left.
scenario emptydump
echo v0.2.3 > "$STUB_RUNNING"; export STUB_PGDUMP_EMPTY=1
go v0.3.0
if [ "$CODE" -eq 1 ] && ! changed && ! ls "$repo"/backups/*.dump* >/dev/null 2>&1; then ok "empty backup refuses, nothing changed"; else bad "emptydump: code=$CODE $(cat "$OUT")"; fi
scenario dumpfail
echo v0.2.3 > "$STUB_RUNNING"; export STUB_PGDUMP_FAIL=1
go v0.3.0
if [ "$CODE" -eq 1 ] && grep -q "pg_dump failed" "$OUT" && ! changed && ! ls "$repo"/backups/*.dump* >/dev/null 2>&1 && [ ! -e "$repo/tmp/upgrade/pending" ]; then ok "failed pg_dump refuses, nothing changed"; else bad "dumpfail: code=$CODE $(cat "$OUT")"; fi
scenario badarchive
echo v0.2.3 > "$STUB_RUNNING"; export STUB_BADARCHIVE=1
go v0.3.0
if [ "$CODE" -eq 1 ] && ! changed && ! ls "$repo"/backups/*.dump >/dev/null 2>&1; then ok "unreadable archive refuses, nothing changed"; else bad "badarchive: code=$CODE $(cat "$OUT")"; fi

# 11. Image not published: build before anything is stopped, then the same migrate and up.
scenario fallback
echo v0.2.3 > "$STUB_RUNNING"; export STUB_PULL_FAIL=1 STUB_MANIFEST_MISSING=1 STUB_NEW_VERSION=0.3.0
go v0.3.0
a=$(line_of "compose pull"); b=$(line_of "compose build"); c=$(line_of "compose stop"); d=$(line_of "compose run --rm migrate"); e=$(line_of "compose up -d --no-build")
if [ "$CODE" -eq 0 ] && grep -q "building from source" "$OUT" && [ -n "$e" ] && [ "$a" -lt "$b" ] && [ "$b" -lt "$c" ] && [ "$c" -lt "$d" ] && [ "$d" -lt "$e" ]; then ok "fallback builds before stopping, then migrates and starts"; else bad "fallback: code=$CODE order=$a,$b,$c,$d,$e $(cat "$OUT")"; fi
scenario buildfail
echo v0.2.3 > "$STUB_RUNNING"; export STUB_PULL_FAIL=1 STUB_MANIFEST_MISSING=1 STUB_BUILD_FAIL=1
go v0.3.0
if [ "$CODE" -eq 2 ] && ! called "compose stop" && ! called "compose run" && grep -q "still running" "$OUT"; then ok "failed build leaves the old version running"; else bad "buildfail: code=$CODE $(cat "$OUT")"; fi
scenario lowmem
echo v0.2.3 > "$STUB_RUNNING"; export STUB_PULL_FAIL=1 STUB_MANIFEST_MISSING=1 STUB_MEM=1073741824
go v0.3.0
if [ "$CODE" -eq 2 ] && ! called "compose stop" && ! called "compose build" && grep -q "still running" "$OUT"; then ok "memory check fails before anything is stopped"; else bad "lowmem: code=$CODE $(cat "$OUT")"; fi
scenario pullother
echo v0.2.3 > "$STUB_RUNNING"; export STUB_PULL_FAIL=1
go v0.3.0
if [ "$CODE" -eq 2 ] && ! called "compose build" && ! called "compose stop" && grep -q "still running" "$OUT" && ! grep -q "restore.sh" "$OUT" && grep -q "git checkout main" "$OUT" && grep -q "TEXAU_VERSION" "$OUT"; then ok "pull failure with a published image: old version running, undo steps, no restore"; else bad "pullother: code=$CODE $(cat "$OUT")"; fi

# 12. Unknown tag and non-tag.
scenario unknown
echo v0.2.3 > "$STUB_RUNNING"
go v9.9.9
c1=$CODE; go latest
if [ "$c1" -eq 1 ] && [ "$CODE" -eq 1 ] && ! called "checkout"; then ok "unknown tag and non-tag refused"; else bad "unknown: $c1 $CODE"; fi

# 13. Version wait times out: the message describes the true state and offers no restore.
scenario timeout
echo v0.2.3 > "$STUB_RUNNING"
go v0.3.0
if [ "$CODE" -eq 2 ] && grep -q "upgrade is applied" "$OUT" && grep -q "is starting" "$OUT" && grep -q "docker compose logs backend" "$OUT" && ! grep -q "restore.sh" "$OUT" && ! grep -q "are stopped" "$OUT"; then ok "timeout reports the true state"; else bad "timeout: code=$CODE $(cat "$OUT")"; fi

# 14. C1: running version unknown (a dev build), database has a migration the target lacks.
scenario devdb
echo dev > "$STUB_RUNNING"
printf 'migrations/0001_baseline.sql\nmigrations/0002_a.sql\nmigrations/0004_newer.sql\n' > "$STUB_APPLIED"
go v0.3.0
if [ "$CODE" -eq 1 ] && grep -q "0004_newer.sql" "$OUT" && ! changed && ! called "pg_dump"; then ok "unknown version: database ahead of the target is refused"; else bad "devdb: code=$CODE $(cat "$OUT")"; fi
scenario devdb_ok
echo dev > "$STUB_RUNNING"; export STUB_NEW_VERSION=0.3.0
go v0.3.0
if [ "$CODE" -eq 0 ] && called "checkout --detach v0.3.0" && called "psql"; then ok "unknown version: database within the target proceeds"; else bad "devdb_ok: code=$CODE $(cat "$OUT")"; fi
scenario devdb_noquery
echo dev > "$STUB_RUNNING"; export STUB_PSQL_FAIL=1
go v0.3.0
if [ "$CODE" -eq 1 ] && grep -q "FORCE=1" "$OUT" && ! changed; then ok "unknown version and no database answer: refused, names FORCE=1"; else bad "devdb_noquery: code=$CODE $(cat "$OUT")"; fi
scenario devdb_force
echo dev > "$STUB_RUNNING"; export STUB_PSQL_FAIL=1 FORCE=1 STUB_NEW_VERSION=0.3.0
go v0.3.0
if [ "$CODE" -eq 0 ] && called "checkout --detach v0.3.0"; then ok "FORCE=1 overrides the unanswered database check"; else bad "devdb_force: code=$CODE $(cat "$OUT")"; fi

# 15. I1: markers that must not be trusted are discarded and a fresh backup is taken.
now=$(date +%s)
for kind in foreign-target missing-backup wrong-size old; do
  scenario "stale-$kind"
  echo v0.3.0 > "$STUB_HEAD_TAG"; export STUB_NEW_VERSION=0.10.0   # stack down, HEAD on v0.3.0
  mkbackup old.dump; sz=$(size "$repo/backups/old.dump"); started=$now; mtarget=v0.10.0; bk=backups/old.dump
  case "$kind" in
    foreign-target) mtarget=v0.9.1 ;;
    missing-backup) bk=backups/gone.dump ;;
    wrong-size) sz=1 ;;
    old) started=$((now - 90000)) ;;
  esac
  mkmarker v0.2.2 "$mtarget" "$bk" "$sz" "$started"
  go v0.10.0
  if [ "$CODE" -eq 0 ] && grep -q "Ignoring the resume record" "$OUT" && called "pg_dump" && ! grep -q "Reusing the backup" "$OUT" && ! grep -q "Resuming" "$OUT"; then ok "stale marker ($kind) discarded, fresh backup"; else bad "stale-$kind: code=$CODE $(cat "$OUT")"; fi
done

# 16. I2: .env keeps other lines, mode, symlink target and leaves no temp file.
scenario envkeep
echo v0.2.3 > "$STUB_RUNNING"; export STUB_NEW_VERSION=0.3.0
printf 'FOO=1\r\nQUOTED="x y"\nTEXAU_VERSION=0.2.3\nLAST=2' > "$repo/.env"; chmod 600 "$repo/.env"
go v0.3.0
if [ "$CODE" -eq 0 ] && [ "$(mode "$repo/.env")" = 600 ] && grep -q '^QUOTED="x y"$' "$repo/.env" && grep -q '^LAST=2$' "$repo/.env" && grep -q '^FOO=1' "$repo/.env" && grep -q '^TEXAU_VERSION=0.3.0$' "$repo/.env" && ! grep -q '0.2.3' "$repo/.env" && ! ls "$repo"/.env.*.tmp >/dev/null 2>&1; then ok ".env keeps its other lines and mode, no temp file left"; else bad "envkeep: code=$CODE mode=$(mode "$repo/.env") $(cat -A "$repo/.env")"; fi
scenario envlink
echo v0.2.3 > "$STUB_RUNNING"; export STUB_NEW_VERSION=0.3.0
printf 'FOO=1\n' > "$repo/env.real"; chmod 640 "$repo/env.real"; ln -s env.real "$repo/.env"
go v0.3.0
if [ "$CODE" -eq 0 ] && [ -L "$repo/.env" ] && grep -q '^TEXAU_VERSION=0.3.0$' "$repo/env.real" && [ "$(mode "$repo/env.real")" = 640 ]; then ok "symlinked .env keeps its link and target mode"; else bad "envlink: code=$CODE $(ls -l "$repo")"; fi
grep -q '^\.env\.\*\.tmp$' "$root/.gitignore" && ok "temp name is git-ignored" || bad ".gitignore lacks .env.*.tmp"

# 17. I3: commits the target does not contain are never dropped.
scenario ahead
echo v0.2.3 > "$STUB_RUNNING"; echo "abc123 my change" > "$STUB_REVLIST"
go v0.3.0
if [ "$CODE" -eq 1 ] && grep -q "NO_CHECKOUT=1" "$OUT" && grep -q "docker-compose.override.yml" "$OUT" && ! changed && ! called "pg_dump"; then ok "local commits: refused with both routes"; else bad "ahead: code=$CODE $(cat "$OUT")"; fi
scenario nocheckout
echo v0.2.3 > "$STUB_RUNNING"; echo "abc123 my change" > "$STUB_REVLIST"; export NO_CHECKOUT=1 STUB_NEW_VERSION=0.3.0
go v0.3.0
if [ "$CODE" -eq 0 ] && ! called "checkout" && called "compose pull"; then ok "NO_CHECKOUT=1 skips the checkout"; else bad "nocheckout: code=$CODE $(cat "$OUT")"; fi
scenario nocheckout_bad
echo v0.2.3 > "$STUB_RUNNING"; export NO_CHECKOUT=1 STUB_NOT_ANCESTOR=1
go v0.3.0
if [ "$CODE" -eq 1 ] && ! changed; then ok "NO_CHECKOUT=1 refused when the tag is not merged"; else bad "nocheckout_bad: code=$CODE $(cat "$OUT")"; fi
scenario branchnote
echo v0.2.3 > "$STUB_RUNNING"; export STUB_NEW_VERSION=0.3.0
go v0.3.0
if [ "$CODE" -eq 0 ] && grep -q "git checkout main" "$OUT"; then ok "the original branch is reported at the end"; else bad "branchnote: $(cat "$OUT")"; fi

# 18. Other failures and options.
scenario ckfail
echo v0.2.3 > "$STUB_RUNNING"; export STUB_CHECKOUT_FAIL=1
go v0.3.0
if [ "$CODE" -eq 2 ] && ! called "compose stop" && ! called "compose pull" && grep -q "git checkout --detach v0.3.0 failed" "$OUT" && grep -q "nothing was changed" "$OUT" && ! grep -q "restore.sh" "$OUT"; then ok "failed checkout is reported as failed, nothing changed"; else bad "ckfail: code=$CODE $(cat "$OUT")"; fi
scenario stopfail
echo v0.2.3 > "$STUB_RUNNING"; export STUB_STOP_FAIL=1
go v0.3.0
if [ "$CODE" -eq 2 ] && ! called "compose run" && ! called "compose up"; then ok "failed stop: no migration, no start"; else bad "stopfail: code=$CODE $(cat "$OUT")"; fi
scenario skipbackup
echo v0.2.3 > "$STUB_RUNNING"; export SKIP_BACKUP=1 STUB_NEW_VERSION=0.3.0
go v0.3.0
if [ "$CODE" -eq 0 ] && ! called "pg_dump" && grep -q "SKIP_BACKUP" "$OUT"; then ok "SKIP_BACKUP=1 takes no dump"; else bad "skipbackup: code=$CODE $(cat "$OUT")"; fi
scenario noconfirm
echo v0.2.3 > "$STUB_RUNNING"; unset YES
go v0.3.0
if [ "$CODE" -eq 1 ] && grep -q "YES=1" "$OUT" && ! changed; then ok "no terminal and no YES=1: refused"; else bad "noconfirm: code=$CODE $(cat "$OUT")"; fi
scenario interrupt
echo v0.2.3 > "$STUB_RUNNING"; export STUB_INTERRUPT_ON_SLEEP=1
go v0.3.0
if [ "$CODE" -eq 2 ] && grep -q "interrupted" "$OUT" && grep -q "upgrade is applied" "$OUT" && ! grep -q "restore.sh" "$OUT" && ! grep -q "are stopped" "$OUT" && [ -e "$repo/tmp/upgrade/pending" ] && [ ! -e "$repo/tmp/upgrade/lock" ]; then ok "interrupt while waiting: applied, no restore, marker kept, lock released"; else bad "interrupt: code=$CODE $(cat "$OUT")"; fi

# 19. N1: "Already on" only when the running backend says so. A stopped stack is never "already".
scenario n1_down
echo v0.3.0 > "$STUB_HEAD_TAG"; export STUB_NEW_VERSION=0.3.0
go v0.3.0
if [ "$CODE" -eq 0 ] && ! grep -q "Already on" "$OUT" && called "psql" && called "pg_dump" && called "compose run --rm migrate" && called "compose up -d --no-build"; then ok "stack down on the target tag: full flow, not Already on"; else bad "n1_down: code=$CODE $(cat "$OUT")"; fi
scenario n1_stale_same_target
echo v0.3.0 > "$STUB_HEAD_TAG"; export STUB_NEW_VERSION=0.3.0
mkbackup old.dump; mkmarker v0.2.3 v0.3.0 backups/old.dump "$(size "$repo/backups/old.dump")" "$(( $(date +%s) - 90000 ))"
go v0.3.0
if [ "$CODE" -eq 0 ] && grep -q "Ignoring the resume record" "$OUT" && ! grep -q "Already on" "$OUT" && called "compose run --rm migrate"; then ok "discarded record for the same target does not turn into Already on"; else bad "n1_stale: code=$CODE $(cat "$OUT")"; fi
scenario n1_record_kept
echo v0.3.0 > "$STUB_HEAD_TAG"; export STUB_MIGRATE_FAIL=1 STUB_PGDUMP_FAIL=
mkbackup old.dump; mkmarker v0.2.3 v0.9.1 backups/old.dump "$(size "$repo/backups/old.dump")" "$(date +%s)"
go v0.3.0
if [ "$CODE" -eq 2 ] && [ -s "$repo/tmp/upgrade/pending" ] && grep -q "^target=v0.3.0$" "$repo/tmp/upgrade/pending"; then ok "a failed run leaves a record for the apps it left stopped"; else bad "n1_record_kept: code=$CODE $(cat "$OUT")"; fi

# 20. C1 on every upgrade: the database is compared even when the backend reports a release.
scenario c1_known_running
echo v0.2.3 > "$STUB_RUNNING"
printf 'migrations/0001_baseline.sql\nmigrations/0004_newer.sql\n' > "$STUB_APPLIED"
go v0.3.0
if [ "$CODE" -eq 1 ] && grep -q "0004_newer.sql" "$OUT" && ! changed && ! called "pg_dump"; then ok "database ahead of the target refused although a release is running"; else bad "c1_known: code=$CODE $(cat "$OUT")"; fi
scenario c1_down_ahead
printf 'migrations/0001_baseline.sql\nmigrations/0004_newer.sql\n' > "$STUB_APPLIED"; export STUB_PG_DOWN=1
echo v0.3.0 > "$STUB_HEAD_TAG"
go v0.3.0
a=$(line_of "up -d --wait postgres"); b=$(line_of "psql")
if [ "$CODE" -eq 1 ] && [ -n "$a" ] && [ "$a" -lt "$b" ] && grep -q "0004_newer.sql" "$OUT" && ! called "compose stop backend" && ! called "checkout" && called "compose stop postgres" && grep -q "stopped again" "$OUT"; then ok "stack down: only postgres is started, database ahead refused, postgres stopped again"; else bad "c1_down_ahead: code=$CODE $(cat "$OUT")"; fi
scenario c1_unreadable
echo v0.2.3 > "$STUB_RUNNING"; export STUB_PSQL_FAIL=1
go v0.3.0
if [ "$CODE" -eq 1 ] && grep -q "FORCE=1" "$OUT" && ! changed; then ok "unreadable database refused for a known version too"; else bad "c1_unreadable: code=$CODE $(cat "$OUT")"; fi

# 21. N2/N3: every message follows the phase.
scenario int_pull
echo v0.2.3 > "$STUB_RUNNING"; export STUB_INTERRUPT_ON_DOCKER=pull
go v0.3.0
if [ "$CODE" -eq 2 ] && grep -q "interrupted" "$OUT" && grep -q "still running" "$OUT" && ! grep -q "restore.sh" "$OUT" && ! called "compose stop"; then ok "interrupt during the pull: old version running, no restore"; else bad "int_pull: code=$CODE $(cat "$OUT")"; fi
scenario int_migrate
echo v0.2.3 > "$STUB_RUNNING"; export STUB_INTERRUPT_ON_DOCKER=run
go v0.3.0
if [ "$CODE" -eq 2 ] && grep -q "stopped" "$OUT" && grep -q "scripts/restore.sh backups/texau-v0.2.3-" "$OUT"; then ok "interrupt during the migration: stopped, exact restore command"; else bad "int_migrate: code=$CODE $(cat "$OUT")"; fi
scenario int_dry
echo v0.2.3 > "$STUB_RUNNING"; export DRY_RUN=1 STUB_INTERRUPT_ON_DOCKER=pull
go v0.3.0
if [ "$CODE" -le 2 ] && ! grep -q "restore.sh" "$OUT"; then ok "dry run never offers a restore"; else bad "int_dry: code=$CODE $(cat "$OUT")"; fi

# 22. N4: .env must be rewritable before anything changes (a root user can write anything).
if [ "$(id -u)" != 0 ]; then
  scenario env_readonly
  echo v0.2.3 > "$STUB_RUNNING"; printf 'FOO=1\n' > "$repo/.env"; chmod 400 "$repo/.env"
  go v0.3.0
  if [ "$CODE" -eq 1 ] && grep -q "not writable" "$OUT" && ! changed && ! called "pg_dump"; then ok ".env at mode 400 is refused before anything changes"; else bad "env_readonly: code=$CODE $(cat "$OUT")"; fi
  chmod 600 "$repo/.env"
else
  ok "skipped: .env read-only case needs a non-root user"
fi

# 23. M1/M2/M3: checkout keeps the caller's umask, the 24 h window counts from the first run, long lists.
scenario umask_checkout
echo v0.2.3 > "$STUB_RUNNING"; export STUB_NEW_VERSION=0.3.0
go v0.3.0
if [ "$CODE" -eq 0 ] && grep -qE "^umask 0?022$" "$LOG"; then ok "git checkout runs with the caller's umask"; else bad "umask: $(grep '^umask' "$LOG")"; fi
scenario window
export STUB_MIGRATE_FAIL=1
mkbackup old.dump; first=$(( $(date +%s) - 7200 ))
mkmarker v0.2.3 v0.3.0 backups/old.dump "$(size "$repo/backups/old.dump")" "$first"
go v0.3.0
if [ "$CODE" -eq 2 ] && grep -q "^started=$first$" "$repo/tmp/upgrade/pending"; then ok "a resumed run keeps the record's first start time"; else bad "window: code=$CODE $(cat "$repo/tmp/upgrade/pending") $(cat "$OUT")"; fi
scenario longlist
echo v0.2.3 > "$STUB_RUNNING"; export STUB_NEW_VERSION=0.3.0
i=0; : > "$STUB_TREE"; : > "$STUB_APPLIED"
while [ "$i" -lt 800 ]; do printf 'db/migrations/%04d_some_long_migration_name_to_fill_the_buffer.sql\n' "$i" >> "$STUB_TREE"; printf 'migrations/%04d_some_long_migration_name_to_fill_the_buffer.sql\n' "$i" >> "$STUB_APPLIED"; i=$((i + 1)); done
go v0.3.0
if [ "$CODE" -eq 0 ]; then ok "800 migrations compare without a false refusal"; else bad "longlist: code=$CODE $(head -c 600 "$OUT")"; fi

# 24. R1: when the apps were not known to be running, no message claims the old version still runs.
r1_assert() { # name
  if [ "$CODE" -eq 2 ] && ! grep -q "untouched" "$OUT" && ! grep -q "still running" "$OUT" && ! grep -q "Restoring is not needed" "$OUT" && grep -q "stopped" "$OUT" && grep -q "scripts/restore.sh backups/" "$OUT"; then ok "$1"; else bad "$1: code=$CODE $(cat "$OUT")"; fi
}
scenario r1_resume_pull
echo v0.2.3 > "$STUB_RUNNING"; export STUB_MIGRATE_FAIL=1
go v0.3.0
rm -f "$STUB_RUNNING"; unset STUB_MIGRATE_FAIL; export STUB_PULL_FAIL=1
go v0.3.0
r1_assert "resumed run + pull failure: apps stopped, restore offered, never 'untouched'"
scenario r1_resume_interrupt
echo v0.2.3 > "$STUB_RUNNING"; export STUB_MIGRATE_FAIL=1
go v0.3.0
rm -f "$STUB_RUNNING"; unset STUB_MIGRATE_FAIL; export STUB_INTERRUPT_ON_DOCKER=pull
go v0.3.0
r1_assert "resumed run + interrupt during the pull"
scenario r1_discarded_down
export STUB_PULL_FAIL=1
mkbackup old.dump; mkmarker v0.2.3 v0.3.0 backups/old.dump "$(size "$repo/backups/old.dump")" "$(( $(date +%s) - 90000 ))"
go v0.3.0
r1_assert "discarded record with the stack down + pull failure"
scenario r1_down
export STUB_PULL_FAIL=1
go v0.3.0
r1_assert "stack down, no record + pull failure"

# 25. R2: Postgres started only for the check is stopped again when the run is refused or cancelled.
scenario r2_cancel
export STUB_PG_DOWN=1; unset YES
go v0.3.0
if [ "$CODE" -eq 1 ] && called "up -d --wait postgres" && called "compose stop postgres" && grep -q "stopped again" "$OUT"; then ok "postgres started for the check is stopped again on a refusal"; else bad "r2_cancel: code=$CODE $(cat "$OUT")"; fi
scenario r2_running
echo v0.2.3 > "$STUB_RUNNING"; export STUB_DB_AHEAD=1; printf 'migrations/0001_baseline.sql\nmigrations/0009_x.sql\n' > "$STUB_APPLIED"
go v0.3.0
if [ "$CODE" -eq 1 ] && ! called "compose stop postgres"; then ok "a database that was already running is left running"; else bad "r2_running: code=$CODE $(cat "$OUT")"; fi

# 26. R3: the undo advice restores the previous TEXAU_VERSION.
scenario r3_prev
echo v0.2.3 > "$STUB_RUNNING"; printf 'FOO=1\nTEXAU_VERSION=0.2.3\n' > "$repo/.env"; export STUB_PULL_FAIL=1
go v0.3.0
if [ "$CODE" -eq 2 ] && grep -q "set TEXAU_VERSION=0.2.3 in .env" "$OUT" && ! grep -q "remove the TEXAU_VERSION line" "$OUT" && grep -q "^env_prev=0.2.3$" "$repo/tmp/upgrade/pending"; then ok "undo restores the previous TEXAU_VERSION, which the record keeps"; else bad "r3_prev: code=$CODE $(cat "$OUT")"; fi
scenario r3_none
echo v0.2.3 > "$STUB_RUNNING"; printf 'FOO=1\n' > "$repo/.env"; export STUB_PULL_FAIL=1
go v0.3.0
if [ "$CODE" -eq 2 ] && grep -q "remove the TEXAU_VERSION line" "$OUT" && grep -q "there was none" "$OUT"; then ok "undo removes the line only when there was none"; else bad "r3_none: code=$CODE $(cat "$OUT")"; fi

# 27. R5: an interrupt during git checkout does not claim nothing changed.
scenario r5_checkout
echo v0.2.3 > "$STUB_RUNNING"; export STUB_INTERRUPT_ON_GIT=checkout
go v0.3.0
if [ "$CODE" -eq 2 ] && grep -q "may be partly updated" "$OUT" && grep -q "git status" "$OUT" && ! grep -q "nothing was changed" "$OUT"; then ok "interrupt during checkout: partial checkout reported"; else bad "r5_checkout: code=$CODE $(cat "$OUT")"; fi

# 28. A symlink loop on .env fails fast.
scenario env_loop
echo v0.2.3 > "$STUB_RUNNING"; ln -s a "$repo/.env"; ln -s .env "$repo/a"
go v0.3.0
rm -f "$repo/.env" "$repo/a"
if [ "$CODE" -eq 1 ] && grep -q "loops" "$OUT" && ! changed; then ok "a symlink loop on .env is refused"; else bad "env_loop: code=$CODE $(cat "$OUT")"; fi

# 29. N-a: a backend that answers with a non-release version is running, not stopped.
scenario na_pull
echo dev > "$STUB_RUNNING"; export STUB_PULL_FAIL=1
go v0.3.0
if [ "$CODE" -eq 2 ] && grep -q "still running" "$OUT" && ! grep -q "restore.sh" "$OUT" && ! grep -q "are stopped" "$OUT"; then ok "dev build running + pull failure: no restore offered"; else bad "na_pull: code=$CODE $(cat "$OUT")"; fi
scenario na_checkout
echo dev > "$STUB_RUNNING"; export STUB_CHECKOUT_FAIL=1
go v0.3.0
if [ "$CODE" -eq 2 ] && grep -q "nothing was changed" "$OUT" && ! grep -q "restore.sh" "$OUT" && ! grep -q "stopped" "$OUT"; then ok "dev build running + checkout failure: nothing changed, no restore"; else bad "na_checkout: code=$CODE $(cat "$OUT")"; fi

# 30. N-b: the previous TEXAU_VERSION is recorded once, on the first run.
scenario nb_twice
echo v0.2.3 > "$STUB_RUNNING"; printf 'TEXAU_VERSION=0.2.3\n' > "$repo/.env"; export STUB_PULL_FAIL=1
go v0.3.0
go v0.3.0
if [ "$CODE" -eq 2 ] && grep -q "set TEXAU_VERSION=0.2.3 in .env" "$OUT" && ! grep -q "TEXAU_VERSION=0.3.0 in .env" "$OUT" && grep -q "^env_prev=0.2.3$" "$repo/tmp/upgrade/pending"; then ok "a second failed run keeps the first run's previous TEXAU_VERSION"; else bad "nb_twice: code=$CODE $(cat "$OUT") $(cat "$repo/tmp/upgrade/pending")"; fi
scenario nb_unknown
echo v0.2.3 > "$STUB_RUNNING"; printf 'TEXAU_VERSION=0.3.0\n' > "$repo/.env"; export STUB_PULL_FAIL=1
go v0.3.0
if [ "$CODE" -eq 2 ] && grep -q "was already 0.3.0" "$OUT" && ! grep -q "set TEXAU_VERSION=0.3.0 in .env" "$OUT"; then ok "a pin equal to the target with no record: previous value reported unknown"; else bad "nb_unknown: code=$CODE $(cat "$OUT")"; fi

# 31. N-c: Postgres is stopped, or reported, when starting it fails or is interrupted.
scenario nc_fail
export STUB_PG_DOWN=1 STUB_PGUP_FAIL=1
go v0.3.0
if [ "$CODE" -eq 1 ] && grep -q "postgres did not start" "$OUT" && called "compose stop postgres" && grep -q "stopped again" "$OUT"; then ok "failed postgres start: stopped again and said so"; else bad "nc_fail: code=$CODE $(cat "$OUT")"; fi
scenario nc_interrupt
export STUB_PG_DOWN=1 STUB_INTERRUPT_ON_DOCKER=up
go v0.3.0
if [ "$CODE" -eq 1 ] && grep -q "interrupted" "$OUT" && called "compose stop postgres" && grep -q "stopped again" "$OUT"; then ok "interrupted postgres start: stopped again and said so"; else bad "nc_interrupt: code=$CODE $(cat "$OUT")"; fi

# 32. Real-run findings: 6 GiB VM MemTotal rounding, downgrade refusal when HEAD is ahead of the tag.
scenario mem6gib_vm
echo v0.2.3 > "$STUB_RUNNING"; export STUB_PULL_FAIL=1 STUB_MANIFEST_MISSING=1 STUB_MEM=6177812480 STUB_NEW_VERSION=0.3.0
go v0.3.0
if [ "$CODE" -eq 0 ] && called "compose build"; then ok "6 GiB VM (~5.75 GiB MemTotal) passes memory check"; else bad "mem6gib_vm: code=$CODE $(cat "$OUT")"; fi

scenario mem5gib_vm
echo v0.2.3 > "$STUB_RUNNING"; export STUB_PULL_FAIL=1 STUB_MANIFEST_MISSING=1 STUB_MEM=5368709120
go v0.3.0
if [ "$CODE" -eq 2 ] && ! called "compose build" && grep -q "has 5 GB of memory" "$OUT"; then ok "5 GiB VM is still refused by memory check"; else bad "mem5gib_vm: code=$CODE $(cat "$OUT")"; fi

scenario downgrade_ahead_checkout
echo v0.3.0 > "$STUB_RUNNING"; echo "abc123 v0.3.0 release" > "$STUB_REVLIST"
go v0.2.3
if [ "$CODE" -eq 1 ] && grep -q "Downgrade is not supported" "$OUT" && ! grep -q "Merge the tag yourself" "$OUT" && ! changed; then ok "downgrade refused cleanly even when HEAD has release commits"; else bad "downgrade_ahead_checkout: code=$CODE $(cat "$OUT")"; fi

exit "$fail"

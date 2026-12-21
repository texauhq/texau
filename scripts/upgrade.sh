#!/bin/bash
# make upgrade: move a self-hosted install to a release.
#
#   scripts/upgrade.sh            # the highest stable tag (vX.Y.Z)
#   scripts/upgrade.sh v0.2.3     # a given tag
#
# Environment:
#   YES=1          do not ask before continuing
#   SKIP_BACKUP=1  do not take a pg_dump first
#   DRY_RUN=1      print each step and change nothing (git fetch --tags still runs: the target
#                  is read from the tags)
#   NO_CHECKOUT=1  do not check out the tag: you merged it into your branch yourself
#   FORCE=1        proceed although the database could not be compared with the target
#   BACKEND_PORT   published port of the backend on this machine (default 8080; a number only)
#   UPGRADE_WAIT_SECONDS (default 180), UPGRADE_POLL_SECONDS (default 3)
#
# Exit codes: 0 done or already current, 1 refused before anything changed, 2 failed after
# changes began (the message says what state the install is in and what to do).
#
# Order, chosen so an interrupted or failed run never leaves new code on an old schema or the
# reverse: compare the database with the target; back up; check out the tag; pull (or build)
# the images while the old version keeps running; STOP the app services (backend, workflow,
# frontend); run the migrations on their own; only then start the new containers. A failed
# migration leaves the apps stopped. The run is recorded in tmp/upgrade/pending; a re-run honours
# that record only for the same target, an intact backup and within 24 hours of the first run.
# "Already on" is said only when the running backend itself reports the target version.
# Migrations are forward-only: the way back is scripts/restore.sh with the backup.
set -euo pipefail

root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
cd "$root"

APP_SERVICES="backend workflow frontend"
pending_file=tmp/upgrade/pending
lock_dir=tmp/upgrade/lock
marker_max_age=86400
tag_re='^v[0-9]+\.[0-9]+\.[0-9]+$'
dry=${DRY_RUN:-0}
# phase says what state the install is in, and every exit message is derived from it:
#   prep      the old version was running at the start; nothing changed (a backup may exist)
#   staged    the old version was running; checked out and pinned, database untouched
#   stopped   app services stopped (or not running when the run started: a stack that was down,
#             a resumed run); migrations may be partly applied
#   starting  migrated, new containers started; waiting for the new version
phase=prep
changes_begun=0
backup_file=""
current=""
target=""
original_ref=""
scratch=""
env_tmp=""
env_path=.env
env_pinned=0
env_had=0
env_prev=""
checkout_open=0
pg_started=0
partial_file=""
have_lock=0

say() { printf '%s\n' "$*"; }
refuse() { printf 'upgrade: %s\n' "$*" >&2; exit 1; }

run() {
  if [ "$dry" = 1 ]; then say "[dry run] $*"; return 0; fi
  "$@"
}

cleanup() {
  [ -z "$scratch" ] || rm -rf "${scratch:?}"
  [ -z "$env_tmp" ] || rm -f "$env_tmp"
  [ -z "$partial_file" ] || rm -f "$partial_file"
  if [ "$pg_started" = 1 ] && [ "$changes_begun" = 0 ]; then
    # This run started only the database for the comparison, then stopped before changing anything.
    if docker compose stop postgres >/dev/null 2>&1; then
      say "Postgres was started by this run only for the check, and has been stopped again." >&2
    else
      say "Postgres was started by this run and is still running (docker compose stop postgres to stop it)." >&2
    fi
  fi
  if [ "$have_lock" = 1 ]; then rmdir "$lock_dir" 2>/dev/null || true; fi
}

env_value() {
  # A value in the environment wins, then .env, like docker compose. Quotes and CR are removed.
  eval "val=\${$1:-}"
  if [ -z "$val" ] && [ -f .env ]; then
    val=$(grep -E "^$1=" .env | tail -n 1 | cut -d= -f2- || true)
  fi
  printf '%s' "$val" | tr -d '\r' | sed -e 's/^"\(.*\)"$/\1/' -e "s/^'\(.*\)'\$/\1/"
}

is_tag() { [[ "$1" =~ $tag_re ]]; }

# in_lines NEEDLE LIST: NEEDLE is one whole line of LIST (no pipe, so no SIGPIPE under pipefail).
in_lines() {
  case $'\n'"$2"$'\n' in
    *$'\n'"$1"$'\n'*) return 0 ;;
    *) return 1 ;;
  esac
}

ver_lt() {
  local first
  first=$(printf '%s\n%s\n' "$1" "$2" | sort -V | sed -n 1p)
  [ "$1" != "$2" ] && [ "$first" = "$1" ]
}

file_size() { wc -c < "$1" | tr -d ' '; }

marker_value() { sed -n "/^$1=/{s///p;q;}" "$pending_file"; }

# state_help prints the state derived from $phase, and what to do next.
state_help() {
  say ""
  if [ "$checkout_open" = 1 ]; then
    say "The interruption came during git checkout: the checkout may be partly updated. Run git status to see; to return to your branch: git checkout ${original_ref:-<your branch>}."
  fi
  case "$phase" in
    prep)
      if [ "$checkout_open" = 1 ]; then
        say "State: the old version${current:+ ($current)} is still running; the database was not touched."
      else
        say "State: nothing was changed. The old version${current:+ ($current)} is still running."
      fi
      [ -z "$backup_file" ] || [ ! -f "$backup_file" ] || say "A backup was taken and kept: $backup_file"
      say "After fixing the cause, run: make upgrade v=$target"
      ;;
    staged)
      if [ "$env_pinned" = 1 ]; then pin_note=" and .env pins TEXAU_VERSION=${target#v}"; else pin_note="; .env was not changed"; fi
      say "State: the old version${current:+ ($current)} is still running on the untouched database. The checkout is at ${target}${pin_note}."
      if [ "$env_pinned" = 1 ] && [ "$env_had" = 1 ]; then
        say "To undo: git checkout ${original_ref:-<your branch>}, then set TEXAU_VERSION=$env_prev in .env (its value before this run)."
      elif [ "$env_pinned" = 1 ] && [ "$env_had" = 2 ]; then
        say "To undo: git checkout ${original_ref:-<your branch>}, then set TEXAU_VERSION in .env back to the release you ran before: it was already ${target#v} before this run, so the earlier value is unknown."
      elif [ "$env_pinned" = 1 ]; then
        say "To undo: git checkout ${original_ref:-<your branch>}, then remove the TEXAU_VERSION line from .env (there was none before this run)."
      else
        say "To undo: git checkout ${original_ref:-<your branch>}."
      fi
      say "To try again: fix the cause and run make upgrade v=$target (it takes a new backup). Restoring is not needed and would discard writes made since the backup."
      ;;
    stopped)
      say "State: the app services (backend, workflow, frontend) are stopped or only partly started, and the database may hold some of ${target}'s migrations (each file is one transaction). Do not start the old version on it without restoring the backup."
      say "To try again: fix the cause and run make upgrade v=$target (within 24 hours it resumes and reuses the backup)."
      if [ -n "$backup_file" ]; then
        say "To go back to the old version instead (migrations are forward-only, so this drops the database and loses every write since the backup):"
        say "  scripts/restore.sh $backup_file"
      else
        say "No backup was taken (SKIP_BACKUP=1), so there is no way back to the old schema."
      fi
      ;;
    starting)
      say "State: the upgrade is applied: the database is migrated and the new version $target is starting."
      say "Check: docker compose logs backend. Do not restore unless the data is wrong: a restore loses every write made since the upgrade."
      say "To check again later: make upgrade v=$target"
      ;;
  esac
}

fail() {
  printf 'upgrade: FAILED: %s\n' "$*" >&2
  state_help >&2
  exit 2
}

on_interrupt() {
  trap - INT TERM HUP
  if [ "$changes_begun" = 1 ] && [ "$dry" != 1 ]; then
    printf '\nupgrade: interrupted.\n' >&2
    state_help >&2
    exit 2
  fi
  printf '\nupgrade: interrupted; nothing was changed.\n' >&2
  exit 1
}
trap cleanup EXIT
trap on_interrupt INT TERM HUP

# resolve_env sets env_path to the file .env really is (through symlinks).
resolve_env() {
  local l hops=0
  env_path=.env
  while [ -L "$env_path" ]; do
    hops=$((hops + 1))
    [ "$hops" -le 20 ] || refuse ".env is a symbolic link that loops or is more than 20 links deep; fix it and run this again."
    l=$(readlink "$env_path")
    case "$l" in /*) env_path=$l ;; *) env_path="$(dirname "$env_path")/$l" ;; esac
  done
}

# pin_env_version V: set TEXAU_VERSION=V in .env, keeping its mode, owner and symlink.
pin_env_version() {
  [ -e "$env_path" ] || (umask 077; : > "$env_path") || return 1
  env_tmp="$(dirname "$env_path")/.env.upgrade.$$.tmp"
  cp -p "$env_path" "$env_tmp" || return 1
  { grep -v '^TEXAU_VERSION=' "$env_path" || true; printf 'TEXAU_VERSION=%s\n' "$1"; } > "$env_tmp" || return 1
  mv "$env_tmp" "$env_path" || return 1
  env_tmp=""
}

# ensure_postgres starts only the database service when it is not running.
ensure_postgres() {
  local running
  running=$(docker compose ps --status running --services 2>/dev/null || true)
  if in_lines postgres "$running"; then return 0; fi
  say "Starting only the database service (postgres)."
  # Mark it before starting: a start that fails or is interrupted may still leave the container up.
  [ "$dry" = 1 ] || pg_started=1
  run docker compose up -d --wait postgres || refuse "postgres did not start (docker compose logs postgres)"
}

# --- 1. tools, lock, .env ----------------------------------------------------------
command -v git >/dev/null 2>&1 || refuse "git is not installed"
docker compose version >/dev/null 2>&1 || refuse "Docker Compose v2 ('docker compose') is not available; the old docker-compose v1 is not supported"
mkdir -p tmp/upgrade
if ! mkdir "$lock_dir" 2>/dev/null; then
  refuse "another upgrade or restore seems to be running (remove $lock_dir if it is not)"
fi
have_lock=1
scratch=$(mktemp -d)
db=$(env_value POSTGRES_DB); db=${db:-texaudb}
dbuser=$(env_value POSTGRES_USER); dbuser=${dbuser:-texau}

# .env must be rewritable before anything is checked out or stopped.
resolve_env
if [ -e "$env_path" ] && [ ! -w "$env_path" ]; then
  refuse "$env_path is not writable, and the upgrade must set TEXAU_VERSION in it. Make it writable (chmod u+w $env_path) and run this again."
fi
if [ ! -d "$(dirname "$env_path")" ] || [ ! -w "$(dirname "$env_path")" ]; then
  refuse "the directory of $env_path is not writable; a temporary file is written there and moved over .env. Fix the permissions and run this again."
fi

# --- 2. clean tree ----------------------------------------------------------------
dirty=$(git status --porcelain --untracked-files=no)
if [ -n "$dirty" ]; then
  printf 'upgrade: tracked files have local changes:\n%s\n' "$dirty" >&2
  say "Keep local settings (ports, a bind-mounted data directory, extra environment) in docker-compose.override.yml or .env; both are git-ignored and survive an upgrade." >&2
  say "Changes to tracked files would be dropped from the deployment when the tag is checked out. Revert them, move them to the override file, then run this again." >&2
  exit 1
fi

# --- 3. target --------------------------------------------------------------------
git fetch --tags >/dev/null 2>&1 || say "upgrade: warning: git fetch --tags failed; using the tags already here"
all_tags=$(git tag)
target=${1:-}
if [ -z "$target" ]; then
  target=$(printf '%s\n' "$all_tags" | grep -E "$tag_re" | sort -V | tail -n 1 || true)
  [ -n "$target" ] || refuse "no release tag (vX.Y.Z) found"
elif ! is_tag "$target"; then
  refuse "not a release tag: $target (use vX.Y.Z)"
fi
in_lines "$target" "$all_tags" || refuse "unknown tag: $target"

# --- 4. what is running -----------------------------------------------------------
# The running backend is the only thing that may say which version runs. The checked-out tag
# never stands in for it, and never for the database.
port=$(env_value BACKEND_PORT); port=${port:-8080}
body=$(curl -fsS --max-time 5 "http://localhost:${port}/api/v1/config" 2>/dev/null || true)
reported=$(printf '%s' "$body" | sed -n 's/.*"version"[ ]*:[ ]*"\([^"]*\)".*/\1/p' | sed -n 1p)
case "$reported" in [0-9]*) reported="v$reported" ;; esac
resumed=0
started_at=$(date +%s)
if [ -z "$body" ]; then
  # The backend does not answer: the apps are not running (a stack that is down, or stopped by a
  # failed run), and the database may already hold some of the target's migrations. A backend
  # that answers, even with a development build, is running and counts as the old version.
  phase=stopped
fi
if is_tag "$reported"; then
  current=$reported
  if [ "$current" = "$target" ]; then
    rm -f "$pending_file"
    say "Already on $target"
    exit 0
  fi
  if ver_lt "$target" "$current"; then
    refuse "Downgrade is not supported ($current -> $target). Restore a backup instead (scripts/restore.sh)."
  fi
  say "Running $current. Upgrading to $target."
else
  say "The running version is unknown (the backend does not answer, or reports a development build)."
  if [ -f "$pending_file" ]; then
    reason=""
    m_target=$(marker_value target); m_backup=$(marker_value backup); m_size=$(marker_value backup_size); m_start=$(marker_value started)
    now=$(date +%s)
    if [ "$m_target" != "$target" ]; then
      reason="it was for ${m_target:-another target}"
    elif [ -z "$m_backup" ] || [ ! -s "$m_backup" ] || [ "$(file_size "$m_backup")" != "$m_size" ]; then
      reason="its backup is missing or changed"
    elif [ -z "$m_start" ] || [ $((now - m_start)) -gt "$marker_max_age" ]; then
      reason="it is older than 24 hours"
    fi
    if [ -n "$reason" ]; then
      say "Ignoring the resume record from an earlier run: $reason. A fresh backup will be taken."
    else
      current=$(marker_value from)
      is_tag "$current" || current=""
      backup_file=$m_backup
      original_ref=$(marker_value branch)
      started_at=$m_start
      env_had=$(marker_value env_had); env_had=${env_had:-0}
      env_prev=$(marker_value env_prev)
      resumed=1
      phase=stopped
      say "Resuming an interrupted upgrade${current:+ from $current} (first started $(( (now - m_start) / 60 )) minutes ago)."
    fi
  fi
fi

# Never drop commits the tag does not contain.
if [ "${NO_CHECKOUT:-0}" = 1 ]; then
  git merge-base --is-ancestor "$target" HEAD || refuse "NO_CHECKOUT=1, but $target is not part of your checked-out history. Merge it first (git merge $target)."
else
  extra=$(git rev-list "$target"..HEAD 2>/dev/null || true)
  if [ -n "$extra" ]; then
    printf 'upgrade: your checkout has commits that %s does not contain:\n%s\n' "$target" "$extra" >&2
    say "Checking out the tag would drop them from the deployment (for example a changed docker-compose.yml). Two ways forward:" >&2
    say "  1. Merge the tag yourself (git merge $target), then run: NO_CHECKOUT=1 make upgrade v=$target" >&2
    say "  2. Keep your work on a branch (git branch my-changes) and move the settings to docker-compose.override.yml (git-ignored)." >&2
    say "If you run main builds, those commits (and their migrations) may be newer than the tag: that would be a downgrade." >&2
    exit 1
  fi
fi

# --- 4b. compare the database with the target (every upgrade) ----------------------
# The target's code cannot run on a newer schema: refuse when the database has migrations the
# target does not ship. Only the database service is started if the stack is down.
ensure_postgres
if applied=$(docker compose exec -T postgres psql -U "$dbuser" -d "$db" -At \
    -c "SELECT name FROM public.schema_migrations WHERE name LIKE 'migrations/%'" 2>/dev/null); then
  printf '%s\n' "$applied" | sed -e 's|^migrations/||' -e '/^$/d' | LC_ALL=C sort -u > "$scratch/applied.txt"
  git ls-tree --name-only "$target" db/migrations/ | sed 's|.*/||' | LC_ALL=C sort -u > "$scratch/shipped.txt"
  missing=$(LC_ALL=C comm -23 "$scratch/applied.txt" "$scratch/shipped.txt" | tr '\n' ' ')
  missing=${missing:+ $missing}
  if [ -n "$missing" ]; then
    refuse "the database has migrations that $target does not ship:$missing. Running $target would be a downgrade; not supported."
  fi
elif [ "$dry" = 1 ]; then
  say "[dry run] the database could not be read; a real run would refuse here unless FORCE=1."
elif [ "${FORCE:-0}" = 1 ]; then
  say "upgrade: warning: could not read the database's migrations; continuing because FORCE=1."
else
  refuse "cannot read the database's migrations to compare them with $target (docker compose logs postgres). To proceed anyway, at your own risk: FORCE=1 make upgrade v=$target"
fi

# --- 5. upgrade notes -------------------------------------------------------------
if git show "$target:CHANGELOG.md" > "$scratch/CHANGELOG.md" 2>/dev/null; then
  if git show "$target:scripts/changelog-section.sh" > "$scratch/section.sh" 2>/dev/null; then :; else cp scripts/changelog-section.sh "$scratch/section.sh"; fi
  if [ -n "$current" ]; then
    between=$(printf '%s\n' "$all_tags" | grep -E "$tag_re" | sort -V | while read -r t; do
      if ! ver_lt "$current" "$t"; then continue; fi
      if ver_lt "$target" "$t"; then continue; fi
      printf '%s\n' "$t"
    done || true)
  else
    between=$target
  fi
  say ""
  say "Upgrade notes:"
  for t in $between; do
    say ""
    say "== $t"
    if sh "$scratch/section.sh" "$t" "$scratch/CHANGELOG.md" > "$scratch/section.md" 2>/dev/null; then
      awk '
        /^### / { in_notes = ($0 ~ /^### Upgrade notes[ \t]*$/); next }
        /^## / { in_notes = 0 }
        in_notes { print }
      ' "$scratch/section.md" | sed -e '/./,$!d' || true
    else
      say "(no changelog entry)"
    fi
  done
  say ""
else
  say "upgrade: warning: $target has no CHANGELOG.md; no upgrade notes to show"
fi

if [ "${YES:-0}" != 1 ] && [ "$dry" != 1 ]; then
  if [ ! -t 0 ]; then refuse "not a terminal: read the notes above, then set YES=1 to continue"; fi
  printf 'Continue with the upgrade to %s? [y/N] ' "$target"
  read -r answer || answer=""
  case "$answer" in y|Y|yes|YES) ;; *) refuse "cancelled" ;; esac
fi

# --- 6. backup --------------------------------------------------------------------
if [ "${SKIP_BACKUP:-0}" = 1 ]; then
  say "Skipping the backup (SKIP_BACKUP=1)."
elif [ "$resumed" = 1 ]; then
  say "Reusing the backup from the interrupted run: $backup_file"
else
  ts=$(date -u +%Y%m%dT%H%M%SZ)
  backup_file="backups/texau-${current:-unknown}-${ts}.dump"
  if [ "$dry" = 1 ]; then
    say "[dry run] docker compose exec -T postgres pg_dump -Fc -U $dbuser $db > $backup_file"
  else
    # The dump holds the whole database: create it readable by the owner only.
    { (umask 077; mkdir -p backups) && chmod 700 backups; } || refuse "cannot create the backups directory"
    partial_file="$backup_file.partial"
    if ! (umask 077; docker compose exec -T postgres pg_dump -Fc -U "$dbuser" "$db" > "$partial_file"); then
      refuse "pg_dump failed; nothing was changed"
    fi
    if [ ! -s "$partial_file" ]; then
      refuse "the backup is empty; nothing was changed"
    fi
    if ! docker compose exec -T postgres pg_restore -f /dev/null < "$partial_file" > /dev/null; then
      refuse "the backup cannot be read back (pg_restore could not read it all); nothing was changed"
    fi
    chmod 600 "$partial_file"
    mv "$partial_file" "$backup_file"
    partial_file=""
    say "Backup written: $backup_file"
  fi
fi

# --- 7. record the run, check out the tag, pin the version ------------------------
if [ -z "$original_ref" ]; then
  original_ref=$(git symbolic-ref -q --short HEAD 2>/dev/null || git rev-parse HEAD)
fi
if [ "$dry" != 1 ]; then
  size=0
  [ -z "$backup_file" ] || [ ! -f "$backup_file" ] || size=$(file_size "$backup_file")
  # The previous TEXAU_VERSION is recorded once, on the first run (env_had: 0 none, 1 had, 2 unknown).
  if [ "$resumed" != 1 ] && [ -f "$env_path" ] && grep -q '^TEXAU_VERSION=' "$env_path"; then
    pin_now=$(grep '^TEXAU_VERSION=' "$env_path" | tail -n 1 | cut -d= -f2- | tr -d '\r')
    if [ "$pin_now" != "${target#v}" ]; then
      env_had=1; env_prev=$pin_now
    elif [ -f "$pending_file" ] && [ "$(marker_value target)" = "$target" ]; then
      # An earlier failed run for this target already pinned it: keep what that run recorded.
      env_had=$(marker_value env_had); env_had=${env_had:-0}
      env_prev=$(marker_value env_prev)
    else
      env_had=2
    fi
  fi
  printf 'from=%s\ntarget=%s\nbackup=%s\nbackup_size=%s\nstarted=%s\nbranch=%s\nenv_had=%s\nenv_prev=%s\n' \
    "$current" "$target" "$backup_file" "$size" "$started_at" "$original_ref" "$env_had" "$env_prev" > "$pending_file"
fi
changes_begun=1
version=${target#v}
if [ "${NO_CHECKOUT:-0}" = 1 ]; then
  say "NO_CHECKOUT=1: leaving the checkout as it is."
else
  checkout_open=1
  if ! run git checkout --detach "$target"; then
    checkout_open=0
    fail "git checkout --detach $target failed; the checkout and .env were not changed"
  fi
  checkout_open=0
fi
[ "$phase" = stopped ] || phase=staged
if [ "$dry" = 1 ]; then
  say "[dry run] set TEXAU_VERSION=$version in $env_path"
  phase=prep
else
  pin_env_version "$version" || fail "could not update $env_path (TEXAU_VERSION=$version)"
  env_pinned=1
fi
export TEXAU_VERSION=$version

# --- 8. images (the old version keeps running) ------------------------------------
if run docker compose pull; then
  :
else
  img=$(docker compose config --images 2>/dev/null | grep texau-backend | sed -n 1p || true)
  if [ -z "$img" ] || docker manifest inspect "$img" >/dev/null 2>&1; then
    fail "docker compose pull failed (network, registry login, rate limit, or an unreadable image reference)"
  fi
  say "upgrade: no published images for $target ($img not found); building from source instead."
  mem=$(docker info --format '{{.MemTotal}}' 2>/dev/null || echo 0)
  if [ "$mem" -gt 0 ] && [ $((mem / 1048576)) -lt 5632 ] && [ "${TEXAU_SKIP_MEMORY_CHECK:-}" != 1 ]; then
    fail "Docker has $(((mem + 536870912) / 1073741824)) GB of memory; building the web app needs about 6 GB. Raise it, or set TEXAU_SKIP_MEMORY_CHECK=1"
  fi
  run docker compose build || fail "docker compose build failed"
fi

# --- 9. stop, migrate, start ------------------------------------------------------
say "Stopping the app services for the migration."
[ "$dry" = 1 ] || phase=stopped
# shellcheck disable=SC2086
run docker compose stop $APP_SERVICES || fail "could not stop the app services"
run docker compose run --rm migrate || fail "the migration failed; the app services were left stopped (docker compose logs migrate)"
run docker compose up -d --no-build --remove-orphans || fail "docker compose up failed"
[ "$dry" = 1 ] || phase=starting

# --- 10. wait for the new version -------------------------------------------------
if [ "$dry" = 1 ]; then
  say "[dry run] wait for http://localhost:${port}/api/v1/config to report $version"
  say "Dry run finished; nothing was changed."
  exit 0
fi
wait_s=${UPGRADE_WAIT_SECONDS:-180}
poll_s=${UPGRADE_POLL_SECONDS:-3}
waited=0
while :; do
  body=$(curl -fsS --max-time 5 "http://localhost:${port}/api/v1/config" 2>/dev/null || true)
  got=$(printf '%s' "$body" | sed -n 's/.*"version"[ ]*:[ ]*"\([^"]*\)".*/\1/p' | sed -n 1p)
  if [ "${got#v}" = "$version" ]; then break; fi
  if [ "$waited" -ge "$wait_s" ]; then
    fail "the backend did not report version $version within ${wait_s}s"
  fi
  sleep "$poll_s"
  waited=$((waited + poll_s))
done

rm -f "$pending_file"
say "Upgraded to $target."
[ -z "$backup_file" ] || say "Backup kept at $backup_file"
if [ "${NO_CHECKOUT:-0}" != 1 ] && [ -n "$original_ref" ]; then
  say "You were on '$original_ref'. This checkout is now detached at $target; to return to your branch later: git checkout $original_ref"
fi

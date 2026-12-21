#!/bin/sh
# Fail if a file that would be published contains a baked-in credential.
#
#   scripts/check-no-embedded-secrets.sh [dir]   # default: this repo
#
# Scans every file git would publish (tracked, plus untracked files that are
# not ignored), tests, fixtures and lock files included. Outside a git repo
# (for example an exported tree before its first commit) it scans every file.
# Fake credentials must match both the path and the exact value in
# scripts/secret-scan-allowlist.txt.
# Placeholders ({{api_key}}, ${VAR}) do not match. Prints file:line only,
# never the matched value.
set -eu

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname "$0")" && pwd)
ROOT=$(CDPATH='' cd -- "${1:-$SCRIPT_DIR/..}" && pwd)
cd "$ROOT"

raw=$(mktemp)
list=$(mktemp)
list_all=$(mktemp)
list_exist=$(mktemp)
trap 'rm -f "$raw" "$list" "$list_all" "$list_exist"' EXIT

if git rev-parse --is-inside-work-tree >/dev/null 2>&1 && [ "$(git rev-parse --show-toplevel)" = "$ROOT" ]; then
  git ls-files --cached --others --exclude-standard > "$list_all"
else
  find . -type f -not -path './.git/*' | sed 's|^\./||' > "$list_all"
fi

: > "$list_exist"
while IFS= read -r path; do
  [ -f "$path" ] || continue
  # The allowlist holds the fake values themselves, so it cannot scan clean.
  [ "$path" = scripts/secret-scan-allowlist.txt ] && continue
  printf '%s\n' "$path" >> "$list_exist"
done < "$list_all"

# Reads file:line:match lines and drops those whose file and exact matched
# value are listed in scripts/secret-scan-allowlist.txt (path<TAB>value).
allowlist="$ROOT/scripts/secret-scan-allowlist.txt"
[ -f "$allowlist" ] || allowlist="$SCRIPT_DIR/secret-scan-allowlist.txt"
drop_allowed() {
  if [ ! -f "$allowlist" ]; then
    cat
    return 0
  fi
  awk -F '\t' -v allow="$allowlist" '
    BEGIN {
      while ((getline line < allow) > 0) {
        if (line ~ /^[ \t]*(#|$)/) continue
        split(line, f, "\t")
        ok[f[1] "\t" f[2]] = 1
      }
    }
    {
      p1 = index($0, ":"); rest = substr($0, p1 + 1)
      p2 = index(rest, ":")
      file = substr($0, 1, p1 - 1)
      match_text = substr(rest, p2 + 1)
      if (!((file "\t" match_text) in ok) && !(("*\t" match_text) in ok)) print
    }'
}

fail=0
scan() {
  # $1 pattern  $2 label
  if [ ! -s "$list_exist" ]; then
    return 0
  fi
  # shellcheck disable=SC2016 # Expanded by the child shell.
  tr '\n' '\0' < "$list_exist" | xargs -0 sh -c '
    pattern=$1
    shift
    grep -H -n -o -E -I -- "$pattern" "$@" || [ "$?" = 1 ]
  ' sh "$1" > "$raw"
  hits=$(drop_allowed < "$raw")
  if [ -n "$hits" ]; then
    echo "embedded secret ($2):" >&2
    # file:line only. Never echo the secret.
    printf '%s\n' "$hits" | cut -d: -f1-2 >&2
    fail=1
  fi
}

# Patterns live in scripts/secret-patterns.txt (label<TAB>regex), shared with
# scripts/scan-history-secrets.sh. A copied tree without that file uses the
# copy next to this script.
patterns="$ROOT/scripts/secret-patterns.txt"
[ -f "$patterns" ] || patterns="$SCRIPT_DIR/secret-patterns.txt"
if [ ! -s "$patterns" ]; then
  echo "check-no-embedded-secrets: secret-patterns.txt not found; refusing to report ok" >&2
  exit 1
fi
tab=$(printf '\t')
while IFS="$tab" read -r label pattern; do
  case "$label" in '' | \#*) continue ;; esac
  scan "$pattern" "$label"
done < "$patterns"

if [ "$fail" -ne 0 ]; then
  echo "check-no-embedded-secrets: failed" >&2
  exit 1
fi
echo "check-no-embedded-secrets: ok ($(wc -l < "$list_exist" | tr -d ' ') files)"

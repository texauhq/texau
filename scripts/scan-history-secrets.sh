#!/usr/bin/env bash
# List credential-looking values anywhere in a repository's git history.
#
#   scripts/scan-history-secrets.sh [repo-dir]   # default: this repo
#
# check-no-embedded-secrets.sh checks the current files. This checks every
# commit on every branch and tag, because a value removed from the tree stays
# usable until it is rotated. For each distinct value it prints the pattern,
# a masked prefix, the length and the files it appeared in. It never prints a
# whole value.
#
# Test fixtures and placeholders show up too; that is expected. Rotate every
# value that is real, then record it as done.
set -euo pipefail

SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "${1:-$SCRIPT_DIR/..}" && pwd)
patterns=$SCRIPT_DIR/secret-patterns.txt
[ -f "$patterns" ] || { echo "scan-history-secrets: $patterns not found" >&2; exit 1; }

added=$(mktemp)
trap 'rm -f "$added"' EXIT
git -C "$repo" log --all -p --no-color --no-ext-diff -- . \
  ':(exclude)*pnpm-lock.yaml' ':(exclude)*package-lock.json' ':(exclude)*go.sum' \
  | grep '^+' > "$added" || true

echo "Repository: $repo ($(git -C "$repo" rev-list --all | wc -l | tr -d ' ') commits on all refs)"
found=0
while IFS=$'\t' read -r label pattern; do
  case "$label" in '' | \#*) continue ;; esac
  while IFS= read -r value; do
    [ -n "$value" ] || continue
    found=1
    files=$(git -C "$repo" log --all --format= --name-only -S"$value" | sort -u | head -3 | paste -sd ' ' -)
    in_tree=no
    git -C "$repo" grep -qF -- "$value" HEAD 2>/dev/null && in_tree=yes
    printf '%-24s %s… (%d chars)  in current tree: %-3s  files: %s\n' \
      "$label" "${value:0:9}" "${#value}" "$in_tree" "$files"
  done < <(grep -oE -- "$pattern" "$added" | sort -u)
done < "$patterns"

[ "$found" -eq 1 ] || echo "No credential-looking values found."

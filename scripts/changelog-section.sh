#!/bin/sh
# Print the body of one version's section of CHANGELOG.md.
#
#   scripts/changelog-section.sh v0.2.0 [file]
#
# The section starts at the heading "## v0.2.0" (anything after the version on that
# line, such as a date, is allowed) and ends before the next "## " heading. A "## "
# line inside a fenced code block does not end it. Blank lines at both ends are
# dropped. Exits 1 with "no changelog section for vX.Y.Z" on stderr when the version
# has no section or the section is empty.
set -eu

if [ $# -lt 1 ] || [ $# -gt 2 ]; then
  echo "usage: changelog-section.sh vX.Y.Z [file]" >&2
  exit 2
fi

tag=$1
root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
file=${2:-$root/CHANGELOG.md}

case "$tag" in
  v[0-9]*.[0-9]*.[0-9]*) ;;
  *) echo "changelog-section: not a version tag: $tag" >&2; exit 2 ;;
esac
if [ ! -f "$file" ]; then
  echo "changelog-section: $file not found" >&2
  exit 2
fi

body=$(awk -v tag="$tag" '
  function is_fence(l) { return l ~ /^ ? ? ?(```|~~~)/ }
  {
    if (!in_section) {
      if (index($0, "## " tag) == 1) {
        rest = substr($0, length("## " tag) + 1)
        if (rest == "" || rest ~ /^[ \t]/) { in_section = 1 }
      }
      next
    }
    if (is_fence($0)) { fenced = !fenced }
    if (!fenced && $0 ~ /^## /) { exit }
    print
  }
' "$file")

# Trim blank lines at both ends.
body=$(printf '%s\n' "$body" | awk '
  NF { started = 1 }
  started { lines[++n] = $0 }
  END {
    while (n > 0 && lines[n] !~ /[^ \t]/) n--
    for (i = 1; i <= n; i++) print lines[i]
  }')

if [ -z "$body" ]; then
  echo "no changelog section for $tag" >&2
  exit 1
fi
printf '%s\n' "$body"

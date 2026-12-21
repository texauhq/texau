#!/bin/sh
# Decide whether release notes carry a real security entry.
#
#   scripts/changelog-has-security.sh [notes-file]     (reads stdin without a file)
#
# Exits 0 when the "### Security" section has at least one list entry, 1 otherwise. The release
# job uses it to mark a release title "[security]". Not counted: HTML comments (also commented-out
# bullets and multi-line comments), an entry that only says None, N/A or Nothing, a missing or
# empty section. CRLF line endings are accepted.
set -eu

if [ $# -gt 1 ]; then
  echo "usage: changelog-has-security.sh [notes-file]" >&2
  exit 2
fi
if [ $# -eq 1 ] && [ ! -f "$1" ]; then
  echo "changelog-has-security: $1 not found" >&2
  exit 2
fi

awk '
  {
    sub(/\r$/, "")
    line = $0
    out = ""
    while (line != "") {
      if (in_comment) {
        i = index(line, "-->")
        if (i == 0) { line = ""; break }
        line = substr(line, i + 3)
        in_comment = 0
      } else {
        i = index(line, "<!--")
        if (i == 0) { out = out line; line = ""; break }
        out = out substr(line, 1, i - 1)
        line = substr(line, i + 4)
        in_comment = 1
      }
    }
    if (out ~ /^(#|##|###)[ \t]/) {
      in_sec = (out ~ /^###[ \t]+Security[ \t]*$/)
      next
    }
    if (!in_sec || out !~ /^[ \t]*[-*+][ \t]+/) next
    text = out
    sub(/^[ \t]*[-*+][ \t]+/, "", text)
    sub(/[ \t]+$/, "", text)
    text = tolower(text)
    sub(/[.!]+$/, "", text)
    if (text == "" || text == "none" || text == "n/a" || text == "na" || text == "nothing") next
    found = 1
  }
  END { exit !found }
' "$@"

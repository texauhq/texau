#!/bin/bash
# Tests for scripts/changelog-section.sh. Run: bash scripts/tests/changelog-section.test.sh
set -u

root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)

# The scripts use awk, and awk differs between machines (Ubuntu runners ship mawk, many
# developer machines gawk). Without TEST_AWK_NAME this file re-runs itself once per awk found,
# with an `awk` symlink to it first on PATH, and fails if any run fails.
if [ -z "${TEST_AWK_NAME:-}" ]; then
  shim=$(mktemp -d)
  trap 'rm -rf "$shim"' EXIT
  status=0
  ran=0
  for impl in gawk mawk original-awk nawk busybox; do
    bin=$(command -v "$impl" 2>/dev/null) || continue
    case "$impl" in
      busybox) "$bin" awk 'BEGIN{exit 0}' >/dev/null 2>&1 || continue ;;
    esac
    rm -rf "$shim/bin"; mkdir "$shim/bin"
    if [ "$impl" = busybox ]; then
      printf '#!/bin/sh\nexec %s awk "$@"\n' "$bin" > "$shim/bin/awk"; chmod +x "$shim/bin/awk"
    else
      ln -s "$bin" "$shim/bin/awk"
    fi
    ran=$((ran + 1))
    echo "== awk: $impl ($bin)"
    PATH="$shim/bin:$PATH" TEST_AWK_NAME=$impl bash "$0" || status=1
  done
  if [ "$ran" -eq 0 ]; then
    echo "== awk: system default"
    TEST_AWK_NAME=default bash "$0" || status=1
  fi
  exit "$status"
fi

script="$root/scripts/changelog-section.sh"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
fail=0

cat > "$tmp/CHANGELOG.md" <<'FIXTURE'
# Changelog

## Unreleased

## v0.3.0

### Added
- Newest thing.

## v0.2.0

### Added
- Middle thing.

### Upgrade notes
None.

## v0.1.0

### Added
- Oldest thing.
FIXTURE

cat > "$tmp/fenced.md" <<'FIXTURE'
## v0.2.0

### Upgrade notes
Run this:

```md
## not a heading
still the same section
```

Done.

## v0.1.0

- old
FIXTURE

ok() { echo "ok - $1"; }
bad() { echo "not ok - $1" >&2; fail=1; }

# 1. The middle version prints exactly, without neighbouring headings.
want=$'### Added\n- Middle thing.\n\n### Upgrade notes\nNone.'
got=$(sh "$script" v0.2.0 "$tmp/CHANGELOG.md" 2>"$tmp/err"); code=$?
if [ "$code" -eq 0 ] && [ "$got" = "$want" ]; then ok "middle section printed exactly"; else bad "middle section: code=$code got=[$got]"; fi

# 2. An unknown version exits 1 with the message on stderr and nothing on stdout.
got=$(sh "$script" v9.9.9 "$tmp/CHANGELOG.md" 2>"$tmp/err"); code=$?
if [ "$code" -eq 1 ] && [ -z "$got" ] && [ "$(cat "$tmp/err")" = "no changelog section for v9.9.9" ]; then ok "unknown version exits 1"; else bad "unknown version: code=$code out=[$got] err=[$(cat "$tmp/err")]"; fi

# 3. A "## " line inside a code fence does not cut the section short.
want=$'### Upgrade notes\nRun this:\n\n```md\n## not a heading\nstill the same section\n```\n\nDone.'
got=$(sh "$script" v0.2.0 "$tmp/fenced.md" 2>"$tmp/err"); code=$?
if [ "$code" -eq 0 ] && [ "$got" = "$want" ]; then ok "fenced heading does not end the section"; else bad "fenced: code=$code got=[$got]"; fi

# Not counted in the three above: v0.1.0 must not match v0.1.0x style prefixes, and the
# last section runs to the end of the file.
got=$(sh "$script" v0.1.0 "$tmp/CHANGELOG.md" 2>/dev/null)
[ "$got" = $'### Added\n- Oldest thing.' ] || bad "last section runs to end of file: [$got]"


# Security detection (scripts/changelog-has-security.sh). Each case: expected exit code, notes.
has_security="$root/scripts/changelog-has-security.sh"
sec_case() { # name want-code notes
  printf '%s' "$3" > "$tmp/sec.md"
  sh "$has_security" "$tmp/sec.md"; code=$?
  if [ "$code" -eq "$2" ]; then ok "security: $1"; else bad "security: $1 (want $2, got $code)"; fi
}
sec_case "empty section" 1 $'### Added\n- x\n\n### Security\n\n### Fixed\n- y\n'
sec_case "only an HTML comment" 1 $'### Security\n<!-- Security fixes go here. -->\n'
sec_case "multi-line comment with a bullet" 1 $'### Security\n<!--\n- example entry\n-->\n'
sec_case "- None." 1 $'### Security\n- None.\n'
sec_case "- None" 1 $'### Security\n- None\n'
sec_case "- N/A" 1 $'### Security\n- N/A\n'
sec_case "commented-out bullet" 1 $'### Security\n<!-- - Fixed CVE-1 -->\n'
sec_case "real bullet" 0 $'### Security\n- Fixed CVE-1.\n'
sec_case "real bullet, CRLF" 0 $'### Security\r\n- Fixed CVE-1.\r\n\r\n### Fixed\r\n- y\r\n'
sec_case "None, CRLF" 1 $'### Security\r\n- None.\r\n'
sec_case "missing section" 1 $'### Added\n- Security hardening of the login page.\n'
sec_case "entry in another section only" 1 $'### Security\n\n### Fixed\n- Fixed CVE-1.\n'
sec_case "bullet after a comment on one line" 0 $'### Security\n<!-- note --> \n- Real fix.\n'

exit "$fail"

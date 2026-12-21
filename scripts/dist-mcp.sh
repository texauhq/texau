#!/bin/sh
# Cross-build and package texau-mcp release archives and SHA-256 checksums.
#
# Output (in dist/), and nothing else:
#   texau-mcp_<version>_<os>_<arch>.tar.gz         Unix release archives
#   texau-mcp_<version>_windows_amd64.zip          Windows release archive
#   texau-mcp_<version>_checksums.txt              SHA-256 checksums of every other file in dist/
# The binaries are built in a temporary folder and only shipped inside the archives.
#
# Usage:
#   sh scripts/dist-mcp.sh [version]
#   VERSION=0.2.0 sh scripts/dist-mcp.sh
set -eu

ROOT=$(CDPATH='' cd -- "$(dirname "$0")/.." && pwd)
DIST_DIR="$ROOT/dist"
BACKEND_DIR="$ROOT/services/backend"
VERSION_PKG="github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge"

VERSION="${1:-${VERSION:-}}"
if [ -z "$VERSION" ]; then
  if tag=$(git -C "$ROOT" describe --tags --exact-match HEAD 2>/dev/null); then
    VERSION="$tag"
  else
    VERSION="0.1.0-preview"
  fi
fi
VERSION="${VERSION#v}"
# The version goes into -ldflags and file names: letters, digits, dots, plus and minus only,
# starting with a letter or digit (a tag like v1.2.3 or 1.2.3-rc.1; "dev" for non-releases).
case "$VERSION" in
  [0-9A-Za-z]*) ;;
  *) echo "dist-mcp: invalid version '$VERSION'" >&2; exit 1 ;;
esac
case "$VERSION" in
  *[!0-9A-Za-z.+-]*) echo "dist-mcp: invalid version '$VERSION'" >&2; exit 1 ;;
esac

TARGETS="
linux/amd64
linux/arm64
darwin/amd64
darwin/arm64
windows/amd64
"

# The release build and the exported source have different Git timestamps.
# Use the first date supported by ZIP unless the caller supplies a later epoch.
SOURCE_DATE_EPOCH=${SOURCE_DATE_EPOCH:-315532800}
case "$SOURCE_DATE_EPOCH" in
  ''|*[!0-9]*) echo "dist-mcp: invalid SOURCE_DATE_EPOCH '$SOURCE_DATE_EPOCH'" >&2; exit 1 ;;
esac
if [ "$SOURCE_DATE_EPOCH" -lt 315532800 ]; then
  SOURCE_DATE_EPOCH=315532800
fi
export SOURCE_DATE_EPOCH

# The archives are written by the pinned Go toolchain itself (no Python or system zlib), so the
# same commit gives the same bytes on any machine with that toolchain. The toolchain is the
# one go.mod names; another one is refused unless DIST_MCP_ALLOW_OTHER_GO=1.
WANT_GO=$(sed -n 's/^toolchain //p' "$BACKEND_DIR/go.mod")
HAVE_GO=$(cd "$BACKEND_DIR" && go env GOVERSION)
if [ -n "$WANT_GO" ] && [ "$HAVE_GO" != "$WANT_GO" ] && [ "${DIST_MCP_ALLOW_OTHER_GO:-}" != "1" ]; then
  echo "dist-mcp: go.mod pins $WANT_GO, but go is $HAVE_GO; the archives would not match a release build" >&2
  exit 1
fi

sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$@"
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$@"
  else
    echo "dist-mcp: need sha256sum or shasum to write checksums" >&2
    exit 1
  fi
}

# make_archive <staging parent> <folder name> <archive path>: a .tar.gz or .zip of the folder.
make_archive() {
  "$ARCHIVER" "$1" "$2" "$3"
}

LDFLAGS="-s -w -buildid= -X ${VERSION_PKG}.ServerVersion=${VERSION}"

# build_dist <output folder>: the archives and checksums file for every target.
build_dist() {
  out="$1"
  work=$(mktemp -d "$TMP_DIR/build.XXXXXX")
  archives=""
  for target in $TARGETS; do
    goos="${target%/*}"
    goarch="${target#*/}"
    ext=""
    if [ "$goos" = "windows" ]; then
      ext=".exe"
    fi

    base="texau-mcp_${VERSION}_${goos}_${goarch}"
    bin_out="$work/bin/${base}${ext}"
    mkdir -p "$work/bin"

    echo "Building ${base}${ext}..."
    (
      cd "$BACKEND_DIR"
      CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" GOFLAGS="${GOFLAGS:-}" \
        go build -trimpath -buildvcs=false -ldflags "$LDFLAGS" -o "$bin_out" ./cmd/texau-mcp
    )

    stage_dir="$work/$base"
    mkdir -p "$stage_dir"
    cp "$bin_out" "$stage_dir/texau-mcp${ext}"
    chmod 0755 "$stage_dir/texau-mcp${ext}"
    cp "$ROOT/LICENSE" "$stage_dir/LICENSE"
    cp "$ROOT/docs/public/mcp.md" "$stage_dir/mcp.md"
    chmod 0644 "$stage_dir/LICENSE" "$stage_dir/mcp.md"

    if [ "$goos" = "windows" ]; then
      archive="${base}.zip"
    else
      archive="${base}.tar.gz"
    fi
    make_archive "$work" "$base" "$out/$archive"
    archives="$archives $archive"
  done
  (
    cd "$out"
    # shellcheck disable=SC2086
    sha256_file $archives > "texau-mcp_${VERSION}_checksums.txt"
  )
}

mkdir -p "$DIST_DIR"
rm -f "$DIST_DIR"/texau-mcp_*

TMP_DIR=$(mktemp -d "${TMPDIR:-/tmp}/texau-mcp-dist.XXXXXX")
cleanup() {
  rm -rf "$TMP_DIR"
}
trap cleanup EXIT

ARCHIVER="$TMP_DIR/distarchive"
(cd "$BACKEND_DIR" && CGO_ENABLED=0 go build -trimpath -o "$ARCHIVER" ./cmd/texau-mcp/internal/distarchive)

build_dist "$DIST_DIR"

CHECKSUMS_NAME="texau-mcp_${VERSION}_checksums.txt"
CHECKSUMS_FILE="$DIST_DIR/$CHECKSUMS_NAME"

# Every artifact in dist/ must be in the checksums file (the upload reads its list from it).
for f in "$DIST_DIR"/texau-mcp_"${VERSION}"_*; do
  name=$(basename "$f")
  [ "$name" = "$CHECKSUMS_NAME" ] && continue
  if ! awk '{print $2}' "$CHECKSUMS_FILE" | sed 's/^\*//' | grep -qxF "$name"; then
    echo "dist-mcp: $name is not in $CHECKSUMS_NAME" >&2
    exit 1
  fi
done

# Reproducibility check: a second build from scratch must give the same checksums, byte for
# byte. DIST_MCP_SKIP_REPRO_CHECK=1 skips it (it doubles the build time).
if [ "${DIST_MCP_SKIP_REPRO_CHECK:-}" != "1" ]; then
  echo "Building again to check the archives are reproducible..."
  second="$TMP_DIR/second"
  mkdir -p "$second"
  build_dist "$second" > /dev/null
  if ! cmp -s "$CHECKSUMS_FILE" "$second/$CHECKSUMS_NAME"; then
    echo "dist-mcp: a second build gave different archives:" >&2
    diff "$CHECKSUMS_FILE" "$second/$CHECKSUMS_NAME" >&2 || true
    exit 1
  fi
  echo "Reproducible: a second build gave identical checksums."
fi

echo "Wrote release artifacts for texau-mcp ${VERSION} to dist/ (SOURCE_DATE_EPOCH=${SOURCE_DATE_EPOCH}):"
ls -lh "$DIST_DIR"/texau-mcp_"${VERSION}"_*

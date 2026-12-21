#!/bin/sh
# Measure test coverage of texau-mcp: the mcpbridge package and the cmd/texau-mcp binary,
# unit tests and the stdio end-to-end suite together. The e2e suite runs a binary built with
# `go build -cover`, whose children write counters to GOCOVERDIR; `go tool covdata` merges them
# with the unit tests' counters. The fake API (mcpbridge/fakeapi) is test code and not measured.
#
# Usage: sh scripts/mcp-coverage.sh [out-dir]   (default: a new temporary folder)
# Prints the total and every function below 100%, lowest first. Writes cover.out and func.txt.
# MIN_COVERAGE=<percent> makes it fail below that total.
set -eu

ROOT=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
OUT="${1:-$(mktemp -d "${TMPDIR:-/tmp}/texau-mcp-cover.XXXXXX")}"
mkdir -p "$OUT"
OUT=$(CDPATH= cd -- "$OUT" && pwd)
rm -rf "$OUT/unit" "$OUT/e2e" "$OUT/merged"
mkdir -p "$OUT/unit" "$OUT/e2e" "$OUT/merged"

MOD=github.com/texauhq/texau-v3-workflows/services/backend
PKGS="$MOD/mcpbridge,$MOD/cmd/texau-mcp"

cd "$ROOT/services/backend"

echo "Unit tests..."
go test -count=1 -cover -covermode=atomic -coverpkg="$PKGS" ./mcpbridge/... ./cmd/texau-mcp \
  -args -test.gocoverdir="$OUT/unit" > "$OUT/unit.log" 2>&1 || { cat "$OUT/unit.log"; exit 1; }

echo "Coverage build of texau-mcp and the e2e suite..."
go build -cover -covermode=atomic -coverpkg="$PKGS" -o "$OUT/texau-mcp" ./cmd/texau-mcp
GOCOVERDIR="$OUT/e2e" MCP_E2E_BRIDGE_BIN="$OUT/texau-mcp" \
  go test -count=1 -tags e2e -run 'TestE2E' ./cmd/texau-mcp > "$OUT/e2e.log" 2>&1 || { cat "$OUT/e2e.log"; exit 1; }

go tool covdata merge -i="$OUT/unit,$OUT/e2e" -o "$OUT/merged"
go tool covdata textfmt -i="$OUT/merged" -o "$OUT/cover.out"
go tool cover -func="$OUT/cover.out" > "$OUT/func.txt"

echo
echo "Functions below 100% (lowest first):"
grep -v '^total:' "$OUT/func.txt" | awk '$NF != "100.0%"' | sort -t'	' -k3 -n | awk '{sub(/^.*services\/backend\//, ""); print}' | sort -k3 -n
total=$(awk '/^total:/ {print $NF}' "$OUT/func.txt")
echo
echo "Total coverage (mcpbridge + cmd/texau-mcp, unit + e2e): $total"
echo "Profiles: $OUT/cover.out, $OUT/func.txt"

if [ -n "${MIN_COVERAGE:-}" ]; then
  if awk -v t="${total%\%}" -v m="$MIN_COVERAGE" 'BEGIN { exit !(t + 0 < m + 0) }'; then
    echo "coverage $total is below MIN_COVERAGE=$MIN_COVERAGE%" >&2
    exit 1
  fi
fi

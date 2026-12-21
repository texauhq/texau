#!/bin/sh
# Terraform external data source. Reads {"repo","ref","out"} on stdin, writes
# `git archive <ref>` of the repo to <out> and prints {"path","commit"}.
# Only committed files are included: no .env, no uncommitted changes.
set -eu

input=$(cat)
repo=$(printf '%s' "$input" | jq -r .repo)
ref=$(printf '%s' "$input" | jq -r .ref)
out=$(printf '%s' "$input" | jq -r .out)

if ! commit=$(git -C "$repo" rev-parse --verify --quiet "$ref^{commit}"); then
  echo "build-source: git ref '$ref' not found in $repo" >&2
  exit 1
fi

mkdir -p "$(dirname "$out")"
git -C "$repo" archive --format=tar.gz -o "$out" "$commit"

jq -n --arg path "$out" --arg commit "$commit" '{path: $path, commit: $commit}'

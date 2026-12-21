#!/bin/sh
# Fail if a GitHub Actions workflow uses a trigger that runs code from a fork
# with this repository's secrets.
#
# pull_request_target and workflow_run run in the base repository's context,
# with its secrets and a write token. Combined with a checkout of the pull
# request's code, any fork can read those secrets. Fork pull requests run
# under pull_request, which gets no secrets; jobs that need secrets (the
# Vercel-preview e2e jobs) run only for branches of this repository, and a
# maintainer re-runs them after review. Do not "fix" that with these triggers.
#
# One exception: cla.yml uses pull_request_target for the CLA bot. It never
# checks out code and only runs in the public repository.
set -eu

ROOT=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
cd "$ROOT"

hits=$(grep -nE '^\s*(pull_request_target|workflow_run)\s*:' .github/workflows/*.yml .github/workflows/*.yaml 2>/dev/null | grep -v '^\.github/workflows/cla\.yml:' || true)
if [ -n "$hits" ]; then
  echo "check-workflows: these triggers expose repository secrets to fork code:" >&2
  printf '%s\n' "$hits" >&2
  echo "See the comment at the top of scripts/check-workflows.sh." >&2
  exit 1
fi
echo "check-workflows: ok"

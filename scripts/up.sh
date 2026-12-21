#!/bin/sh
# make up / make rebuild: start the whole stack in Docker.
#
#   scripts/up.sh            # build only when needed, then start
#   scripts/up.sh --build    # always rebuild the images (make rebuild)
#
# "When needed" means: an image is missing, or the source or the build-time
# web app settings changed since the last build here. A plain restart does
# not rebuild. The last build's inputs are kept in tmp/up/build-stamp.
set -eu

root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
cd "$root"

force=0
[ "${1:-}" = "--build" ] && force=1

if ! docker info >/dev/null 2>&1; then
  echo "up: Docker is not running. Start Docker Desktop (or the Docker service) and run make up again." >&2
  exit 1
fi

sh scripts/init-env.sh

# --- memory -------------------------------------------------------------------
# The web app's production build needs several GB. Docker Desktop often
# defaults to 2-4 GB, and an out-of-memory build fails with a confusing error.
min_gib=6
mem=$(docker info --format '{{.MemTotal}}' 2>/dev/null || echo 0)
mem_gib=$(((mem + 536870912) / 1073741824))
# A "6 GB" VM reports a little under 6 GiB, so compare against 5.5 GiB (as upgrade.sh does).
if [ "$mem" -gt 0 ] && [ $((mem / 1048576)) -lt 5632 ]; then
  echo "up: Docker has ${mem_gib} GB of memory; building the web app needs about ${min_gib} GB." >&2
  echo "    Docker Desktop: Settings > Resources > Memory. Then run make up again." >&2
  echo "    To try anyway: TEXAU_SKIP_MEMORY_CHECK=1 make up" >&2
  [ "${TEXAU_SKIP_MEMORY_CHECK:-}" = "1" ] || exit 1
fi

# --- build stamp ----------------------------------------------------------------
env_value() {
  grep -E "^$1=" .env 2>/dev/null | tail -n 1 | cut -d= -f2- || true
}

hash() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum | cut -d' ' -f1; else shasum -a 256 | cut -d' ' -f1; fi
}

stamp_inputs() {
  # Settings the web app image bakes in at build time (see docker-compose.yml).
  # The public URLs are not among them: the image takes those at start.
  for key in EDITION SUPPORT_EMAIL DOCS_URL; do
    printf '%s=%s\n' "$key" "$(env_value "$key")"
  done
  if git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
    git rev-parse HEAD
    # Uncommitted and untracked changes count too.
    git status --porcelain=v1 --untracked-files=all | hash
    git diff HEAD | hash
  else
    # Not a git checkout (for example a downloaded archive): always build.
    date +%s
  fi
}

stamp_file=tmp/up/build-stamp
mkdir -p tmp/up
stamp=$(stamp_inputs | hash)
build=$force
if [ "$build" -eq 0 ]; then
  if [ ! -f "$stamp_file" ] || [ "$(cat "$stamp_file")" != "$stamp" ]; then
    build=1
  fi
fi

if [ "$build" -eq 1 ]; then
  echo "==> building and starting TexAu (the first build takes several minutes)"
  docker compose up -d --build --wait
  printf '%s\n' "$stamp" > "$stamp_file"
else
  echo "==> starting TexAu (no changes since the last build; make rebuild forces one)"
  docker compose up -d --wait
fi

app=$(env_value FRONTEND_URL); api=$(env_value BACKEND_URL)
rmq=$(env_value RABBITMQ_UI_PORT); minio=$(env_value MINIO_CONSOLE_PORT)
cat <<EOF

TexAu is up.
  App:         ${app:-http://localhost:3000}  (the first account you create is the admin)
  API:         ${api:-http://localhost:8080}/api/v1
  RabbitMQ UI: http://localhost:${rmq:-15672}
  MinIO:       http://localhost:${minio:-9001}
  Logs: make logs    Stop: make down    Force a rebuild: make rebuild
EOF

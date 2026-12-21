#!/usr/bin/env bash
# make dev: the whole app with hot reload for the web app.
#
# Infra (Postgres, Redis, RabbitMQ, MinIO, migrations) runs in Docker. The
# backend, the workflow service and the Next.js dev server run on this machine,
# all in this terminal. Ctrl-C stops the three processes; the infra containers
# keep running (`make down` stops them).
#
# Needs: Docker, Go, Node 22 and pnpm (`corepack enable`).
#
# Ports: web 3000, backend 8080 (gRPC 5050), workflow 8082.
# Override with DEV_WEB_PORT, DEV_BACKEND_PORT, DEV_WORKFLOW_PORT.
#
# Config comes from the root .env (the same file `make up` uses). Go code
# change: Ctrl-C and run `make dev` again (it rebuilds).
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"

web_port=${DEV_WEB_PORT:-3000}
backend_port=${DEV_BACKEND_PORT:-8080}
workflow_port=${DEV_WORKFLOW_PORT:-8082}

need() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "dev: $1 not found. $2" >&2
    exit 1
  fi
}
need docker "Install Docker Desktop or Docker Engine."
need go "Install Go 1.24+ (https://go.dev/dl)."
need node "Install Node.js 22."
need pnpm "Run: corepack enable"

# --- .env -------------------------------------------------------------------
sh scripts/init-env.sh

# Read KEY=VALUE lines from .env without evaluating them as shell.
env_keys=()
while IFS= read -r line || [ -n "$line" ]; do
  case "$line" in '' | \#*) continue ;; esac
  key=${line%%=*}
  value=${line#*=}
  case "$key" in *[!A-Za-z0-9_]* | '') continue ;; esac
  case "$value" in
    \"*\") value=${value#\"}; value=${value%\"} ;;
    \'*\') value=${value#\'}; value=${value%\'} ;;
  esac
  export "$key=$value"
  env_keys+=("$key")
done < .env

# --- infra --------------------------------------------------------------------
# Add the dev override to whatever compose files .env selects (COMPOSE_FILE).
export COMPOSE_FILE="${COMPOSE_FILE:-docker-compose.yml}:docker-compose.dev.yml"
compose=(docker compose)

# If `make up` is running, its app containers hold the same ports.
"${compose[@]}" stop backend workflow frontend >/dev/null 2>&1 || true

echo "==> starting infra (postgres, redis, rabbitmq, minio, migrations)"
# `up --wait` fails on a one-shot that exits when nothing started with it
# depends on it, so the one-shots run with `run`, which returns their exit code.
"${compose[@]}" up -d --wait postgres redis rabbitmq minio
"${compose[@]}" run --build --rm migrate
"${compose[@]}" run --rm minio-init

# --- build --------------------------------------------------------------------
bin="$root/tmp/dev/bin"
mkdir -p "$bin"
echo "==> building backend and workflow"
(cd services/backend && go build -o "$bin/backend" .)
(cd services/workflow && go build -o "$bin/workflow" .)

echo "==> installing web dependencies"
pnpm -C web install --frozen-lockfile --prefer-offline

# --- environment for the host processes ----------------------------------------
# Both services call godotenv.Load(), which fills any variable that is not set
# from services/<svc>/.env. Those files are personal and may point at other
# infrastructure, so every name in them is set to empty first. Empty means
# "use the default" to the config loaders; values below and from the root
# .env still win.
blank_service_env() {
  local file=$1 name
  [ -f "$file" ] || return 0
  while IFS= read -r name; do
    export "$name="
  done < <(grep -oE '^[A-Za-z_][A-Za-z0-9_]*=' "$file" | tr -d '=' | sort -u)
}

# Each service gets exactly the environment compose gives its container
# (`docker compose config`, so the values from .env are already filled in).
# Only what differs on the host is overridden below: hostnames, ports and
# URLs. Nothing else is listed here, so make dev cannot drift from make up.
compose_env_file() {
  local service=$1 out=$2
  "${compose[@]}" config --format json | node -e '
    let raw = "";
    process.stdin.on("data", (c) => (raw += c));
    process.stdin.on("end", () => {
      const env = JSON.parse(raw).services[process.argv[1]].environment || {};
      for (const [k, v] of Object.entries(env)) {
        if (/[\r\n]/.test(String(v ?? ""))) throw new Error(`multi-line value for ${k}`);
        process.stdout.write(`${k}=${v ?? ""}\n`);
      }
    });' "$service" > "$out"
}

load_env_file() {
  local line
  while IFS= read -r line || [ -n "$line" ]; do
    export "${line%%=*}=${line#*=}"
  done < "$1"
}

env_dir="$root/tmp/dev/env"
mkdir -p "$env_dir"
chmod 700 "$env_dir"
compose_env_file backend "$env_dir/backend.env"
compose_env_file workflow "$env_dir/workflow.env"

# Host-side replacements for container hostnames and ports.
host_overrides() {
  export APP_ENV=development
  export DB_HOST=localhost
  export DB_PORT=${POSTGRES_PORT:-5432}
  export REDIS_HOST=localhost
  export REDIS_PORT=${DEV_REDIS_PORT:-6379}
  export RABBITMQ_URL="amqp://${RABBITMQ_USER:-texau}:${RABBITMQ_PASSWORD}@localhost:${DEV_RABBITMQ_PORT:-5672}/"
}

web_url="http://localhost:$web_port"
backend_url="http://localhost:$backend_port"

run_backend() {
  blank_service_env services/backend/.env
  load_env_file "$env_dir/backend.env"
  host_overrides
  export SERVER_PORT=$backend_port
  export BACKEND_URL=$backend_url
  export FRONTEND_URL=$web_url
  export APP_URL=$web_url
  # In make up only the frontend container (172.30.20.10) may set
  # X-Forwarded-For. Here the Next dev server calls from loopback, so trust
  # that instead. Every browser then shares one login rate-limit bucket,
  # which is fine on a dev machine.
  export TRUSTED_PROXIES=127.0.0.1,::1
  export S3_ENDPOINT=http://localhost:${MINIO_PORT:-9000}
  export S3_PUBLIC_ENDPOINT=http://localhost:${MINIO_PORT:-9000}
  # Compose binds gRPC to the container's private address; the host workflow dials loopback.
  export GRPC_BIND_HOST=127.0.0.1
  cd services/backend
  exec "$bin/backend"
}

run_workflow() {
  blank_service_env services/workflow/.env
  load_env_file "$env_dir/workflow.env"
  host_overrides
  export SERVER_PORT=$workflow_port
  export BACKEND_GRPC_ADDRESS=localhost:5050
  export WEBHOOK_BASE_URL=$backend_url
  export FRONTEND_URL=$web_url
  cd services/workflow
  exec "$bin/workflow"
}

run_web() {
  # The root .env is backend config. Keep it out of the web app: its env
  # check treats an empty value (for example CLERK_SECRET_KEY=) as set.
  local key edition=${EDITION:-oss} minio_port=${MINIO_PORT:-9000}
  for key in "${env_keys[@]}"; do
    unset "$key"
  done
  # Process env beats web/apps/app/.env.local, so a hosted .env.local there
  # does not change what this runs.
  export NEXT_PUBLIC_TEXAU_EDITION=$edition
  export NEXT_PUBLIC_APP_URL=$web_url
  export NEXT_PUBLIC_API_URL=$backend_url/api/v1
  export NEXT_PUBLIC_STORAGE_URL=http://localhost:$minio_port
  export NEXT_TELEMETRY_DISABLED=1
  cd web/apps/app
  exec ./node_modules/.bin/next dev --turbopack -p "$web_port"
}

# --- run ----------------------------------------------------------------------
prefix() {
  awk -v p="$1" '{ print p $0; fflush() }'
}

pids=()
start() {
  local name=$1 fn=$2
  ( "$fn" ) > >(prefix "$(printf '%-9s| ' "$name")") 2>&1 &
  pids+=("$!")
}

stop_all() {
  trap - INT TERM EXIT
  echo
  echo "==> stopping backend, workflow and web (infra keeps running; make down stops it)"
  if [ "${#pids[@]}" -gt 0 ]; then
    kill "${pids[@]}" 2>/dev/null || true
  fi
  wait 2>/dev/null || true
}
trap stop_all EXIT
trap 'exit 130' INT TERM

start backend run_backend
# The workflow service dials the backend's gRPC port at start.
for _ in $(seq 1 60); do
  if curl -fsS "$backend_url/api/v1" >/dev/null 2>&1; then break; fi
  sleep 1
done
start workflow run_workflow
start web run_web

echo "==> web:      $web_url"
echo "==> backend:  $backend_url/api/v1"
echo "==> workflow: http://localhost:$workflow_port/health"
echo "==> Ctrl-C to stop"

# Stop everything when any one process exits (bash 3.2 has no `wait -n`).
while :; do
  for pid in "${pids[@]}"; do
    if ! kill -0 "$pid" 2>/dev/null; then
      echo "==> a process exited; stopping the rest" >&2
      exit 1
    fi
  done
  sleep 1
done

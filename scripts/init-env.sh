#!/bin/sh
# Prepare .env in $PWD for docker compose.
#
# Copies .env.example to .env only when .env is absent. An existing .env is
# never replaced. Fills only empty JWT_SECRET, ENCRYPTION_KEY, POSTGRES_PASSWORD,
# REDIS_PASSWORD, RABBITMQ_PASSWORD, S3_SECRET_ACCESS_KEY, WEBHOOK_HMAC_SECRET and GRPC_SHARED_SECRET.
# Secrets come from `openssl rand` when openssl is installed, otherwise from
# /dev/urandom.
# Re-run exits 0 and leaves values that are already set alone.
#
# On the first run in a terminal it also asks for the public URLs, so a
# server install does not end up pointing browsers at localhost. Set
# TEXAU_NONINTERACTIVE=1 to skip the questions (CI does not ask anyway).
set -eu

cd "$PWD"

created=0
if [ ! -f .env ]; then
  created=1
  if [ ! -f .env.example ]; then
    echo "init-env: .env.example not found in $PWD" >&2
    exit 1
  fi
  cp .env.example .env
fi

env_value() {
  key=$1
  line=$(grep -E "^${key}=" .env | head -n 1 || true)
  if [ -z "$line" ]; then
    printf '%s' ""
    return 0
  fi
  printf '%s' "${line#"$key="}"
}

is_blank() {
  t=$(printf '%s' "$1" | tr -d '[:space:]')
  [ -z "$t" ]
}

set_if_empty() {
  current=$(env_value "$1")
  if ! is_blank "$current"; then
    return 0
  fi
  set_value "$1" "$2"
}

# Replace KEY's line in .env (first match), or append it.
set_value() {
  key=$1
  value=$2
  tmp=$(mktemp)
  found=0
  while IFS= read -r line || [ -n "$line" ]; do
    case "$line" in
      "$key"=*)
        if [ "$found" -eq 0 ]; then
          printf '%s=%s\n' "$key" "$value"
          found=1
        fi
        ;;
      *)
        printf '%s\n' "$line"
        ;;
    esac
  done < .env > "$tmp"
  if [ "$found" -eq 0 ]; then
    printf '%s=%s\n' "$key" "$value" >> "$tmp"
  fi
  mv "$tmp" .env
}

# nbytes of hex. openssl when it is installed; /dev/urandom (via od) otherwise.
rand_hex() {
  nbytes=$1
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex "$nbytes"
    return
  fi
  if ! command -v od >/dev/null 2>&1; then
    echo "init-env: openssl is not installed and od is missing, so secrets cannot be generated" >&2
    exit 1
  fi
  od -An -N "$nbytes" -tx1 /dev/urandom | tr -d ' \n'
}

set_if_empty JWT_SECRET "$(rand_hex 32)"
set_if_empty ENCRYPTION_KEY "$(rand_hex 16)"
set_if_empty POSTGRES_PASSWORD "$(rand_hex 16)"
set_if_empty REDIS_PASSWORD "$(rand_hex 16)"
set_if_empty RABBITMQ_PASSWORD "$(rand_hex 16)"
set_if_empty S3_SECRET_ACCESS_KEY "$(rand_hex 16)"
set_if_empty WEBHOOK_HMAC_SECRET "$(rand_hex 32)"
set_if_empty GRPC_SHARED_SECRET "$(rand_hex 32)"

# --- public URLs (first run in a terminal only) -----------------------------------
strip_slash() {
  printf '%s' "${1%/}"
}

valid_origin() {
  case "$1" in
    http://*/* | https://*/*) return 1 ;;
    http://?* | https://?*) return 0 ;;
    *) return 1 ;;
  esac
}

# app.example.com -> api.example.com; example.com -> api.example.com
sibling() {
  scheme=${1%%://*}
  host=${1#*://}
  case "$host" in
    app.*) host=${host#app.} ;;
  esac
  printf '%s://%s.%s' "$scheme" "$2" "$host"
}

ask() {
  # $1 prompt  $2 default
  while :; do
    printf '%s [%s]: ' "$1" "$2" > /dev/tty
    IFS= read -r answer < /dev/tty || answer=""
    answer=$(strip_slash "${answer:-$2}")
    if valid_origin "$answer"; then
      printf '%s' "$answer"
      return 0
    fi
    echo "  Enter a URL like https://app.example.com (scheme and host, no path)." > /dev/tty
  done
}

if [ "$created" -eq 1 ] && [ "${TEXAU_NONINTERACTIVE:-}" != "1" ] && [ -t 0 ] && [ -t 1 ]; then
  cat > /dev/tty <<'EOF'

Where will people open TexAu?
  Press Enter to use it on this computer only (http://localhost:3000).
  On a server, enter the public URL of the web app, for example
  https://app.example.com. You can change it later in .env.
EOF
  printf 'Web app URL [http://localhost:3000]: ' > /dev/tty
  IFS= read -r app_url < /dev/tty || app_url=""
  app_url=$(strip_slash "$app_url")
  if [ -n "$app_url" ] && [ "$app_url" != "http://localhost:3000" ]; then
    while ! valid_origin "$app_url"; do
      echo "  Enter a URL like https://app.example.com (scheme and host, no path)." > /dev/tty
      printf 'Web app URL: ' > /dev/tty
      IFS= read -r app_url < /dev/tty || app_url=""
      app_url=$(strip_slash "$app_url")
    done
    api_url=$(ask "Backend (API) URL" "$(sibling "$app_url" api)")
    files_url=$(ask "File download URL (MinIO)" "$(sibling "$app_url" files)")
    set_value FRONTEND_URL "$app_url"
    set_value BACKEND_URL "$api_url"
    set_value S3_PUBLIC_ENDPOINT "$files_url"
    cat > /dev/tty <<EOF

Saved to .env. Point those three names at this server through a reverse
proxy with TLS (web app -> port 3000, API -> 8080, files -> 9000), then add
the proxy's address to TRUSTED_PROXIES. See docs/public/self-hosting.md.

EOF
  fi
fi

openrouter=$(env_value OPENROUTER_API_KEY)
if is_blank "$openrouter"; then
  echo "Left for you to set in .env: OPENROUTER_API_KEY"
fi

#!/bin/bash
# Installed on the instance as /usr/local/bin/texau-deploy (see user_data).
# Downloads the release (source + .env) from S3, rebuilds and restarts the
# compose stack, and waits for the backend. Safe to re-run; runs are serialised.
set -euo pipefail

exec 9>/var/lock/texau-deploy.lock
flock 9

# BUCKET, REGION, SOURCE_KEY, ENV_KEY
. /etc/texau/deploy.conf

APP=/opt/texau/app
NEW=/opt/texau/app.new
work=$(mktemp -d)
trap 'rm -rf "$work" "$NEW"' EXIT

echo "==> downloading release from s3://$BUCKET"
commit=$(aws s3api get-object --region "$REGION" --bucket "$BUCKET" --key "$SOURCE_KEY" \
  --query Metadata.commit --output text "$work/source.tar.gz")
if [[ ! "$commit" =~ ^[0-9a-f]{40}$ || ( -n "${1:-}" && "$commit" != "$1" ) ]]; then
  echo "Source archive commit does not match the requested build." >&2
  exit 1
fi
export TEXAU_VERSION="0.0.0-g$commit" TEXAU_COMMIT="$commit"
(umask 077 && aws s3 cp --only-show-errors --region "$REGION" "s3://$BUCKET/$ENV_KEY" "$work/env")

rm -rf "$NEW"
mkdir -p "$NEW"
tar -xzf "$work/source.tar.gz" -C "$NEW"
install -m 600 "$work/env" "$NEW/.env"

# Swap in the new tree. Compose project name is fixed (name: texau), so the
# named volumes carry over.
if [ -d "$APP" ]; then
  if [ -f "$APP/.release-ready" ] || [ ! -e "$APP.old" ]; then
    rm -rf "$APP.old"
    mv "$APP" "$APP.old"
  else
    mv "$APP" "$work/failed-app"
  fi
fi
mv "$NEW" "$APP"
cd "$APP"

PUBLIC_DOMAIN=$(grep -E '^PUBLIC_DOMAIN=' .env | cut -d= -f2- || true)
if [ -z "$PUBLIC_DOMAIN" ]; then
  echo "PUBLIC_DOMAIN missing from .env" >&2
  exit 1
fi

# Set by Terraform when frontend_mode = compose: Caddy serves the web app
# there. Empty means the web app is hosted elsewhere and is not started here.
APP_DOMAIN=$(grep -E '^APP_DOMAIN=' .env | cut -d= -f2- || true)

# Deploy-only compose additions, kept out of the repo's compose file:
# - rabbitmq: `rabbitmq-diagnostics ping` (the repo's healthcheck) passes
#   before the AMQP listener accepts connections, so the backend could start
#   too early, fail to dial RabbitMQ and exit. Wait for the ports instead.
# - caddy: TLS for the API (443), the web app (443 on APP_DOMAIN) and MinIO
#   (9443), automatic certificates. Fixed address 172.30.20.11 is in
#   TRUSTED_PROXIES.
# - frontend: off (a profile nothing enables) when APP_DOMAIN is empty.
cat > docker-compose.deploy.yml <<'YAML'
# Written by texau-deploy (infra/terraform/single-ec2/files/texau-deploy.sh).
services:
  rabbitmq:
    healthcheck:
      test: ["CMD", "rabbitmq-diagnostics", "-q", "check_port_connectivity"]

  caddy:
    image: caddy:2.8.4-alpine
    restart: unless-stopped
    depends_on:
      - backend
      - minio
    ports:
      - "80:80"
      - "443:443"
      - "9443:9443"
    volumes:
      - ./Caddyfile:/etc/caddy/Caddyfile:ro
      - caddy_data:/data
      - caddy_config:/config
    networks:
      default:
        ipv4_address: 172.30.20.11
YAML

if [ -z "$APP_DOMAIN" ]; then
  cat >> docker-compose.deploy.yml <<'YAML'

  frontend:
    profiles: ["external-frontend"]
YAML
fi

cat >> docker-compose.deploy.yml <<'YAML'

volumes:
  caddy_data:
  caddy_config:

YAML

# Caddy keeps the Host header, so MinIO's presigned signatures (signed for
# PUBLIC_DOMAIN:9443) verify. It flushes SSE responses immediately.
# The explicit http:// site replaces Caddy's automatic redirect, which picks
# the 9443 site when two HTTPS sites share a host.
cat > Caddyfile <<CADDY
http://$PUBLIC_DOMAIN {
	redir https://{host}{uri} 308
}

$PUBLIC_DOMAIN {
	handle {
		reverse_proxy backend:8080
	}
}

$PUBLIC_DOMAIN:9443 {
	reverse_proxy minio:9000
}
CADDY

if [ -n "$APP_DOMAIN" ]; then
  # Caddy keeps the Host header; the web app's sign-in checks it against
  # NEXT_PUBLIC_APP_URL (https://APP_DOMAIN).
  cat >> Caddyfile <<CADDY

http://$APP_DOMAIN {
	redir https://{host}{uri} 308
}

$APP_DOMAIN {
	reverse_proxy frontend:3000
}
CADDY
fi

# The images build from the repo root (COPY . .). Keep secrets and the
# deploy-only files out of the build context, so they never land in build
# layers and changing them does not force a full Go rebuild.
if [ ! -e .dockerignore ]; then
  printf '.env\ndocker-compose.deploy.yml\nCaddyfile\n.git\n' > .dockerignore
fi

# Make plain `docker compose ...` on the instance include the deploy file.
printf 'COMPOSE_FILE=docker-compose.yml:docker-compose.deploy.yml\nTEXAU_VERSION=%s\nTEXAU_COMMIT=%s\n' \
  "$TEXAU_VERSION" "$TEXAU_COMMIT" >> .env

# Build one image at a time. Parallel Go builds need more memory than a
# 2 GB instance has, and the box thrashes in swap for an hour.
# Old build cache filled the 16 GB disk (18 GB reclaimed once), so drop it first.
docker builder prune -af >/dev/null 2>&1 || true
docker image prune -f >/dev/null 2>&1 || true
services=$(docker compose config --services)
for svc in $services; do
  echo "==> docker compose build $svc"
  docker compose build "$svc" || exit 1
done

echo "==> docker compose up -d"
if ! docker compose up -d --remove-orphans; then
  docker compose ps -a
  docker compose logs --tail 60 migrate backend workflow || true
  exit 1
fi

# Each deploy replaces the app directory, and compose does not notice a
# changed bind-mounted file, so Caddy would keep serving the old Caddyfile.
docker compose up -d --force-recreate --no-deps caddy

echo "==> waiting for backend"
ok=0
for _ in $(seq 1 90); do
  if curl -fsS -o /dev/null --max-time 5 http://localhost:8080/api/v1/config; then
    ok=1
    break
  fi
  sleep 10
done

docker compose ps -a
if [ "$ok" != 1 ]; then
  docker compose logs --tail 80 backend
  echo "backend did not become healthy" >&2
  exit 1
fi

echo "==> waiting for HTTPS on $PUBLIC_DOMAIN (certificate issuance)"
tls=0
for _ in $(seq 1 36); do
  if curl -fsS -o /dev/null --max-time 5 --resolve "$PUBLIC_DOMAIN:443:127.0.0.1" \
    "https://$PUBLIC_DOMAIN/api/v1/config"; then
    tls=1
    break
  fi
  sleep 5
done
if [ "$tls" != 1 ]; then
  docker compose logs --tail 40 caddy
  echo "warning: HTTPS on $PUBLIC_DOMAIN not ready yet; the backend itself is up" >&2
fi

printf '%s\n' "$commit" > .release-ready
docker image prune -f >/dev/null
echo "==> deployed"

# Production image for the open-source frontend (Next.js standalone).
# Build from web/:
#   docker build -f apps/app/Dockerfile -t texau-frontend .
#
# One image serves any domain. By default the three public URLs are built in
# as placeholders, and docker-entrypoint.sh replaces them when the container
# starts, from these runtime variables:
#   TEXAU_APP_URL      e.g. https://app.example.com
#   TEXAU_API_URL      e.g. https://api.example.com   (the app adds /api/v1)
#   TEXAU_STORAGE_URL  e.g. https://files.example.com (optional)
# To bake fixed URLs in instead, pass NEXT_PUBLIC_APP_URL and
# NEXT_PUBLIC_API_URL (ending in /api/v1) as build args.
#
# The other NEXT_PUBLIC_* values below are still inlined at build time.
# NEXT_PUBLIC_TEXAU_EDITION defaults to oss.
#
# Optional build args:
#   NEXT_PUBLIC_AG_GRID_LICENSE
#   NEXT_PUBLIC_SENTRY_DSN
#   NEXT_PUBLIC_POSTHOG_KEY
#   NEXT_PUBLIC_POSTHOG_HOST
#   NEXT_PUBLIC_GROWTHBOOK_API_HOST
#   NEXT_PUBLIC_GROWTHBOOK_CLIENT_KEY
#   NEXT_PUBLIC_KNOCK_API_KEY
#   NEXT_PUBLIC_KNOCK_FEED_CHANNEL_ID
#   NEXT_PUBLIC_ASSETS_URL
#   NEXT_PUBLIC_LEGACY_ASSETS_URL
#   NEXT_PUBLIC_SUPPORT_EMAIL
#   NEXT_PUBLIC_WEBHOOK_URL
#   NEXT_PUBLIC_STORAGE_URL
#   NEXT_PUBLIC_DOCS_URL
#   NEXT_PUBLIC_RICHAPI_URL
#   NEXT_PUBLIC_BETTER_STACK_SOURCE_TOKEN
#
# Runtime only (set when the container starts, not at build):
#   TEXAU_API_INTERNAL_URL  backend URL as seen from this container,
#                           e.g. http://backend:8080/api/v1

FROM node:22-alpine AS deps
RUN npm i -g pnpm@10.11.0
WORKDIR /app
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml turbo.json ./
COPY apps/app/package.json apps/app/package.json
COPY packages/analytics/package.json packages/analytics/package.json
COPY packages/auth/package.json packages/auth/package.json
COPY packages/design-system/package.json packages/design-system/package.json
COPY packages/feature-flags/package.json packages/feature-flags/package.json
COPY packages/next-config/package.json packages/next-config/package.json
COPY packages/notifications/package.json packages/notifications/package.json
COPY packages/observability/package.json packages/observability/package.json
COPY packages/security/package.json packages/security/package.json
COPY packages/seo/package.json packages/seo/package.json
COPY packages/testing/package.json packages/testing/package.json
COPY packages/typescript-config/package.json packages/typescript-config/package.json
RUN SKIP_ENV_VALIDATION=1 pnpm install --frozen-lockfile --filter app...

FROM deps AS build
COPY . .
ARG NEXT_PUBLIC_TEXAU_EDITION=oss
# Placeholders, replaced at container start by docker-entrypoint.sh.
ARG NEXT_PUBLIC_APP_URL=http://texau-app-url.invalid
ARG NEXT_PUBLIC_API_URL=http://texau-api-url.invalid/api/v1
ARG NEXT_PUBLIC_AG_GRID_LICENSE
ARG NEXT_PUBLIC_SENTRY_DSN
ARG NEXT_PUBLIC_POSTHOG_KEY
ARG NEXT_PUBLIC_POSTHOG_HOST
ARG NEXT_PUBLIC_GROWTHBOOK_API_HOST
ARG NEXT_PUBLIC_GROWTHBOOK_CLIENT_KEY
ARG NEXT_PUBLIC_KNOCK_API_KEY
ARG NEXT_PUBLIC_KNOCK_FEED_CHANNEL_ID
ARG NEXT_PUBLIC_ASSETS_URL
ARG NEXT_PUBLIC_LEGACY_ASSETS_URL
ARG NEXT_PUBLIC_SUPPORT_EMAIL
ARG NEXT_PUBLIC_WEBHOOK_URL
ARG NEXT_PUBLIC_STORAGE_URL=http://texau-storage-url.invalid
ARG NEXT_PUBLIC_DOCS_URL
ARG NEXT_PUBLIC_RICHAPI_URL
ARG NEXT_PUBLIC_BETTER_STACK_SOURCE_TOKEN
# All build args become ENV so next build inlines NEXT_PUBLIC_*.
# An omitted optional arg is "". t3-env does not treat "" as unset, so the
# build step drops empty optionals before `next build`.
ENV NEXT_PUBLIC_TEXAU_EDITION=$NEXT_PUBLIC_TEXAU_EDITION \
    NEXT_PUBLIC_APP_URL=$NEXT_PUBLIC_APP_URL \
    NEXT_PUBLIC_API_URL=$NEXT_PUBLIC_API_URL \
    NEXT_PUBLIC_AG_GRID_LICENSE=$NEXT_PUBLIC_AG_GRID_LICENSE \
    NEXT_PUBLIC_SENTRY_DSN=$NEXT_PUBLIC_SENTRY_DSN \
    NEXT_PUBLIC_POSTHOG_KEY=$NEXT_PUBLIC_POSTHOG_KEY \
    NEXT_PUBLIC_POSTHOG_HOST=$NEXT_PUBLIC_POSTHOG_HOST \
    NEXT_PUBLIC_GROWTHBOOK_API_HOST=$NEXT_PUBLIC_GROWTHBOOK_API_HOST \
    NEXT_PUBLIC_GROWTHBOOK_CLIENT_KEY=$NEXT_PUBLIC_GROWTHBOOK_CLIENT_KEY \
    NEXT_PUBLIC_KNOCK_API_KEY=$NEXT_PUBLIC_KNOCK_API_KEY \
    NEXT_PUBLIC_KNOCK_FEED_CHANNEL_ID=$NEXT_PUBLIC_KNOCK_FEED_CHANNEL_ID \
    NEXT_PUBLIC_ASSETS_URL=$NEXT_PUBLIC_ASSETS_URL \
    NEXT_PUBLIC_LEGACY_ASSETS_URL=$NEXT_PUBLIC_LEGACY_ASSETS_URL \
    NEXT_PUBLIC_SUPPORT_EMAIL=$NEXT_PUBLIC_SUPPORT_EMAIL \
    NEXT_PUBLIC_WEBHOOK_URL=$NEXT_PUBLIC_WEBHOOK_URL \
    NEXT_PUBLIC_STORAGE_URL=$NEXT_PUBLIC_STORAGE_URL \
    NEXT_PUBLIC_DOCS_URL=$NEXT_PUBLIC_DOCS_URL \
    NEXT_PUBLIC_RICHAPI_URL=$NEXT_PUBLIC_RICHAPI_URL \
    NEXT_PUBLIC_BETTER_STACK_SOURCE_TOKEN=$NEXT_PUBLIC_BETTER_STACK_SOURCE_TOKEN \
    NEXT_OUTPUT=standalone \
    NEXT_TELEMETRY_DISABLED=1
RUN --mount=type=secret,id=frontend_env,target=/app/apps/app/.env.production.local set -eu; \
    for name in \
      NEXT_PUBLIC_AG_GRID_LICENSE \
      NEXT_PUBLIC_SENTRY_DSN \
      NEXT_PUBLIC_POSTHOG_KEY \
      NEXT_PUBLIC_POSTHOG_HOST \
      NEXT_PUBLIC_GROWTHBOOK_API_HOST \
      NEXT_PUBLIC_GROWTHBOOK_CLIENT_KEY \
      NEXT_PUBLIC_KNOCK_API_KEY \
      NEXT_PUBLIC_KNOCK_FEED_CHANNEL_ID \
      NEXT_PUBLIC_ASSETS_URL \
      NEXT_PUBLIC_LEGACY_ASSETS_URL \
      NEXT_PUBLIC_SUPPORT_EMAIL \
      NEXT_PUBLIC_WEBHOOK_URL \
      NEXT_PUBLIC_STORAGE_URL \
      NEXT_PUBLIC_DOCS_URL \
      NEXT_PUBLIC_RICHAPI_URL \
      NEXT_PUBLIC_BETTER_STACK_SOURCE_TOKEN; do \
      value="$(printenv "$name" || true)"; \
      if [ -z "$value" ]; then unset "$name"; fi; \
    done; \
    if [ -z "$NEXT_PUBLIC_APP_URL" ] || [ -z "$NEXT_PUBLIC_API_URL" ]; then \
      echo "NEXT_PUBLIC_APP_URL and NEXT_PUBLIC_API_URL are required build args" >&2; \
      exit 1; \
    fi; \
    pnpm --filter app exec next build

FROM node:22-alpine AS runner
ARG VERSION=dev
LABEL org.opencontainers.image.version=$VERSION
WORKDIR /app
RUN addgroup --system --gid 1001 nodejs \
 && adduser --system --uid 1001 nextjs
COPY --from=build --chown=nextjs:nodejs /app/apps/app/.next/standalone ./
COPY --from=build --chown=nextjs:nodejs /app/apps/app/.next/static ./apps/app/.next/static
COPY --from=build --chown=nextjs:nodejs /app/apps/app/public ./apps/app/public
COPY --chown=nextjs:nodejs apps/app/docker-entrypoint.sh /usr/local/bin/texau-entrypoint
ENV NODE_ENV=production \
    PORT=3000 \
    HOSTNAME=0.0.0.0
# Runtime only. Backend URL as seen from this container, e.g. http://backend:8080/api/v1
# TEXAU_API_INTERNAL_URL
# Runtime only. Public URLs for an image built with placeholders (see top):
# TEXAU_APP_URL, TEXAU_API_URL, TEXAU_STORAGE_URL
USER nextjs
EXPOSE 3000
ENTRYPOINT ["/usr/local/bin/texau-entrypoint"]
CMD ["node", "apps/app/server.js"]

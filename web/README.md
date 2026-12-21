# TexAu v3 frontend

This is the TexAu web app, in `web/` of the TexAu monorepo. The app is `apps/app`. Shared packages live under `packages/`.

To run the whole product (web app, backend, workflow, infra), use the repo root: `make up` (all in Docker) or `make dev` (hot reload). See the root [README](../README.md). The rest of this file covers the web app on its own.

Set `NEXT_PUBLIC_TEXAU_EDITION=oss` before building the self-hosted frontend.

## Self-hosting the frontend

Sign-in is email and password on your backend. Billing is off. The workbook grid is AG Grid Community unless you set a licence. Paste, copy, and Run rows menus are limited on that grid. The v3 UI is on without the `tx-v3` cookie.

### Prerequisites

- Node.js 20.9 or newer
- pnpm 10.11

You also need a running backend. It is in this repo under `services/`; `make dev` from the repo root starts it with the web app. The example expects it at `http://localhost:8080/api/v1`.

### Local dev

From the repo root:

```bash
pnpm install
cp apps/app/.env.example apps/app/.env.local
pnpm --filter app dev
```

The dev server listens on port 3001.

### Environment variables

`apps/app/.env.example` is the template. In dev, Next reads `apps/app/.env.local`. In the Docker image, every `NEXT_PUBLIC_*` value is baked in at build time. `TEXAU_API_INTERNAL_URL` is read when the server starts.

| Variable | Required? | What it does |
| --- | --- | --- |
| `NEXT_PUBLIC_TEXAU_EDITION` | Yes, set to `oss` | Use the self-hosted build. |
| `NEXT_PUBLIC_APP_URL` | Yes | Public URL of this app. Local dev is `http://localhost:3001`. Baked in at build time. A proxy in front of Next must pass the original Host (`proxy_set_header Host $host`), or login returns 403. A runtime env does not change the baked value. |
| `NEXT_PUBLIC_API_URL` | Yes | Backend base URL for the browser. It must end in `/api/v1`. App calls are relative to it. |
| `TEXAU_API_INTERNAL_URL` | No | Backend URL as seen by the Next server. Set it when that host differs from `NEXT_PUBLIC_API_URL`, for example `http://backend:8080/api/v1` on a Docker network. Leave it unset for local dev. An empty string fails the URL check, so the example comments the line out. |
| `NEXT_PUBLIC_AG_GRID_LICENSE` | No | AG Grid Enterprise licence. Unset uses the Community grid. |
| `NEXT_PUBLIC_SENTRY_DSN` | No | Sentry DSN. Unset leaves Sentry off. |
| `NEXT_PUBLIC_POSTHOG_KEY` | No | PostHog project key. Unset leaves PostHog off. |
| `NEXT_PUBLIC_POSTHOG_HOST` | No | PostHog UI host, used with the key. |
| `NEXT_PUBLIC_GROWTHBOOK_API_HOST` | No | GrowthBook API host. Flags stay off unless this and the client key are both set. |
| `NEXT_PUBLIC_GROWTHBOOK_CLIENT_KEY` | No | GrowthBook client key. |
| `NEXT_PUBLIC_KNOCK_API_KEY` | No | Knock public API key. Notifications stay off unless this and the feed channel id are both set. |
| `NEXT_PUBLIC_KNOCK_FEED_CHANNEL_ID` | No | Knock feed channel id. |
| `NEXT_PUBLIC_ASSETS_URL` | No | Base URL for logos and template images. Unset uses a same-origin `/assets/` path. It does not load a TexAu host. |
| `NEXT_PUBLIC_LEGACY_ASSETS_URL` | No | Base URL for older asset paths. Unset uses a same-origin `/assets/` path. It does not load a TexAu host. Set it when those files live on another host; the image policy allows that host only when this is set. |
| `NEXT_PUBLIC_STORAGE_URL` | No | Extra image and connect origin. Unset adds no host. A Docker build can set it as a build arg. |
| `NEXT_PUBLIC_DOCS_URL` | No | Documentation link in the help menu. Unset hides that item. |
| `NEXT_PUBLIC_RICHAPI_URL` | No | RichAPI origin shown where the app links out. Unset uses the in-app path. |
| `NEXT_PUBLIC_SUPPORT_EMAIL` | No | Contact address shown in the app. Unset shows none. |
| `NEXT_PUBLIC_TERMS_URL` | No | Terms of service link shown at sign-up. Unset shows the text without a link. |
| `NEXT_PUBLIC_PRIVACY_URL` | No | Privacy policy link shown at sign-up. Unset shows the text without a link. |
| `NEXT_PUBLIC_WEBHOOK_URL` | No | Webhook base URL. Unset uses the API origin plus `/webhooks`. |
| `TEXAU_TRUSTED_PROXY` | No | Set to `1` only when a reverse proxy in front of Next overwrites `X-Forwarded-For` from the connection address. Unset, auth routes forward the socket peer address and ignore a client-supplied `X-Forwarded-For`, so a client cannot pick the login rate-limit bucket. If Docker NAT makes every peer the bridge gateway, put a proxy in front and set this to `1`. Runtime only, not a build arg. |
| `TEXAU_HTTP_TEST` | No | Set to `0` to turn off `/api/http-test` in this edition. Unset leaves the route on. Runtime only. |

### Optional services

Each service is off until its vars are set.

| Service | Turns on when | Default |
| --- | --- | --- |
| Sentry | `NEXT_PUBLIC_SENTRY_DSN` is set, and `NEXT_PUBLIC_SENTRY_ENABLED` is not `false`. Unset counts as on, so the DSN is the switch. | Off |
| PostHog | `NEXT_PUBLIC_POSTHOG_KEY` is set | Off |
| GrowthBook | `NEXT_PUBLIC_GROWTHBOOK_API_HOST` and `NEXT_PUBLIC_GROWTHBOOK_CLIENT_KEY` are both set | Off |
| Knock | `NEXT_PUBLIC_KNOCK_API_KEY` and `NEXT_PUBLIC_KNOCK_FEED_CHANNEL_ID` are both set | Off |
| Arcjet | `ARCJET_KEY` is set | Off |
| BetterStack | `BETTERSTACK_API_KEY` or `NEXT_PUBLIC_BETTER_STACK_SOURCE_TOKEN` is set | Off |
| AG Grid Enterprise | `NEXT_PUBLIC_AG_GRID_LICENSE` is set | Off |

### Docker

`make up` at the repo root builds this image for you (see `docker-compose.yml`). To build it by hand, run this from `web/`:

```bash
docker build -f apps/app/Dockerfile -t texau-frontend .
```

One image serves any domain. It is built with placeholder URLs, and `apps/app/docker-entrypoint.sh` writes in the real ones when the container starts:

| Runtime variable | Becomes | Example |
| --- | --- | --- |
| `TEXAU_APP_URL` | `NEXT_PUBLIC_APP_URL` | `https://app.example.com` |
| `TEXAU_API_URL` | `NEXT_PUBLIC_API_URL` (adds `/api/v1`) | `https://api.example.com` |
| `TEXAU_STORAGE_URL` | `NEXT_PUBLIC_STORAGE_URL` (optional; defaults to the API URL) | `https://files.example.com` |

Each is an origin with no path. To bake fixed URLs in instead, pass `NEXT_PUBLIC_APP_URL` and `NEXT_PUBLIC_API_URL` as build args; the entrypoint then changes nothing. The other `NEXT_PUBLIC_*` values are still inlined at build time. Set `TEXAU_API_INTERNAL_URL` when the container starts. The container listens on port 3000.

### Server setup screen

After sign-in, open `/settings/setup`. The page lists which services are on. It shows on or off only, never a secret value.

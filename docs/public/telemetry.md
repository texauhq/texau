# Telemetry and audit log

A self-hosted install sends nothing to TexAu. There is no usage ping. You can [enable daily release checks](#update-check) against GitHub. With the default `make up` configuration, PostHog, Sentry and GrowthBook stay off.

Turn a service on only by setting its variables. Each one then receives data from your install, on your account with that vendor.

Backend variables below are read in `services/backend/clients/config.go`. The root `.env.example` does not list them. The web variables are in `web/apps/app/.env.example`.

## PostHog

The browser starts PostHog only when `NEXT_PUBLIC_POSTHOG_KEY` is set (it must start with `phc_`).

| Variable | Role |
|---|---|
| `NEXT_PUBLIC_POSTHOG_KEY` | Project key. Unset means the browser client does not start. |
| `NEXT_PUBLIC_POSTHOG_HOST` | UI host. If unset, rewrites use `https://us.i.posthog.com`. |

Session replay is on in code (`disable_session_recording: false`). There is no env var for it. `maskAllInputs` is true. `maskInputOptions` sets `password` and `email` to true and `text` to false. `recordHeaders` and `recordBody` are false. `person_profiles` is `identified_only`.

**PostHog identifies the signed-in user by email, first name, last name, phone number, avatar and account creation time**, plus the user id. It also sends `$pageview` with the current URL, including the query string.

The browser posts to this app at `/ingest`. In the open-source edition those paths are rewritten to PostHog only when the key is set:

- `/ingest/static/:path*` to the assets host (`*.i.posthog.com` rewritten to `*-assets.i.posthog.com`)
- `/ingest/:path*` and `/ingest/decide` to `NEXT_PUBLIC_POSTHOG_HOST`, or `https://us.i.posthog.com`

The backend uses a no-op client unless all of these are true: `POSTHOG_DISABLED` is false, `POSTHOG_API_KEY` is set, and `APP_ENV` is `production` (or empty). `POSTHOG_HOST` defaults to `https://app.posthog.com`. If that value is still empty, the constructor uses `https://eu.i.posthog.com`. The client is `posthog-go` with `Endpoint` set to that host. Compose sets `POSTHOG_DISABLED` to `"true"`, so `make up` does not send backend events.

## Sentry

Sentry starts only when `NEXT_PUBLIC_SENTRY_DSN` is a URL and `NEXT_PUBLIC_SENTRY_ENABLED` is the string `true`. The enabled flag defaults to `true`, so a DSN alone turns it on. Set `NEXT_PUBLIC_SENTRY_ENABLED=false` to keep a DSN from sending events.

| Variable | Default | Role |
|---|---|---|
| `NEXT_PUBLIC_SENTRY_DSN` | unset | DSN. Required. |
| `NEXT_PUBLIC_SENTRY_ENABLED` | `true` | Must be `true` as well as a DSN. |
| `NEXT_PUBLIC_SENTRY_ENVIRONMENT` | `development` | Environment name on events. |
| `NEXT_PUBLIC_SENTRY_RELEASE` | unset | Release name. |
| `NEXT_PUBLIC_SENTRY_TRACES_SAMPLE_RATE` | `0.1` | Tracing sample rate. |
| `NEXT_PUBLIC_SENTRY_REPLAYS_SESSION_SAMPLE_RATE` | `0.1` | Session replay sample rate. |
| `NEXT_PUBLIC_SENTRY_REPLAYS_ON_ERROR_SAMPLE_RATE` | `1.0` | Replay sample rate after an error. |
| `NEXT_PUBLIC_SENTRY_DEBUG` | `false` | SDK debug logging. |

`SENTRY_ORG`, `SENTRY_PROJECT` and `SENTRY_AUTH_TOKEN` are build-time source-map settings. The browser tunnel path configured in code is `/monitoring`. The SDK sends to the host in the DSN.

When Sentry is on, the signed-in user is sent with id, email, username, name and avatar. Replay masks all inputs. The backend has no Sentry variables.

## GrowthBook

The browser loads features only when both `NEXT_PUBLIC_GROWTHBOOK_API_HOST` and `NEXT_PUBLIC_GROWTHBOOK_CLIENT_KEY` are set. It calls `loadFeatures()` on that host. Attributes set on the client are user id, email, `workspaceId` and `organizationId`.

| Variable | Default | Role |
|---|---|---|
| `GROWTHBOOK_CLIENT_KEY` | empty | Backend SDK key. Empty means a no-op client. |
| `GROWTHBOOK_API_HOST` | `https://cdn.growthbook.io` | Backend API host. |
| `GROWTHBOOK_ENV` | `dev` | Environment name stored with feature settings. |
| `GROWTHBOOK_WEBHOOK_SECRET` | empty | Signing secret for `POST /api/v1/feature-flag/webhook` (`X-GrowthBook-Signature`, hex HMAC-SHA256 of the body). Self-host does not need it: with it empty the route answers 503 and nothing else is affected. |

On startup the backend calls `CallFeatureApi` against `GROWTHBOOK_API_HOST` when the key is set and Redis has no cached features. `services/workflow/.env.example` lists the same three names.

## Update check

Release builds set `UPDATE_CHECK_REPO` to the public GitHub release repository in `.env.example`. A new `make up` install copies that value into `.env`. If you already have an `.env`, check the value and restart the backend after changes. Set it empty to skip the check. When configured, the backend asks GitHub for releases 60 seconds after startup and then every 24 hours.

The request is a plain `GET https://api.github.com/repos/{repo}/releases?per_page=30`, where `{repo}` is `UPDATE_CHECK_REPO`. It carries the header `User-Agent: texau-update-check` and nothing else that identifies the install: no credentials, no cookies, no instance id, no version, no workspace or user data. GitHub sees your server's IP address, as it does for any request. It does not go to TexAu.

The backend keeps the answer in Redis (`backend:update:status`, 7 days). A GitHub failure or rate limit (403, 429) is logged as a warning, keeps the last answer, and is retried at the next run. The result is served only to platform admins at `GET /api/v1/admin/update-status`.

To turn it off, set `UPDATE_CHECK_ENABLED=false` in `.env` and restart the backend. The check is also never started in the hosted edition.

| Variable | Default | Role |
|---|---|---|
| `UPDATE_CHECK_ENABLED` | `true` | `false` stops the check and the cron. |
| `UPDATE_CHECK_REPO` | See `.env.example` | `owner/name` of the repository whose releases are read. |

## Other browser calls

`NEXT_PUBLIC_TEXAU_EDITION=oss` does not render Vercel Analytics or Google Analytics. Google Analytics (`NEXT_PUBLIC_GA_MEASUREMENT_ID`, via `GoogleAnalytics`) is rendered only when the edition is not `oss`. DNS prefetch to `api.texau.com` and `www.googletagmanager.com` is rendered only for the hosted edition.

## Audit log

Auth and admin actions write an `AuditLog` row. Each writer sets `sourceIp` from the request client IP, or `recordAudit` fills it from that IP when the field is empty. That address is the client IP the backend sees, and it is reliable only when `TRUSTED_PROXIES` lists the reverse proxies in front of the backend; an empty list lets any client set `X-Forwarded-For` in hosted mode, and local mode ignores that header. A failed audit write is logged and does not fail the request. `recordAudit` logs at Warn. User-deletion audit failures are logged and ignored.

`GET /api/v1/workspaces/:workspaceId/audit-logs` requires a signed-in workspace viewer. The handler always filters `workspaceId` to the id in the path. **A row with a null workspace id is stored and does not appear in this list.** That includes every event below that has no workspace.

`GET /api/v1/admin/audit-logs` is the reader for those rows. It is in the platform-admin route group and returns every audit row, with or without a workspace, newest first, in the same item shape and pagination envelope as the workspace endpoint. Query: `page`, `limit` (default 50, at most 200), and the optional filters `action` (the `eventType`), `userId` (the affected or the acting user), `workspaceId`, and `from` and `to` (RFC 3339, inclusive).

Events with no workspace id:

| `eventType` | When |
|---|---|
| `user_signup` | Local signup succeeds. |
| `user_login` | Local login succeeds. |
| `user_login_failed` | Wrong or unknown credentials. No user id. The email is in `details`. Status `failed`. |
| `user_logout` | Local logout. |
| `password_reset_requested` | Forgot-password finds an account. |
| `password_reset_completed` | A reset link is redeemed. |
| `email_verified` | A verify link is redeemed. |
| `password_changed` | `POST /api/v1/auth/change-password` succeeds. |
| `admin_password_reset` | An admin sets a password (`details.method` `password_set`) or sends a reset link (`reset_email_sent`). Source `admin_action`. |
| `admin_email_changed` | An admin changes a user's email. Source `admin_action`. |
| `user_deletion` | Source `clerk_webhook` or `admin_action`. |

Events that set a workspace id, so they show in that workspace's list:

| `eventType` | When |
|---|---|
| `integration_connected` | An integration or credential is connected. |
| `integration_updated` | An integration or credential is replaced or reconnected. |
| `integration_deleted` | An integration or credential is disconnected. |
| `workspace_updated` | A workspace is updated. |
| `workspace_invite_link_regenerated` | An admin regenerates a pending invite's link (`POST /api/v1/workspaces/:workspaceId/invites/:inviteId/link`). The new token is not stored in the row. |
| `workspace_updated` | A table is created. The row's message and `details` (`tableID`, `tableName`, `workspaceID`) describe the table. The constant `table_created` exists and has no writer. |

Query `eventType` to filter. Page size defaults to 20 and is capped at 100.

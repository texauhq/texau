# Self-hosting

`EDITION=oss` runs this repo without Clerk, Stripe or an AWS account. You need Postgres 17 (with pgvector), Redis, RabbitMQ, object storage, an OpenRouter key for AI columns, and a RichAPI key per workspace. `docker-compose.yml` starts those services, and builds and starts the web app from `web/`.

Hosted behaviour is unchanged when `EDITION` is unset. Compose sets `EDITION` to `oss` unless you override it.

## Quick start

From the repo root:

```sh
make up
```

That runs `sh scripts/init-env.sh`, then builds the images only when the code changed, then starts the stack. Only Docker is needed. Use `make rebuild` to force a rebuild. The build needs about 6 GB of memory in Docker. Set `TEXAU_SKIP_MEMORY_CHECK=1` to skip that gate. For a step-by-step first run, see [Getting started](getting-started.md).

`init-env.sh` copies `.env.example` to `.env` only if `.env` is absent. It will not overwrite an existing file. It fills empty `JWT_SECRET` (32 bytes, 64 hex characters), `ENCRYPTION_KEY`, `POSTGRES_PASSWORD`, `REDIS_PASSWORD`, `RABBITMQ_PASSWORD` and `S3_SECRET_ACCESS_KEY` (16 bytes, 32 hex characters each). It also fills `WEBHOOK_HMAC_SECRET` and `GRPC_SHARED_SECRET` (32 bytes, 64 hex characters each). It uses `openssl rand` when `openssl` is installed, and `/dev/urandom` when it is not. Set `OPENROUTER_API_KEY` yourself. Optional AI column keys: `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `GEMINI_API_KEY`, `PERPLEXITY_API_KEY`. With `CREDENTIAL_STORE=db` (the oss default), the backend copies the non-empty values of those five keys into the credential store at boot, under the system workspace. Compose sets `SYSTEM_ORGANIZATION_ID` and `SYSTEM_WORKSPACE_ID` to the ids in `db/seeds/0001_system_organization.sql`. Do not change them.

Compose builds and starts Postgres, Redis, RabbitMQ, MinIO, the one-shot `migrate` service, the backend, the workflow and the web app. Open `FRONTEND_URL` (default `http://localhost:3000`). The API is `BACKEND_URL` (default `http://localhost:8080`). The app ports (3000, 8080, 9000) bind to 127.0.0.1 by default; put a same-host TLS reverse proxy in front, or set `BIND_ADDR=0.0.0.0` in `.env` to publish them.

CORS allows `FRONTEND_URL`.

### Web app URLs

The web app image is built once, with placeholder URLs. When the container starts, its entrypoint (`web/apps/app/docker-entrypoint.sh`) writes in the real ones from `.env`:
- `FRONTEND_URL` becomes `NEXT_PUBLIC_APP_URL`.
- `BACKEND_URL` + `/api/v1` becomes `NEXT_PUBLIC_API_URL`.
- `S3_PUBLIC_ENDPOINT` becomes `NEXT_PUBLIC_STORAGE_URL`.

After you change any of them in `.env`, run `make up`. It recreates the web app container with the new URLs; no rebuild is needed. Each must be an origin (scheme, host, optional port) with no path. `FRONTEND_URL` must be the exact origin in the browser bar: sign-in compares the request host with it.

`SUPPORT_EMAIL` and `DOCS_URL` are still built into the image; `make up` rebuilds it when they change.

The first `make up` in a terminal asks for these URLs. It suggests `api.` and `files.` names next to the web app's name.

On a server, put a reverse proxy with TLS in front of the web app and the backend, on two host names (for example `app.example.com` and `api.example.com`). Use host names rather than paths, because the web app has its own `/api/*` routes. Then:
- set `FRONTEND_URL`, `BACKEND_URL` and `S3_PUBLIC_ENDPOINT` to the public URLs;
- add the proxy's address to `TRUSTED_PROXIES`;
- set `TEXAU_TRUSTED_PROXY=1` when the proxy overwrites `X-Forwarded-For`.

[infra/terraform/single-ec2](../../infra/terraform/single-ec2/README.md) does all of this on one AWS instance with Caddy.

The web app server reaches the backend over the compose network (`TEXAU_API_INTERNAL_URL=http://backend:8080/api/v1`), so server-side sign-in does not go through the public URL.

`TRUSTED_PROXIES` in compose is the frontend container (`172.30.20.10` on the compose subnet `172.30.20.0/24`), not the whole bridge. A client that hits the published backend port cannot spoof `X-Forwarded-For`. If you put your own reverse proxy in front, set `TRUSTED_PROXIES` to that proxy. With `AUTH_PROVIDER=local` and `TRUSTED_PROXIES` unset, the backend trusts no proxies. Failed logins are capped per email and client IP (5 per 15 minutes). A success clears that bucket. The per-IP limiter is the guard against locking someone else's account.

`GET /api/v1/config` is public. It reports `edition`, `auth.provider`, `billingEnabled`, `copilotEnabled`, `richApiRequired`, `emailEnabled`, `allowSignup`, the integration flags, and `services` (`storage`, `email`, `analytics`, `featureFlags`, `tracing`). `allowSignup` is true when a new visitor may create an account: `ALLOW_SIGNUP` is true, or no user exists yet. A valid invite token still works when `allowSignup` is false. `tracing` is always false. No exporter is wired. The open-source edition does not include Copilot: `copilotEnabled` is false, and there is no Copilot UI.

## Sign-in

Oss default is `AUTH_PROVIDER=local`. Routes: `POST /api/v1/auth/signup`, `POST /api/v1/auth/login`, `POST /api/v1/auth/logout`, `POST /api/v1/auth/forgot`, `POST /api/v1/auth/reset`, `POST /api/v1/auth/change-password`, `POST /api/v1/auth/verify`, `POST /api/v1/auth/verify/resend`. Passwords are bcrypt, minimum 8 characters. `JWT_SECRET` must be at least 32 characters in local mode. `init-env.sh` generates 64 hex characters.

The first user is admin. Later signups are role `user`. `ALLOW_SIGNUP` defaults to true. Set `ALLOW_SIGNUP=false` after you have invited the team. That setting still lets the first user sign up when no user exists yet, and it still lets a signup that presents a valid invite token for that email (`inviteToken` on `POST /auth/signup`).

A new local user does not join an existing organisation or workspace by email domain. An invite is accepted only with the random token in the invite link (`inviteId` on `FRONTEND_URL/invite?...`). That token is returned once in the create-invite response (`inviteLink`) so an admin can copy it when email is off, and it is the `inviteId` in the email when email is on. It is not the invite row id. Listing invites, audit logs and notifications do not contain it. Signing up as the invitee's address does not accept the invite. Share the copied link, or configure email and let the server send it. A reminder email, when email is on, replaces the previous link. When email is off, reminders are not sent and the copied link stays valid until the invite expires.

With email off, addresses are not verified. Configuring email turns verification on (`EmailConfigured` in `services/backend/middleware/auth.go`): an unverified user gets HTTP 403 `EMAIL_NOT_VERIFIED` on every route except `GET /api/v1/users/me`, `POST /api/v1/auth/verify/resend`, and `POST /api/v1/auth/logout`. The verify link is `FRONTEND_URL/verify-email?token=...` and expires in 24 hours. `POST /api/v1/auth/verify` with `{"token"}` marks the address verified. Signup sends the link when email is on.

Clerk routes are not registered in local mode, and `CLERK_ISSUER` is not required. Those variables matter only when `AUTH_PROVIDER=clerk`.

A signed-in user changes their own password with `POST /api/v1/auth/change-password` and `{"currentPassword","newPassword"}`. The answer is `{"ok": true}`. A wrong current password is HTTP 401 `INVALID_CREDENTIALS`. A new password shorter than 8 characters is HTTP 400 `VALIDATION_FAILED`. This route is not registered when `AUTH_PROVIDER=clerk`. Changing your password signs out your other sessions and deletes any reset or verify link that was issued before.

Password reset by email needs email configured. `POST /api/v1/auth/forgot` with `{"email"}` answers `{"ok": true}` whether or not that account exists, and emails `FRONTEND_URL/reset-password?token=...` when it does. The link works once and expires in 30 minutes. `POST /api/v1/auth/reset` with `{"token","password"}` sets the password (at least 8 characters) and signs out that user's other sessions. With email off, both routes answer HTTP 501 and the message "Email is not set up on this server".

An admin resets a password with `POST /api/v1/admin/users/:userId/reset-password` (admin session). Body `{"password":"..."}` sets that password and signs out the user's other sessions. The response is `{"userId","method":"password_set"}`. An empty body emails a reset link instead (`"method":"reset_email_sent"`), which needs email configured. The password is not returned.

Every request is checked against Redis for a revoked token or ended sessions. If Redis cannot be read, the request is refused (HTTP 503) instead of accepted, and a password change or reset that cannot end the old sessions fails. A reset or verify link only works for the email address it was issued for, and only the newest link of each kind works.

Two people signing up at the same instant on an empty server cannot both become admin: the second gets HTTP 409 and can retry.

The workflow service calls the backend over gRPC (port 5050). Compose binds that port to the private network address, so `GRPC_SHARED_SECRET` (32 or more characters, filled in by `init-env.sh`) is required and the workflow service sends it on every call. The backend refuses to start without it when the bind address is not loopback.

## Keys

Templates need some of the keys below. Add them in `.env` or in the app. The [templates list](templates.md) shows which keys each template needs.

| Key | What it unlocks | Where to set it | Templates |
|---|---|---|---|
| RichAPI | Person, company, email and web data actions | In the app, under Integrations, per workspace | 49 |
| OpenRouter | All AI columns in the shipped templates | `OPENROUTER_API_KEY` in `.env`, or your own key in the app | 46 |
| AI-Ark | Lead and account search | In the app, under Integrations, per workspace | 11 |
| Composio | Salesforce and Google Docs actions | `COMPOSIO_API_KEY` and the auth config ids in `.env` | 6 |
| Slack, HubSpot, Google Sheets | Their own actions | OAuth app in `.env`, then connect in the app. See [CRM and OAuth setup](self-hosting-crm-oauth.md) | see list |
| Other vendors (lemlist, Instantly, Smartlead, HeyReach, Gong, Intercom, Pipedrive) | Their own actions | In the app, under Integrations | see list |

Every AI node in the shipped templates uses an OpenRouter model. The direct OpenAI, Anthropic and Gemini models are inactive. You can still set their keys.

## RichAPI

Each workspace connects its own RichAPI key in Integrations (package key `richapi`). Platform provider keys are off in the oss default (`PLATFORM_PROVIDERS_ENABLED=false`), so a RichAPI-package action needs that workspace key.

Sign up at app.richapi.ai. A new account gets 100 free credits to test. After that, buy at least $50 of credits at $0.01 per credit. Then paste the key in the app under Integrations.

A run with no verified key returns HTTP 409. The body code is RICHAPI_NOT_CONNECTED. The user-facing text is "Connect your RichAPI key in Integrations to run enrichments." A failed cell carries the same code.

## Switches

The public backend and worker require `EDITION=oss` and `BILLING_ENABLED=false`. Both reject hosted mode and billing at startup.

| Setting | Default | What it controls |
|---|---|---|
| `AUTH_PROVIDER` | `local` | The backend handles signup, login and password resets. |
| `CREDENTIAL_STORE` | `db` | The backend encrypts credentials in PostgreSQL with `ENCRYPTION_KEY`. |
| `PLATFORM_PROVIDERS_ENABLED` | `false` | RichAPI actions require a verified workspace key. |
| `INTERNAL_SERVICES_ENABLED` | `false` | Hosted provider sync stays off. |

`self_host_plan` is seed `db/seeds/0008_self_host_plan.sql`. The entitlement is 100000 live tables, 100000 draft tables, 1000000 rows per table, unlimited members (`totalMembers` null), and the seeded feature flags on. It is not a Stripe plan.

The open-source edition does not include Copilot. Leave `COPILOT_ENABLED` unset. The hosted default of that switch is not part of this edition, and there is no Copilot UI to turn on.

## Agent access

Personal access tokens let a script or an AI agent call part of the API as one of your users, in one workspace. See [Personal access tokens](api/API_REFERENCE.md#personal-access-tokens). They are off by default.

| Setting | Default | What it does |
|---|---|---|
| `AGENT_ACCESS_ENABLED` | `false` | `true` turns on the `/api/v1/agent-tokens` routes and lets tokens call the allowed routes. With `false`, the routes return 404 and every token is refused. |
| `AGENT_PERSONAL_TOKENS_ALLOW_HTTP` | `false` | `true` accepts tokens over plain HTTP from any machine. |
| `AGENT_TABLE_LOCK_MAX_HOLDERS` | a quarter of `DB_MAX_OPEN_CONNS` (at least 1) | How many table locks token requests may hold (or be trying to take) at once in one backend process. Each held lock keeps one database connection, and the work under it uses others. A request waiting for a busy table does not count. When all are in use, up to four requests per lock wait for a free one; past that, or after 15 seconds, a request gets 503 `agent_busy`. At most 8 token requests per table wait in one process; past that a request on that table gets 503 `agent_table_busy` at once, and other tables are not affected. |
| `AGENT_MAX_INFLIGHT_WRITES_PER_TOKEN` | `4` | Token writes (column changes, cell writes, runs) one token may have in flight at once in one backend process. The next gets 429 with `Retry-After`. |
| `AGENT_MAX_INFLIGHT_WRITES_PER_USER` | `8` | The same, for one user across all their tokens. |

By default a token sent over plain HTTP works only from the machine the backend runs on (127.0.0.1 or ::1), and only when the request has no forwarding header (`X-Forwarded-For`, `X-Forwarded-Proto`, `X-Forwarded-Host`, `Forwarded`, `X-Real-IP`). From another machine, put TLS in front of the backend: either the backend sees the TLS connection, or a proxy listed in `TRUSTED_PROXIES` terminates TLS and sends `X-Forwarded-Proto: https`. The backend ignores `X-Forwarded-Proto` and `X-Forwarded-For` from any other address.

A reverse proxy (nginx, Caddy, Traefik) on the same host that forwards to `127.0.0.1` connects from loopback for every client. Because it adds forwarding headers, its requests are not treated as local; list it in `TRUSTED_PROXIES` (for example `127.0.0.1`) and have it send `X-Forwarded-Proto: https` when it terminates TLS.

With Docker Compose, a call to the published backend port from the host itself arrives from the Docker network gateway, not from 127.0.0.1, so it counts as another machine. Use TLS, or the setting below.

Warning: `AGENT_PERSONAL_TOKENS_ALLOW_HTTP=true` sends a token that is valid for up to 90 days (30 by default) in clear text across your network with every request. Anyone who can see that traffic can copy the token and use it, with its scopes, until it expires or someone revokes it. Turn it on only on a network you trust, and prefer TLS.

A token is bound to `BACKEND_URL` when it is created. If you change `BACKEND_URL`, existing tokens stop working and users must create new ones.

Token checks use Redis. When Redis is down, token calls get 503; signed-in users are not affected by this.

Token requests that change columns, write cells or start runs lock the table in Postgres until their work is done, even if the client disconnects, for at most `DB_QUERY_TIMEOUT_SEC` plus 5 seconds (see [Concurrent requests and runs](api/API_REFERENCE.md#concurrent-requests-and-runs)). A held lock keeps one database connection and one of the process's lock slots; a request waiting for a busy table holds neither between its attempts (each attempt takes them for a moment). `AGENT_TABLE_LOCK_MAX_HOLDERS` caps the connections token locks can keep, so signed-in users always have the rest of the pool.

### Deploying this branch with the feature off

With `AGENT_ACCESS_ENABLED` unset or `false`, token routes return 404, every token is refused, and runs started by people, schedules and webhooks are sent to the workflow service exactly as before. What changes for signed-in users:

- an auto-triggered run keeps the user id and client IP of the request that caused it (it was already detached from that request's cancellation);
- writes into another column's run settings (trigger columns) after a column change only touch columns of the same table;
- 429 and 503 errors that carry a retry time also send a `Retry-After` header.

With Clerk sign-in, a user banned in Clerk is suspended in TexAu, and lifting the ban restores the previous status. This needs migration `0037`. If the backend starts before `0037` is applied, Clerk webhooks still succeed and names still sync; the ban is not mirrored and a warning is logged until the migration runs. Migration `0036` only adds the token tables, which nothing reads while the feature is off.

Order: apply `0036` and `0037`, then deploy the backend and the workflow service together. `make upgrade` does this for self-hosted installs.

### Before you turn this on

- Hosted, or any backend behind a load balancer: set `TRUSTED_PROXIES` to the load balancer's addresses and check, with a real request, that a token sent over plain HTTP is refused and one sent over HTTPS works. Without it, the backend cannot tell HTTPS from HTTP behind the proxy.
- Self-hosted: put TLS in front of the backend, or call it only from the same machine without a proxy. Leave `AGENT_PERSONAL_TOKENS_ALLOW_HTTP` off unless the network is trusted.
- Apply the migrations (`0036`, `0037`) before starting the new backend.
- Deploy the workflow service together with the backend. An older workflow service ignores the list of columns a token's run may execute, so a token's run could reach a column added or changed while it was queued.
- Leave connection headroom. Each token request that holds a table lock keeps one database connection while its work uses others. `AGENT_TABLE_LOCK_MAX_HOLDERS` (default a quarter of `DB_MAX_OPEN_CONNS`) caps the connections locks keep per backend process; with several backend processes, check that their total stays below what Postgres (or your pooler) allows.
- Not enforced:
  - credits: a grant's `dailyCreditCeiling` is stored but not checked, so a token with `runs:execute` can spend the workspace's credits (about 20 run starts an hour, each up to a whole table);
  - invalid tokens are not rate-limited per IP;
  - signed-in users' requests are not serialized with token requests, so a person changing a column while a token changes the same table is not checked against the token's change (the run a token then starts is still limited to the columns its check approved).
- Risks that remain when the feature is on:
  - a stolen token works for up to 90 days within its scopes, until someone revokes it;
  - a token can change the inputs and formulas of columns people built that read from columns the token may edit, including connected-account action columns, whose stored account stays;
  - allowed enrichment actions send strings the token chose to their fixed providers, and the check for actions that take a destination is based on input names;
  - cell values can carry prompt injection to an agent that reads them;
  - one leaked token can use up its owner's request and run budget for all of the owner's tokens;
  - a token with `runs:execute` can cancel the workspace's runs;
  - a token cannot bulk-edit more than 20 auto-triggering rows an hour.

## Optional services

These are not switches. Unset means off, and boot does not require them.

| Service | Env | Compose |
|---|---|---|
| PostHog | `POSTHOG_API_KEY`. Also `POSTHOG_DISABLED` (true skips analytics even if a key is set). | Compose sets `POSTHOG_DISABLED` to `true` and does not pass `POSTHOG_API_KEY`. |
| GrowthBook | `GROWTHBOOK_CLIENT_KEY`, `GROWTHBOOK_WEBHOOK_SECRET` | Not passed by compose. The webhook route answers 503 until the secret is set; this is harmless. |
| OpenTelemetry | none | Export is hard-disabled in code. `services.tracing` stays false. |
| Qdrant | `QDRANT_URL`. An empty or unset value is not dialled. A non-empty value is kept. | Compose sets `QDRANT_URL` to empty, so it is not dialled. |
| Update check | `UPDATE_CHECK_ENABLED` (default `true`), `UPDATE_CHECK_REPO`. Release builds include the public repository in `.env.example`. An empty value disables daily checks. See [telemetry](telemetry.md#update-check). | Compose passes both through from `.env`. |
| Cell history | `CELL_HISTORY_RETENTION_DAYS` (default `90`, `0` keeps everything). The backend records who changed each cell (users, agents, incoming webhooks; not workflow runs) and deletes entries older than this once a day. | Compose passes it to the backend (default `90`); set it in `.env`. A negative or non-numeric value stops the backend at startup. |
| Email | `EMAIL_PROVIDER` | See below. |
| Object storage | `AWS_S3_BUCKET`, `S3_ENDPOINT`, `S3_PUBLIC_ENDPOINT`, `S3_FORCE_PATH_STYLE` | See below. |

`services.analytics` is true only when `POSTHOG_API_KEY` is set and `POSTHOG_DISABLED` is not true. `services.featureFlags` is true when `GROWTHBOOK_CLIENT_KEY` is set. `services.storage` is true when the bucket is set.

## Storage

Compose runs MinIO and points the backend at it:

- `S3_ENDPOINT` is `http://minio:9000` inside the compose network (hardcoded on the backend service, not read from `.env`).
- `S3_PUBLIC_ENDPOINT` is the browser-reachable URL written into download links. Default `http://localhost:9000`.
- `S3_FORCE_PATH_STYLE` is `true`. MinIO needs path-style addressing.
- `S3_BUCKET` (default `texau`) is passed as `AWS_S3_BUCKET`.
- `S3_ACCESS_KEY_ID` (default `texau`) and `S3_SECRET_ACCESS_KEY` are the MinIO root credentials. `S3_SECRET_ACCESS_KEY` must be at least 8 characters. `init-env.sh` generates one.
- `S3_REGION` defaults to `us-east-1` and is passed as `AWS_REGION`.

Any S3-compatible store works. Set `S3_ENDPOINT`, `S3_PUBLIC_ENDPOINT` and `S3_FORCE_PATH_STYLE` on the backend process, plus the key and bucket variables above. An empty `S3_ENDPOINT` means AWS. Compose does not leave `S3_ENDPOINT` empty and does not read it from `.env`, so another store means editing the backend service environment (or replacing the MinIO services). The MinIO console is on `MINIO_CONSOLE_PORT` (default 9001). The API port is `MINIO_PORT` (default 9000).

## Email

`EMAIL_PROVIDER=smtp|none|resend|customerio|bird`.

Oss with `EMAIL_PROVIDER` unset resolves to `none`. Compose sets `EMAIL_PROVIDER` to `none` unless `.env` sets it. `none` drops outbound mail. Hosted, with the variable unset, stays `customerio`. This compose file is the oss stack.

| Value | What to set | Forwarded by compose |
|---|---|---|
| `none` | nothing | yes (`EMAIL_PROVIDER`) |
| `smtp` | `SMTP_HOST` and `SMTP_FROM` are required. `SMTP_PORT` defaults to 587. `SMTP_USERNAME` and `SMTP_PASSWORD` are optional (used only when the username is set). `SMTP_TLS` is `starttls` (default), `tls`, or `none`. | yes |
| `resend` | `RESEND_API_KEY`, `RESEND_FROM_EMAIL` | yes |
| `customerio` | `CUSTOMERIO_API_KEY`, `CUSTOMERIO_FROM_EMAIL` | no. Add them to the backend service environment. |
| `bird` | `BIRD_API_KEY`, `BIRD_CHANNEL_ID`, `BIRD_WORKSPACE_ID` | no. Add them to the backend service environment. |

`emailEnabled` on `GET /api/v1/config` is false for `none`. For `smtp` it is true when `SMTP_HOST` and `SMTP_FROM` are set. For the others it is true when the API key is set. That is the same check that turns on required email verification and password reset by email.

## Backups

Back up Postgres with `pg_dump`. From a running stack, the database name defaults to `texaudb` and the user to `texau` (`POSTGRES_DB`, `POSTGRES_USER`):

```sh
mkdir -p backups
docker compose exec -T postgres pg_dump -Fc -U texau texaudb > backups/texau-manual.dump
```

Also back up the MinIO volume. The compose project is named `texau`, so the volume is `texau_minio` (object storage for CSV import and export). The database volume is `texau_postgres`. Back up MinIO with a tar file:

```sh
docker run --rm -v texau_minio:/data -v "$PWD":/b alpine tar czf /b/minio.tgz -C /data .
```

Restore it into an empty volume with `tar xzf /b/minio.tgz -C /data` in the same kind of container.

The dump above works with `make restore f=backups/texau-manual.dump`. Also copy your `.env` file to a safe place. It holds `ENCRYPTION_KEY`, and without it the stored credentials cannot be read.

Redis and RabbitMQ hold queues and cache, not the system of record.

Never change `ENCRYPTION_KEY` after the first start. It must be exactly 32 characters. The credential store uses it as an AES-256-GCM key. A different key cannot read credentials already stored, including CRM tokens and the workspace RichAPI key.

## Upgrading

Run a release, not `main`. From your checkout (needs Docker Compose v2, not the old `docker-compose`):

```sh
make upgrade              # the latest stable release
make upgrade v=v0.2.3     # a given release
```

What it does, in order:

1. Refuses to start when tracked files have local changes, or when your checkout has commits the release does not contain. Keep local settings (ports, a bind-mounted data directory, extra environment) in `docker-compose.override.yml` or `.env`: both are git-ignored and survive an upgrade. If you merged the tag yourself, run `NO_CHECKOUT=1 make upgrade v=...`.
2. Compares the database with the release, on every upgrade. It reads the migrations recorded in the database (starting only the Postgres container when the stack is down) and refuses when the database has a migration the release does not ship, because that release's code cannot run on a newer schema. If the database cannot be read it refuses too; `FORCE=1` overrides, at your own risk. The version the backend reports is used only for the downgrade check and the notes; the checked-out tag never stands in for it. "Already on vX" is printed only when the running backend itself reports vX; with the stack down the command runs the normal flow (it is safe to run again: backup, migrate, start). Downgrades are never supported.
3. Prints the `Upgrade notes` of every release between yours and the target (from the [changelog](../../CHANGELOG.md)) and asks before it continues. `YES=1` skips the question.
4. Backs up Postgres with `pg_dump -Fc` to `backups/texau-<version>-<UTC time>.dump` (the directory is mode 700, the file 600, and both are git-ignored) and checks that the dump can be read back. `SKIP_BACKUP=1` skips this.
5. Checks out the release tag and pins `TEXAU_VERSION` in `.env`. The old version keeps running while it pulls the published images; when none exists for that tag it builds from source (about 6 GB of memory, several minutes). Published images are linux/amd64 only; on arm64 the build from source is the way.
6. Stops the backend, workflow and web services, runs the database migrations on their own, then starts the new containers. A failed migration leaves the app stopped instead of running new code on an old schema (or the reverse).
7. Waits up to 3 minutes for the backend to report the new version.

`BACKEND_PORT` in `.env` must be a plain port number: the script reads the backend's version from `http://localhost:$BACKEND_PORT`, so a `host:port` value or an override that removes the published port ends in the "new version is starting" state even though the upgrade worked. Published `frontend` images take the public URLs at start but ignore the build-time `SUPPORT_EMAIL`, `DOCS_URL` and `EDITION` in `.env`; those need a build from source. `DRY_RUN=1 make upgrade` prints each step and changes nothing (it still runs `git fetch --tags`). Over SSH, run it inside `tmux` or `screen`: a dropped connection mid-upgrade needs a re-run.

### When it fails, and going back

If a step fails after the backup, the command exits with code 2 and says what state the install is in: nothing changed, the old version still running (then it tells you how to undo the checkout, including the `TEXAU_VERSION` value to put back in `.env`, and a restore is not needed). When the stack was down at the start, or the run is a resume, the apps count as stopped and the database as possibly partly migrated, so it never advises starting the old version without a restore, the app stopped (it gives the exact restore command), or the upgrade applied and the new version starting. Nothing is rolled back for you. After you fix the cause, run `make upgrade` again: within 24 hours of the first run it resumes and reuses the backup.

The run holds a lock, `tmp/upgrade/lock`, so two runs (or an upgrade and a restore) cannot overlap. If the machine rebooted or the process was killed mid-upgrade, the next run refuses until you remove that directory by hand (`rmdir tmp/upgrade/lock`) after checking that nothing is still running.

Migrations are forward-only: there are no down migrations. Going back to an older version means restoring the backup, which loses every write made after it. From the checkout:

```sh
make restore f=backups/texau-<version>-<time>.dump
```

(`scripts/restore.sh`; the path may be relative to where you run it). It asks you to type `restore` first (`YES=1` skips that), and refuses while the upgrade lock exists. It stops the app services, drops and recreates the database, restores the dump into the empty database, and leaves the apps stopped. It then prints how to start the version the backup was taken on: check out its tag, set `TEXAU_VERSION` in `.env`, then `docker compose pull && docker compose up -d --no-build`. Do not restore over a database with `pg_restore --clean`: it does not remove objects the newer migrations created, and leaves a mixed database. The backup holds Postgres only; also keep a copy of the MinIO volume (see Backups above).

A migration runs once. A seed runs again when its content changes; seeds use `ON CONFLICT DO NOTHING`, so a rerun only adds missing rows. Details: [db/README.md](../../db/README.md).

Do not change `ENCRYPTION_KEY` as part of an upgrade.

The upgrade and restore scripts are tested against stubbed `git` and `docker` (`scripts/tests/upgrade.test.sh`, `scripts/tests/restore.test.sh`), not yet against a real stack.

## License

AGPL-3.0-only. See [LICENSE](../../LICENSE) and the License section of the [README](../../README.md).

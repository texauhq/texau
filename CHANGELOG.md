# Changelog

Self-hosted installs should run a release tag (`make upgrade v=vX.Y.Z`), not the `main` branch: `main` changes with every merge. Each release lists what changed and what to do when upgrading.

To upgrade an install, run this from your checkout:

```sh
make upgrade v=vX.Y.Z
```

`make upgrade` backs up Postgres, checks out the release, and runs the database migrations before it starts the new version. Also back up the MinIO volume (see [docs/public/self-hosting.md](docs/public/self-hosting.md)).

## Unreleased

### Added
- Build the [local MCP server](docs/public/mcp.md) with `make build-mcp`. Sign in with a password or personal access token. Token scopes limit which tools appear.
- Browse tables, actions and templates. Enable writes to import CSVs, edit rows and test a column on one row. Check `whoami` before starting a run. The default session limits are 500 TexAu credits and 50 paid starts.
- External actions and paid auto-runs require separate opt-ins. The server blocks HTTP and outgoing webhook columns. See the [MCP guide](docs/public/mcp.md) for scheduled tables, partial writes and import restrictions.
- Use [seven skills](docs/public/mcp-skills/README.md) as MCP prompts, including `texau-build-integration` for integration bundles.

### Security
- CSV export status and download requests now verify that the requester owns the export and still has access to its workbook before returning a download link.

### Upgrade notes
- Restart any CSV export made before the upgrade. Older exports could share a file when two tables had the same name. The API now reports those exports as expired and leaves the files untouched. Previously signed links remain usable for up to five minutes after signing.
- API clients should accept a number or `null` for `totalCreditConsumed`. A null value means usage data is unavailable. Show zero only when the API returns zero.
- Upgrades preserve existing plans and workspace assignments. Fresh self-hosted installs include only `self_host_plan`.
- To receive update notices, set `UPDATE_CHECK_REPO` to the public GitHub release repository’s `owner/name` in `.env` and restart the backend. Replace any previous private repository setting. An empty value disables checks.

<!--
Release section template. Copy it to a "## vX.Y.Z" heading when cutting a release. The release
pipeline publishes that section as the GitHub Release notes (scripts/changelog-section.sh), so
write it for the person running an install, in plain words: what they get, not which files changed.
Keep the headings in this order and delete the ones with nothing under them, except
"Upgrade notes", which is required ("None." when empty). A fix for a vulnerability goes under
"Security"; a heading with at least one list entry marks the release "[security]" in the app's
update banner (a heading with only a comment, None or N/A does not; leave it out instead).

### Added
- What is new, and why it helps.

### Changed
- What behaves differently now.

### Fixed
- What was broken and now works.

### Security
- What was exposed, who was affected, and the version that fixes it.

### Upgrade notes
None.
-->

### Added
- Personal access tokens, off by default (`AGENT_ACCESS_ENABLED=true` turns them on). A user creates a token for one workspace with chosen scopes and a lifetime of up to 90 days, and a script or AI agent uses it on a short list of table, row and run routes. Tokens are refused over plain HTTP from other machines unless `AGENT_PERSONAL_TOKENS_ALLOW_HTTP=true`. See [docs/public/api/API_REFERENCE.md](docs/public/api/API_REFERENCE.md#personal-access-tokens).

### Changed
- A run request body can no longer set `scheduledJobId`; only the scheduler sets it.
- Template clone answers "not found" for another workspace's private template before it validates the clone, so its errors no longer show whether such a template exists.
- Hosted: a user banned in Clerk is marked suspended, which the API refuses; lifting the ban restores the status the user had, and never reactivates a user suspended for another reason. Ban events older than the last one applied are ignored. A Clerk sign-in lockout changes nothing. If mirroring a ban fails (for example before migration `0037`), the webhook still succeeds and a warning is logged.
- When a column is created or changed with auto-update, the backend updates only columns of the same table; a config naming another table's column no longer changes that column.
- A run a personal access token causes carries the columns the backend approved for it, and the workflow service skips any other column (`agent_column_not_approved`).

### Upgrade notes
- Migration `0036` adds the `AgentGrant` and `AgentToken` tables, and `0037` adds `User."suspendedReason"`, `User."statusBeforeSuspension"` and `User."clerkBanEventAt"`, plus a trigger that clears the suspension reason when a user leaves `SUSPENDED`. `make upgrade` runs them; hosted deploys must run them before the backend rolls out.
- New setting `AGENT_TABLE_LOCK_MAX_HOLDERS` (default a quarter of `DB_MAX_OPEN_CONNS`) caps the database connections token table locks keep per backend process. A request waiting for a busy table holds no slot, and at most 8 token requests per table wait in one process.
- New settings `AGENT_MAX_INFLIGHT_WRITES_PER_TOKEN` (default 4) and `AGENT_MAX_INFLIGHT_WRITES_PER_USER` (default 8) cap the token writes in flight per backend process; the next gets 429 with `Retry-After`.
- Deploy the workflow service together with the backend: an older workflow service ignores the approved column list on token runs.

## v0.1.0

The first open-source release of TexAu. You run it on your own server with Docker.

### Added
- Workbooks: tables where each column can enrich, transform or score the rows.
- 53 ready-made templates. 22 of them need only a RichAPI key, or a RichAPI key and an OpenRouter key. See [docs/public/templates.md](docs/public/templates.md).
- Waterfall columns: a column tries several data providers in order and stops at the first result.
- AI columns that run on your own OpenRouter key.
- Incoming webhooks that add rows to a table.
- Local sign-in with email and password. The first user is the admin. No Clerk, Stripe or AWS account is needed.
- `make up` to install and `make upgrade` to move to a new release. See [docs/public/getting-started.md](docs/public/getting-started.md).
- One repository for the whole product: the web app now lives in `web/`.
- `make up` starts everything in Docker. It rebuilds only when the code changed; `make rebuild` forces a rebuild.
- `make dev` runs the backend, workflow and web app on your machine with hot reload.
- The web app image takes its public URLs when the container starts (`TEXAU_APP_URL`, `TEXAU_API_URL`, `TEXAU_STORAGE_URL`), so one image serves any domain.
- Releases are tagged `vX.Y.Z`. Each tag publishes the `texau-backend`, `texau-workflow`, `texau-frontend` and new `texau-migrate` images with the tags `X.Y.Z`, `X.Y`, `X` and `latest`, and a GitHub Release whose notes are this file's section for that version.
- The backend and workflow binaries know their version. `GET /api/v1/config` returns it as `version`; a build with no version set reports `dev`.
- Platform admins can see whether a newer release exists (`GET /api/v1/admin/update-status`). The backend asks the GitHub Releases API once a day and sends no identifier; set `UPDATE_CHECK_ENABLED=false` to turn it off. See [docs/public/telemetry.md](docs/public/telemetry.md).
- Set `TEXAU_VERSION=X.Y.Z` to run a published release with `docker compose pull` and `docker compose up -d --no-build`.

### Changed
- The `migrate` service is now an image (`texau-migrate`) built from `db/Dockerfile` instead of mounting `db/` and `scripts/db/migrate.sh` from the checkout. `make up` rebuilds it with the other images. The workflow and web app containers now also wait for it to finish.

### Fixed
- `make up` on a clean machine no longer fails with "requested ip address 172.30.20.10 is already allocated". Other containers could take the address reserved for the web app; they now get addresses from 172.30.20.128 up.

### Security
- Requests act only on the workspace the membership check validated. A workspace or organization id in a request body, header or URL that differs from it is rejected.
- A connection, saved prompt or uploaded file can be used only from the workspace that owns it.
- Reading or changing an organization requires membership of one of its workspaces; changing it requires owner or admin.
- Connecting an integration is tied to the browser that started it. The callback rejects a request without the matching `state` cookie.
- Signing out, a password change and a password reset end sessions reliably: if Redis cannot be reached, a token is rejected (503) instead of accepted.
- Incoming webhooks accept no authentication, a bearer token or an HMAC signature, with a secret of at least 16 characters. The API no longer returns the secret.
- The provider callback returns 503 when its secret is missing.
- The backend gRPC server requires `GRPC_SHARED_SECRET` on any bind other than loopback, and exposes the Copilot services only when Copilot is on.
- Redirects after sign-in and sign-out stay on the app's own origin. Links in table cells open only `http` and `https` addresses.
- Email verification and password reset links stop working when the account's email or password changes.

### Upgrade notes
- Building from source needs Go 1.26 (was 1.24); the Docker images already use it. Go dependencies with known vulnerabilities (`golang.org/x/crypto`, gRPC, `amqp091-go`, `pgx`, OpenTelemetry and others) are on patched versions.
- `GRPC_SHARED_SECRET` (32 or more random characters) is required by `docker-compose.yml`. `scripts/init-env.sh` generates it for a new `.env`; add it by hand to an existing one.
- Local sign-in needs Redis. While Redis is down, signed-in requests get 503.
- To connect an integration, the web app and the API must share a registrable domain (or one origin), and `CORS_ALLOWED_ORIGINS` must name the web app's origin, not `*`. See [docs/public/self-hosting-crm-oauth.md](docs/public/self-hosting-crm-oauth.md).
- An incoming webhook protected with a token expects it in the `X-Webhook-Signature` header.
- `infra/terraform/single-ec2` has no default for `allowed_cidrs`; set it in your `tfvars`.
- `APP_ENV=local` with `USER_ID` no longer signs requests in. Use local sign-in for development.
- First release. There is no earlier database to migrate. Back up Postgres and the MinIO volume before later upgrades (see [docs/public/self-hosting.md](docs/public/self-hosting.md)).
- `make up` applies migrations before the backend starts.
- If you ran TexAu before this release, run `make down` once before `make up`. The compose network changed, and Docker or Podman cannot change a network that still has containers. Your data is kept.
- If you set `BACKEND_IMAGE`, `WORKFLOW_IMAGE` or `FRONTEND_IMAGE` in `.env`, they still win. Without them the images are named `ghcr.io/texauhq/texau-<name>:${TEXAU_VERSION:-dev}` (the web app image was `texau-frontend:local`).

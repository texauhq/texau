# TexAu V3 Workflows

TexAu is a B2B data enrichment and automation platform. The self-hosted edition includes the following components.

- `web/`: the web app (Next.js, pnpm/turbo workspace)
- `services/backend`: the backend API
- `services/workflow`: the workflow engine
- `pkg/`: shared Go libraries
- `db/`: schema migrations and seeds

The self-hosted edition (`EDITION=oss`) runs with Postgres, Redis, RabbitMQ and MinIO. It defaults to local sign-in and stores encrypted credentials in Postgres.

Operator guide: [docs/public/self-hosting.md](docs/public/self-hosting.md). Telemetry and the audit log: [docs/public/telemetry.md](docs/public/telemetry.md). CRM OAuth app registration: [docs/public/self-hosting-crm-oauth.md](docs/public/self-hosting-crm-oauth.md). Developer & contributor guides: [docs/public/developers/README.md](docs/public/developers/README.md). Database: [db/README.md](db/README.md).

## Quick start

Install Git, Make and Docker with Compose v2.

On the public repository page, choose **Code → HTTPS** and copy the URL. Replace `<clone-url>` below with that URL.

```sh
git clone '<clone-url>' texau
cd texau
make up
```

First time here? Follow [Getting started](docs/public/getting-started.md).

`make up` creates `.env` on the first run, then builds and starts everything: the web app, backend, workflow, Postgres, Redis, RabbitMQ and MinIO. The first build takes several minutes and needs about 6 GB of memory for Docker (Docker Desktop: Settings → Resources); `make up` checks this. Later runs rebuild only when the code changed. On a server, the first run asks for the public URLs.

To move to a new release, run `make upgrade` (it backs up the database first); see [Upgrading](docs/public/self-hosting.md#upgrading).

`.env` comes from `scripts/init-env.sh`. It copies `.env.example` to `.env` only when `.env` is absent, and fills empty `JWT_SECRET`, `ENCRYPTION_KEY`, `POSTGRES_PASSWORD`, `REDIS_PASSWORD`, `RABBITMQ_PASSWORD`, `S3_SECRET_ACCESS_KEY`, `WEBHOOK_HMAC_SECRET` and `GRPC_SHARED_SECRET`. It uses `openssl rand` when `openssl` is installed, and `/dev/urandom` when it is not. It never overwrites an existing `.env`. Set `OPENROUTER_API_KEY` in `.env` for AI columns, then run `make up` again. Back up `.env`: it holds `ENCRYPTION_KEY`.

Other commands: `make logs` (or `make logs s=backend`), `make ps`, `make down` (keeps data), `make rebuild` (force a rebuild), `make reset` (deletes all data).

For a server, run a release tag rather than `main`, and read the upgrade notes in the [changelog](CHANGELOG.md).

Open `FRONTEND_URL` (default `http://localhost:3000`). Sign up. The first user is admin. A signup does not join another organisation by domain. An invite is accepted only with the random token in the invite link. When email is off, the create-invite response includes `inviteLink`, and an admin copies that link. `ALLOW_SIGNUP=false` still allows the first signup, and a signup that presents a valid invite token for that email.

With email off (`EMAIL_PROVIDER=none`, the default), addresses are not verified. Configuring email turns verification on: an unverified user can only read their own profile, resend the link, or sign out. See [docs/public/self-hosting.md](docs/public/self-hosting.md).

A signed-in user changes their password with `POST /api/v1/auth/change-password`. A user requests a reset with `POST /api/v1/auth/forgot` when email is configured. An admin sets a password, or emails a reset link, with `POST /api/v1/admin/users/:userId/reset-password`. `GET /api/v1/config` reports `allowSignup`. Details are in the self-hosting guide.

Each workspace connects its own RichAPI key in Integrations. Enrichment does not run without one. Sign up at app.richapi.ai for 100 free credits. See [Keys](docs/public/self-hosting.md#keys) and the [templates list](docs/public/templates.md). If something fails, read [Troubleshooting](docs/public/troubleshooting.md).

Never change `ENCRYPTION_KEY` after the first start. The open-source edition does not include Copilot.

## Development

`make dev` runs the infra in Docker and the backend, workflow and web app on your machine, all in one terminal. The web app hot-reloads. For a Go change, press Ctrl-C and run `make dev` again. It needs Go 1.26+, Node 22 and pnpm (`corepack enable`). Ports: web 3000, backend 8080, workflow 8082.

| Command | What it does |
|---|---|
| `make test` | Go tests for both services, plus the web typecheck and unit tests |
| `make test-backend` / `test-workflow` / `test-web` | One part only |
| `make build` | Builds the Go binaries and a production web build |
| `make web-dev` | Web dev server only, against a backend on :8080 |
| `make help` | Every target |

Deploys:
- Open-source checks run in `.github/workflows/oss-ci.yml`.
- A single-server install on AWS: [infra/terraform/single-ec2](infra/terraform/single-ec2/README.md).

## Contributing and security

See [CONTRIBUTING.md](CONTRIBUTING.md). Report security problems privately as described in [SECURITY.md](SECURITY.md), not in public issues.

## License

The [GNU Affero General Public License v3.0](LICENSE) (AGPL-3.0-only) covers the self-hosted edition. See [LICENSING.md](LICENSING.md) for details. If you run a modified version of the AGPL code as a network service, the AGPL asks you to offer your users its source.

Third-party packages keep their own licences. One is commercial: the web app can use AG Grid Enterprise when `NEXT_PUBLIC_AG_GRID_LICENSE` holds a key you have bought from AG Grid. Without a key, the build swaps that package for a stub and uses the MIT-licensed AG Grid Community grid, so a build without a key contains no AG Grid Enterprise code. All third-party licences: [docs/public/third-party-licenses.md](docs/public/third-party-licenses.md).

## Trademarks

The AGPL covers the code, not the TexAu name or logo. You may say that your software works with TexAu, or that it is based on TexAu. You may not use the TexAu name or logo as the name or brand of your own product or hosted service, or in a way that suggests TexAu endorses it, without written permission.

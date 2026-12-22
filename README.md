<div align="center">

<a href="https://texau.com">
  <img src="web/apps/app/public/assets/brand/logo.png" alt="TexAu" width="220" />
</a>

<h3>Open-source GTM infrastructure, established in 2019.</h3>

<p>
  Self-hosted B2B lead enrichment, AI columns, waterfalls, and workflow automation.<br />
  Run the full spreadsheet-style workspace on your own machine with Docker Compose.
</p>

<p>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-AGPL--3.0-blue.svg" alt="License: AGPL-3.0" /></a>
  <a href="https://github.com/texauhq/texau"><img src="https://img.shields.io/badge/est.-2019-111827.svg" alt="Established 2019" /></a>
  <a href="docs/public/self-hosting.md"><img src="https://img.shields.io/badge/self--hosted-Docker%20Compose-2496ED.svg?logo=docker&logoColor=white" alt="Docker Compose" /></a>
  <a href="docs/public/mcp.md"><img src="https://img.shields.io/badge/MCP-ready-0F766E.svg" alt="MCP ready" /></a>
  <a href="https://richapi.ai"><img src="https://img.shields.io/badge/API%20infra-RichAPI.AI-6D28D9.svg" alt="Try our API infra: RichAPI.AI" /></a>
</p>

<p>
  <a href="#quick-start">Quick start</a> ·
  <a href="#what-you-get">Features</a> ·
  <a href="#agents-and-mcp">Agents &amp; MCP</a> ·
  <a href="#architecture">Architecture</a> ·
  <a href="#documentation">Docs</a> ·
  <a href="https://app.richapi.ai">Try our API infra</a>
</p>

</div>

---

> **Building with agents or MCP?**
> If you want to plug GTM data and enrichment straight into AI agents, Claude, Cursor, or MCP clients without running the full app — **Try our API infra at [RichAPI.AI](https://richapi.ai)** (100 free credits at [app.richapi.ai](https://app.richapi.ai)).

---

[https://github.com/user-attachments/assets/21288b2a-576a-44b9-8c49-9e74385b4281](https://github.com/user-attachments/assets/e1490d7d-5aa9-42af-920d-e86fba7950aa)

## Why TexAu

TexAu has been building GTM data and automation infrastructure since **2019**. This repository is the **open-source, self-hosted edition** (`EDITION=oss`): a spreadsheet-like workspace backed by Go services, Postgres, Redis, RabbitMQ, and MinIO.

No per-seat lock-in, no mystery black box, and your encrypted credentials stay in your own Postgres instance.

## What you get

| Capability | What it does |
| --- | --- |
| **Workbooks & tables** | Spreadsheet-style tables with input, enrichment, AI prompt, and formula columns. |
| **Waterfall enrichment** | Chain multiple data providers in order — if one misses or fails, the next one runs automatically. |
| **AI columns** | Run prompts row by row with OpenRouter (set `OPENROUTER_API_KEY` or bring your own key in-app). |
| **53 shipped templates** | Ready-to-run GTM tables for inbound enrichment, competitor displacement, funding alerts, outbound personalization, and CRM hygiene. 22 run with just RichAPI / OpenRouter. See [templates.md](docs/public/templates.md). |
| **Real-time streaming** | Runs stream results directly into your table via Server-Sent Events (SSE). |
| **Triggers & CRM syncs** | Feed and run tables from incoming webhooks, schedules, and CRM integrations. |
| **Roles & invites** | Workspace RBAC (`OWNER`, `ADMIN`, `EDITOR`, `VIEWER`) with token-based invites and local auth. |

## Agents and MCP

TexAu ships with a built-in MCP server (`texau-mcp`) and ready-made agent skills under [`docs/public/mcp-skills/`](docs/public/mcp-skills/README.md) so coding and research agents can inspect tables, pick providers, migrate templates, and run enrichments safely.

- **Try our API infra:** For direct agent and MCP data access across enrichment endpoints, start at **[RichAPI.AI](https://richapi.ai)** (100 free credits on signup at [app.richapi.ai](https://app.richapi.ai)).
- **Self-hosted MCP docs:** [docs/public/mcp.md](docs/public/mcp.md)
- **Bundled skills:**
  - `texau-setup-mcp` — connect an MCP client to your workspace
  - `texau-build-http-column` — wire custom HTTP enrichment columns
  - `texau-build-integration` — author integration packages
  - `texau-choose-cheapest-provider` — compare providers across actions
  - `texau-migrate-template` — port templates across workspaces
  - `texau-personalize-rows` — draft personalized row-level outputs
  - `texau-run-safely` — guardrails for running columns on large tables

## Architecture

<p align="center">
  <img src="docs/public/architecture/diagrams/system-overview.png" alt="TexAu system overview" width="100%" />
</p>

| Path | Role |
| --- | --- |
| `web/` | Next.js 16 web app (`pnpm` + `turbo` workspace) |
| `services/backend/` | Go backend API and `texau-mcp` server |
| `services/workflow/` | Go workflow execution engine |
| `pkg/` | Shared Go libraries |
| `db/` | Postgres schema migrations and seeds |
| `infra/terraform/single-ec2/` | Single-server AWS deployment setup |

Stack: **Postgres**, **Redis**, **RabbitMQ**, **MinIO**, **Go 1.26+**, **Next.js 16**, **Docker Compose v2**. Full details in [docs/public/architecture/system-architecture.md](docs/public/architecture/system-architecture.md).

## Quick start

Requirements: **Git**, **Make**, and **Docker with Compose v2** (~6 GB memory allocated to Docker for the first build).

```sh
git clone https://github.com/texauhq/texau.git
cd texau
make up
```

**Windows (PowerShell):** `make up` uses `sh` (run it from **Git Bash** or **WSL2**). To start directly from PowerShell without `make`:

```powershell
git clone https://github.com/texauhq/texau.git
cd texau
.\scripts\up.ps1
```

Pass `-Build` (`.\scripts\up.ps1 -Build`) to force a rebuild.

First time here? Follow [Getting started](docs/public/getting-started.md).

### What `make up` does

1. Generates `.env` on the first run via `scripts/init-env.sh` (only when `.env` is absent — never overwrites an existing file).
2. Populates `JWT_SECRET`, `ENCRYPTION_KEY`, `POSTGRES_PASSWORD`, `REDIS_PASSWORD`, `RABBITMQ_PASSWORD`, `S3_SECRET_ACCESS_KEY`, `WEBHOOK_HMAC_SECRET`, and `GRPC_SHARED_SECRET`.
3. Builds and starts the web app, backend, workflow engine, Postgres, Redis, RabbitMQ, and MinIO.
4. On a server, prompts for your public URLs during the first run.

### After startup

1. Open `FRONTEND_URL` (default `http://localhost:3000`) and sign up. **The first user becomes admin.**
2. Connect a RichAPI key under **Integrations** (enrichment requires one — get 100 free credits at [app.richapi.ai](https://app.richapi.ai)).
3. For AI columns, set `OPENROUTER_API_KEY` in `.env` and run `make up` again (or add your key in the app).
4. **Back up `.env`** — it holds `ENCRYPTION_KEY`. Never change `ENCRYPTION_KEY` after the first start.

### Common commands

| Command | What it does |
| --- | --- |
| `make up` | Start or update the local stack |
| `make upgrade` | Back up Postgres, then upgrade to a new release |
| `make logs` / `make logs s=backend` | Stream logs for all services or one service |
| `make ps` | Show container status |
| `make down` | Stop containers (keeps data) |
| `make rebuild` | Force a full image rebuild |
| `make reset` | Stop containers and **delete all data** |

> For production servers, run a release tag rather than `main` and check the upgrade notes in [CHANGELOG.md](CHANGELOG.md).

### Auth & email defaults

- `EMAIL_PROVIDER=none` by default — addresses are not verified, and creating an invite returns an `inviteLink` in the API response for an admin to copy.
- Enabling email turns on address verification and password reset links (`POST /api/v1/auth/forgot`).
- `ALLOW_SIGNUP=false` still allows the first signup and signups with a valid invite token for that email.
- Signups never auto-join an organization by email domain.
- Password changes use `POST /api/v1/auth/change-password`; admin resets use `POST /api/v1/admin/users/:userId/reset-password`.
- `GET /api/v1/config` reports `allowSignup` and edition settings.

## Open source vs. Cloud

The public repository contains the self-hosted edition. TexAu operates Cloud separately.

| Area | Open source (`EDITION=oss`) | Cloud |
| --- | --- | --- |
| **Sign-in** | Local accounts (first user is admin) | Clerk |
| **Billing** | None — every workspace gets the self-host plan | Stripe plans and credits |
| **Copilot** | Not included | Included |
| **Enrichment keys** | Bring your own RichAPI key per workspace | Platform keys |
| **Joining by email domain** | Not supported (use invites) | Supported |
| **Hosting** | Docker Compose on your own infrastructure | Managed by TexAu |

## Development

`make dev` runs infra in Docker and the backend, workflow engine, and web app directly on your machine with hot reload for the web app.

Requirements: **Go 1.26+**, **Node 22**, and **pnpm** (`corepack enable`). Ports: web `:3000`, backend `:8080`, workflow `:8082`.

| Command | What it does |
| --- | --- |
| `make test` | Run Go tests for both services plus web typecheck and unit tests |
| `make test-backend` / `test-workflow` / `test-web` | Run one test suite |
| `make build` | Build Go binaries and a production web build |
| `make web-dev` | Run the web dev server against a backend on `:8080` |
| `make help` | List every Make target |

CI runs in `.github/workflows/oss-ci.yml`. Single-server AWS deployment docs live in [infra/terraform/single-ec2/README.md](infra/terraform/single-ec2/README.md).

## Documentation

| Guide | Link |
| --- | --- |
| What is TexAu | [docs/public/what-is-texau.md](docs/public/what-is-texau.md) |
| Getting started | [docs/public/getting-started.md](docs/public/getting-started.md) |
| Self-hosting guide | [docs/public/self-hosting.md](docs/public/self-hosting.md) |
| Templates catalog (53) | [docs/public/templates.md](docs/public/templates.md) |
| MCP server & setup | [docs/public/mcp.md](docs/public/mcp.md) |
| API reference | [docs/public/api/API_REFERENCE.md](docs/public/api/API_REFERENCE.md) |
| System architecture | [docs/public/architecture/system-architecture.md](docs/public/architecture/system-architecture.md) |
| CRM OAuth setup | [docs/public/self-hosting-crm-oauth.md](docs/public/self-hosting-crm-oauth.md) |
| Telemetry & audit log | [docs/public/telemetry.md](docs/public/telemetry.md) |
| Developer & contributor guides | [docs/public/developers/README.md](docs/public/developers/README.md) |
| Database migrations & seeds | [db/README.md](db/README.md) |
| Troubleshooting | [docs/public/troubleshooting.md](docs/public/troubleshooting.md) |
| Third-party licenses | [docs/public/third-party-licenses.md](docs/public/third-party-licenses.md) |

## Contributing and security

- See [CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request.
- Report security issues privately as described in [SECURITY.md](SECURITY.md) — never in public issues.

## License

The [GNU Affero General Public License v3.0](LICENSE) (`AGPL-3.0-only`) covers the self-hosted edition. See [LICENSING.md](LICENSING.md) for details. If you run a modified version of the AGPL code as a network service, the AGPL requires you to offer your users its source.

Third-party packages keep their own licenses. The web app can use AG Grid Enterprise when `NEXT_PUBLIC_AG_GRID_LICENSE` holds a license key you bought from AG Grid. Without a key, the build swaps that package for a stub and uses the MIT-licensed AG Grid Community grid, so a build without a key contains no AG Grid Enterprise code. Full list: [docs/public/third-party-licenses.md](docs/public/third-party-licenses.md).

## Trademarks

The AGPL covers the code, not the TexAu name or logo. You may state that your software works with TexAu or is based on TexAu. You may not use the TexAu name or logo as the name or brand of your own product or hosted service, or in a way that suggests TexAu endorses it, without written permission.

---

<div align="center">
  <sub>Built by <a href="https://texau.com">TexAu</a> · GTM infrastructure since 2019 · <a href="https://richapi.ai">Try our API infra (RichAPI.AI)</a></sub>
</div>

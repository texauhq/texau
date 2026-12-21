# Contributing

Thanks for helping. This page covers how to run TexAu from source, what a pull request needs, and where things live.

## Run it

- **Everything in Docker:** `make up`. Install Git, Make and Docker with Compose v2.
- **Hot reload:** `make dev`. Infra runs in Docker; the backend, workflow service and web app run on your machine. You need Go 1.26+, Node 22 and pnpm (`corepack enable`).

See the [README](README.md) for ports and commands.

## Layout

| Path | What |
|---|---|
| `web/` | Web app (Next.js, pnpm/turbo workspace) |
| `services/backend/` | Backend API (Go, Gin) |
| `services/workflow/` | Workflow engine (Go) |
| `pkg/` | Shared Go packages |
| `db/migrations/`, `db/seeds/` | Schema and reference data (no ORM auto-migration) |
| `docs/public/` | Self-hosting, architecture, API, and developer contributor docs |

## Before you open a pull request

1. Run the tests for what you changed: `make test-backend`, `make test-workflow` or `make test-web`.
2. Format Go code with `make fmt`.
3. Keep the change focused. One fix or feature per pull request.
4. Explain what changed and why. Add or update tests for behaviour changes.
5. Schema changes go in a new file under `db/migrations/`. Never edit a migration that has been released.

Each pull request runs CI. Pull requests from forks run without repository secrets.

## Contributor licence agreement

You sign the CLA once. When you open your first pull request, a bot asks you to sign. Post this sentence as a comment on the pull request:

> I have read the CLA Document and I hereby sign the CLA

You keep the copyright in your work. The CLA lets TexAu ship your code under AGPL-3.0 and also offer it under other licences, including commercial ones. That is why TexAu asks. Read the full text in [CLA.md](CLA.md).

## Security problems

Do not open a public issue. See [SECURITY.md](SECURITY.md).

## Licence

TexAu is licensed under AGPL-3.0-only. Your contributions are released under the same licence.

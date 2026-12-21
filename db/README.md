# Database

PostgreSQL 17 with the `vector`, `pg_trgm`, `pgcrypto`, `uuid-ossp` and `btree_gin` extensions.
Self-hosting (compose, the `migrate` service, backups, upgrades) is in [docs/public/self-hosting.md](../docs/public/self-hosting.md).
Schema changes are plain SQL files. There is no ORM auto-migration and no migration framework.

```
db/
├── migrations/   schema changes, applied once each, in file-name order
│   ├── 0001_baseline.sql
│   ├── 0002_cell_queued_status.sql
│   ├── 0003_workspace_slug.sql
│   ├── 0004_workspace_slug_index.sql
│   ├── 0005_cell_data_job_index.sql
│   └── 0006_credential_secret.sql
└── seeds/        reference data (plans, AI models, action catalog, templates), idempotent
    ├── 0001_system_organization.sql   hand-written
    ├── 0003_… – 0007_…                generated catalog data
    ├── 0008_self_host_plan.sql        hand-written
    └── 0010_… and later               catalog updates
```

The old migrations directory is retired; the baseline contains everything before 0002.

## Applying

`docker compose up` runs the `migrate` service before the backend and workflow start. To run it
yourself:

```bash
DATABASE_URL=postgres://user:pass@localhost:5432/texaudb scripts/db/migrate.sh
```

The `schema_migrations` table records what has been applied:
- A migration runs once.
- A seed runs again whenever its content changes. Seeds use `ON CONFLICT DO NOTHING`, so a rerun only adds missing rows.

To adopt an existing database whose schema already matches the baseline, run:

```bash
MIGRATE_MARK_APPLIED=0001_baseline.sql scripts/db/migrate.sh
```

## Adding a migration

1. Create `db/migrations/NNNN_short_description.sql`, using the next free number. Never edit a migration that has already been released.
2. Each file runs in a single transaction. If it needs `CREATE INDEX CONCURRENTLY`, add the line `-- migrate:no-transaction`.
3. Run `scripts/db/verify.sh`. It applies every migration and seed to a fresh database and checks that the seeds are idempotent.

## Self-hosted plans

Fresh public installs include only `self_host_plan`. Upgrades keep existing plans and workspace assignments.
Migration 0034 adds the shared entitlement columns and indexes. Its filename stays the same across editions
so the migration runner recognizes installations that already applied it.

## Checking the baseline against production

```bash
pg_dump --schema-only --no-owner --no-privileges "$PROD_DATABASE_URL" > /tmp/prod-schema.sql
SCHEMA_REFERENCE=/tmp/prod-schema.sql scripts/db/verify.sh
```

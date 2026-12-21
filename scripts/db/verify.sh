#!/usr/bin/env bash
# Verify db/migrations and db/seeds on a fresh PostgreSQL:
#   1. apply every migration, then every seed, in file-name order
#   2. apply the seeds a second time (they must be idempotent)
#   3. optionally diff the resulting schema against a reference schema dump
#
#   scripts/db/verify.sh
#   SCHEMA_REFERENCE=prod-schema.sql scripts/db/verify.sh   # e.g. pg_dump --schema-only of prod
#
# Env: PG_IMAGE (default pgvector/pgvector:pg17)
set -euo pipefail

PG_IMAGE="${PG_IMAGE:-pgvector/pgvector:pg17}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
DB="texau-db-verify-$$"
REF="texau-db-verify-ref-$$"

cleanup() { docker rm -f "$DB" "$REF" >/dev/null 2>&1 || true; }
trap cleanup EXIT

start_pg() {
  docker run -d --name "$1" -e POSTGRES_PASSWORD=verify \
    --mount "type=bind,src=$ROOT/db,dst=/verify-db,readonly" "$PG_IMAGE" >/dev/null
  for _ in $(seq 1 60); do
    docker exec "$1" pg_isready -U postgres >/dev/null 2>&1 && break
    sleep 1
  done
  sleep 2
}

apply_repo_file() {
  docker exec "$DB" psql -U postgres -d postgres -v ON_ERROR_STOP=1 -q -o /dev/null \
    -f "/verify-db/${1#"$ROOT/db/"}"
}

row_counts() {
  docker exec "$DB" psql -U postgres -At -c \
    "select concat_ws(',', (select count(*) from \"Plan\"), (select count(*) from \"ActionRegistry\"), (select count(*) from \"AIModel\"), (select count(*) from \"TableTemplate\"))"
}

schema_of() {
  docker exec "$1" pg_dump -U postgres -d postgres --schema-only --no-owner --no-privileges \
    | grep -vE '^(--|SET |SELECT pg_catalog\.set_config|\\(restrict|unrestrict) )' | sed '/^$/d'
}

echo "==> fresh database ($PG_IMAGE)"
start_pg "$DB"

echo "==> migrations"
for f in "$ROOT"/db/migrations/*.sql; do
  echo "    $(basename "$f")"
  apply_repo_file "$f"
done

echo "==> seeds"
for f in "$ROOT"/db/seeds/*.sql; do
  echo "    $(basename "$f")"
  apply_repo_file "$f"
done

echo "==> seeds again (idempotency)"
before=$(row_counts)
for f in "$ROOT"/db/seeds/*.sql; do
  apply_repo_file "$f"
done
after=$(row_counts)
if [[ "$before" != "$after" ]]; then
  echo "FAIL: re-applying seeds changed row counts ($before -> $after)" >&2
  exit 1
fi

echo "==> sanity checks"
docker exec -i "$DB" psql -U postgres -v ON_ERROR_STOP=1 -At -q <<'SQL'
DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM "Plan" p JOIN "PlanWorkspaceEntitlement" e ON e."planId" = p.id
    WHERE p.key = 'self_host_plan' AND p."isCurrent" AND e."httpApiEnabled" AND e."webhooksEnabled"
  ) THEN RAISE EXCEPTION 'missing self-host entitlements'; END IF;
  IF NOT EXISTS (
    SELECT 1 FROM "TableTemplate"
    WHERE "templateKey" = 'streamline-multi-threading-gong-sales-calls'
      AND "templateName" = 'Send a Stakeholder Name from Gong to Slack'
      AND metadata->>'name' = "templateName" AND metadata->>'description' = description
      AND "graphStructure"->>'workflow' = "templateName"
      AND nodes @> '[{"id":"slack_summary","name":"Post Stakeholder Name to Slack","column_config":{"input_mapping":{"text":"stakeholders"}}},{"id":"stakeholder_linkedin","column_config":{"input_mapping":{"full_name":"stakeholders"}}}]'
      AND "graphStructure"->'nodes' @> '[{"id":"slack_summary","name":"Post Stakeholder Name to Slack"}]'
  ) THEN RAISE EXCEPTION 'Gong template must send a name to Slack and the LinkedIn finder'; END IF;
  IF NOT EXISTS (SELECT 1 FROM "ActionPackage" WHERE "packageKey" = 'richapi') THEN RAISE EXCEPTION 'missing richapi package'; END IF;
  IF (SELECT count(*) FROM "ActionRegistry"
      WHERE "actionKey" IN ('texau-count-occurrences', 'texau-format-datetime', 'texau-normalize-list', 'texau-remove-whitespace')
        AND type = 'custom_function' AND "packageId" = '019ab53b-65de-79c0-afee-72370da6de1b'
        AND "actionConfig"->>'url' LIKE 'http://backend:8080/api/v1/custom-functions/%'
        AND "actionConfig"->>'method' = 'POST'
        AND "actionConfig"->'headers' = '{"Content-Type":"application/json"}'::jsonb
        AND "actionLabels" @> '{"requiresApiKey":false}') <> 4
  THEN RAISE EXCEPTION 'expected four built-in utilities without API keys'; END IF;
  IF EXISTS (SELECT 1 FROM "ActionRegistry" WHERE "searchVector" IS NULL) THEN RAISE EXCEPTION 'searchVector not populated'; END IF;
  IF NOT EXISTS (SELECT 1 FROM "Workspace" WHERE id = '00000000-0000-4000-8000-000000000002') THEN RAISE EXCEPTION 'missing system workspace'; END IF;
END $$;
SELECT format('    plans=%s ai_models=%s packages=%s actions=%s templates=%s formula_examples=%s',
  (SELECT count(*) FROM "Plan"), (SELECT count(*) FROM "AIModel"), (SELECT count(*) FROM "ActionPackage"),
  (SELECT count(*) FROM "ActionRegistry"), (SELECT count(*) FROM "TableTemplate"), (SELECT count(*) FROM "FormulaExample"));
SQL

if [[ -n "${SCHEMA_REFERENCE:-}" ]]; then
  echo "==> diff against $SCHEMA_REFERENCE"
  start_pg "$REF"
  docker exec -i "$REF" psql -U postgres -d postgres -v ON_ERROR_STOP=1 -q -o /dev/null < "$SCHEMA_REFERENCE"
  if diff -u <(schema_of "$REF") <(schema_of "$DB") > "${TMPDIR:-/tmp}/texau-schema-diff.$$"; then
    echo "    schema matches reference"
  else
    echo "    schema differs from reference (- reference, + db/migrations):"
    cat "${TMPDIR:-/tmp}/texau-schema-diff.$$"
    rm -f "${TMPDIR:-/tmp}/texau-schema-diff.$$"
    exit 1
  fi
  rm -f "${TMPDIR:-/tmp}/texau-schema-diff.$$"
fi

echo "==> OK"

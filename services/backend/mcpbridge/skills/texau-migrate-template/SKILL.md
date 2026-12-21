---
name: texau-migrate-template
description: Rebuilds a table design from another tool, column list, or CSV in TexAu by matching table and waterfall templates, mapping actions, creating columns, importing rows, testing one row, and reporting unmappable columns. Use when the user wants to migrate a workflow or spreadsheet from another enrichment tool into TexAu.
---

# Migrate a table design into TexAu

Tools used: `whoami`, `list_templates`, `list_actions`, `list_integrations`, `clone_template`, `create_table`, `add_column`, `import_rows`, `add_rows`, `get_table_schema`, `test_column`, `read_rows`, `update_column`

## When to use

Use this skill when the user brings a table description, column list, or CSV exported from another tool and wants to recreate the table, columns, and sample rows in TexAu through `texau-mcp`.

## Before you start

- `TEXAU_MCP_ENABLE_WRITES=true` is required to create tables, clone templates, add columns, import rows, and test columns.
- `TEXAU_MCP_IMPORT_DIR` must be set to a dedicated absolute folder if you plan to import a CSV file with `import_rows`; without it, `import_rows` is not available (use `add_rows` for up to 100 rows at a time instead).
- `TEXAU_MCP_ALLOW_SIDE_EFFECT_ACTIONS=true` is required only if the user explicitly wants CRM, outreach, web fetch/scrape, or URL-taking enrichment columns built by the agent. Leave it off by default.
- Never accept API keys, tokens, or passwords in chat. The user must connect accounts in the TexAu web app (Settings, Integrations) first; then read IDs via `list_integrations`.

## Steps

1. **Check capabilities.** Call the `whoami` tool to confirm `writesEnabled: true`, `importDir`, `optIns`, and per-run caps. Call the `list_integrations` tool so you know which provider accounts are already connected.

2. **Check for a matching template first.**
   - Call the `list_templates` tool with `kind: "table"` and a `query` for the workflow. If a template closely matches, use `clone_template` (`template_id`, optional `name`) instead of rebuilding from scratch, then inspect `warnings` and `data.columns` in the response.
   - Call the `list_templates` tool with `kind: "waterfall"` for any multi-provider lookup (such as finding work emails or phone numbers). Record each waterfall template's `id` and required `inputs`.

3. **Map every remaining column.**
   - Plain input fields -> `create_table` `columns` or `add_column` `kind: "text"` (`data_type`: `text`, `number`, `boolean`, `date`, `json`).
   - Spreadsheet logic -> `add_column` `kind: "formula"` using `{{Column name}}` references.
   - AI prompts -> `list_actions` with `catalog: "ai_models"` to pick a `model_id`, then `add_column` `kind: "ai"` (`prompt` must reference at least one `{{Column name}}`).
   - Enrichment steps -> search with the `list_actions` tool (`catalog: "actions"`, `query: "..."`). For each candidate, call `list_actions` again with `action_id` alone to read `inputs`, `outputs`, `creditsPerRow`, `requiresApiKey`, and the full `agentRunnable` verdict (the list view omits inputs and returns `agentRunnable: null`).
   - Present the proposed column mapping—including anything that cannot be mapped—to the user before building.

4. **Create the table and columns.**
   - If you did not clone a template, call the `create_table` tool (`name`, optional `workbook_id` or `workbook_name`, and up to 50 plain `columns`).
   - Add computed columns in dependency order with the `add_column` tool (`kind`: `text`, `formula`, `enrichment`, `ai`, or `waterfall`). Leave `auto_run` off so importing rows does not start unapproved runs.
   - If the table has an active schedule or an incoming webhook (a `scheduleNote` in the result, or a cloned template with a webhook column), `add_column` of an `enrichment`, `ai` or `waterfall` column, `update_column` that rewires a paid column, and `add_rows` or `import_rows` are refused with `scheduled_table_refused`: every scheduled run and webhook row would run the change outside every cap. Tell the user; only they can decide to set `TEXAU_MCP_ALLOW_AUTO_RUN=true`. Pass `acknowledge_scheduled_table: true` only when the user asked for that exact change; it is your statement, not their approval, and texau-mcp then counts one scheduled run of the change against its caps.
   - For `enrichment` inputs, map each required input to `{"column": "<id or name>"}` or `{"value": "plain text"}` (literal values cannot start with `{` or `[` or contain `{{` or `}}`; one column can feed only one input). Pass `integration_id` from `list_integrations` when `requiresApiKey` is true.

5. **Import rows.**
   - For a CSV file: ask the user to copy the `.csv` (at most 20 MB) into `importDir`, then call the `import_rows` tool (`table_id`, `path`, optional `mapping`, `max_rows` up to 10,000, `skip_rows` to resume). Check `skippedRows` and `unmappedHeaders`.
   - For a small inline sample (1-100 rows): call the `add_rows` tool with column IDs from `get_table_schema`.

6. **Test one row per runnable column.**
   - Call the `get_table_schema` tool to confirm column IDs and check for `autoRun` or `scheduleNote`.
   - Call the `test_column` tool (`table_id`, `column_id`, `row_offset: 0`, `max_credits`) on each runnable `agentRunnable: true` column in order. Each test counts against the session budget (`sessionBudget` in `whoami`).
   - Cloned templates often hold AI columns that use a system prompt. Their settings are hidden from `texau-mcp`, so it never runs or tests them (`hidden_settings_refused`); the user tests them in the web app.
   - Read the tested row with the `read_rows` tool to verify output quality.

7. **Report what could not be mapped.** Explicitly list every column or feature from the source design that `texau-mcp` refuses or does not support so the user can add it by hand in the TexAu web app:
   - **HTTP request (`http_endpoint`) and outgoing webhook columns**: `texau-mcp` refuses to create, edit, or run them under any setting (`http_column_refused`).
   - **Multi-result / lead-search datasource actions**: `list_actions` only offers single-result public active actions; `add_column` refuses multi-result actions.
   - **Side-effect actions** (CRM writes/deletes, outreach, web fetch/scrape, URL-taking actions, AI with web search or tools): refused unless `TEXAU_MCP_ALLOW_SIDE_EFFECT_ACTIONS=true` (`side_effect_refused`).
   - **AI columns with a system prompt** (from the prompt library): `texau-mcp` cannot create them, and never runs or tests them (`hidden_settings_refused`).
   - **Custom-ordered waterfalls**: `add_column` `kind: "waterfall"` only uses an existing `waterfall_template_id`; custom provider order must be built in the web app or as separate enrichment columns.
   - **Schedules, incoming webhooks, conditional run rules, and editing an AI column's prompt or model**: not supported by `texau-mcp` (create a new AI column instead of editing one).

## Stop and ask the user

- Before building the table, confirm the column mapping and any unmappable columns.
- Before calling `test_column` on paid columns, state the per-row credit cost or BYOK usage.
- Before importing if a cloned template has `autoRun: true` columns (turn them off with `update_column` `auto_run: false` first).
- Whenever a column requires a missing integration (`requiresApiKey: true`) or is refused (`http_column_refused`, `side_effect_refused`).

## If something goes wrong

- **`http_column_refused`**: The column sends HTTP requests or has config `texau-mcp` cannot read. Add and run it by hand in the web app.
- **`hidden_settings_refused`**: The column's settings are hidden from `texau-mcp` (an AI column with a system prompt). Test and run it in the web app.
- **`scheduled_table_refused`**: The table runs by itself (schedule or incoming webhook), or `texau-mcp` could not tell. Explain the spend risk and leave the paid column to the user.
- **`session_budget_exceeded`**: This session's credit budget or paid starts are used up. Stop testing and report; the user can raise the budget and restart the MCP server.
- **`side_effect_refused`**: The action writes to an external service or fetches a URL from the row. Tell the user to add it in the web app, or ask if they want to enable `TEXAU_MCP_ALLOW_SIDE_EFFECT_ACTIONS=true`.
- **`auto_run_refused`**: Writing rows or testing a column hit an auto-run column. Turn auto-run off on the trigger column with `update_column` (`auto_run: false`) and retry.
- **`invalid_arguments`**: Check that required action inputs are mapped, no column feeds two inputs, literal values do not start with `{`/`[` or contain `{{`/`}}`, no credential-named input is passed, and CSV paths are inside `TEXAU_MCP_IMPORT_DIR`.
- **`upstream_error` with `outcomeUnknown: true` on `import_rows`**: Check the table's row count and last rows with `read_rows` first; resume with `resumeSkipRowsIfWritten` if the batch landed, or `resumeSkipRowsIfNotWritten` if it did not.

## Worked example

User: "Migrate my 4-column lead sheet: Company Domain, Find Work Email (waterfall), Custom HTTP Slack Alert, and Greeting formula."

1. Call `whoami`, `list_templates` (`kind: "waterfall"`, `query: "email"`), and `list_integrations`.
2. Tell the user: `Company Domain` -> plain text, `Find Work Email` -> waterfall template `wf-email-1`, `Greeting` -> formula `CONCAT("Hi ", {{Find Work Email}})`, and `Custom HTTP Slack Alert` -> cannot be created by `texau-mcp` (`http_column_refused`); add it in the web app after migration.
3. Call `create_table` with `Company Domain`, then `add_column` for the waterfall and formula (auto-run off).
4. Call `add_rows` with 3 sample rows, then `test_column` on row 0 for the waterfall (`max_credits: 2`) and formula (`max_credits: 1`); each test is one paid start of the session budget.
5. Call `read_rows` to verify row 0 and hand off the Slack alert column to the web app.

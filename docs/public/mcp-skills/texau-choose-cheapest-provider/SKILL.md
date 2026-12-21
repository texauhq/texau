---
name: texau-choose-cheapest-provider
description: Compares TexAu enrichment actions by credit cost and BYOK requirements using list_actions, orders lookups cheapest-first where quality allows, estimates spend before running, and reports cost per row and per found result. Use when the user asks which enrichment provider is cheapest, how to reduce credit spend, or how to order a waterfall.
---

# Choose the cheapest enrichment provider

Tools used: `whoami`, `list_actions`, `list_integrations`, `list_templates`, `get_table_schema`, `get_credit_balance`, `add_column`, `estimate_run`, `test_column`, `run_table`, `read_rows`, `get_run_status`

## When to use

Use this skill when the user wants to pick the lowest-cost provider for an enrichment task (such as email finding, email verification, or company enrichment), compare providers on a sample, or order providers cheapest-first to minimize credits per found result.

## Before you start

- Read-only comparison (`list_actions`, `list_integrations`, `list_templates`, `get_table_schema`) works with default settings.
- `TEXAU_MCP_ENABLE_WRITES=true` is required to add columns (`add_column`), estimate (`estimate_run`), and run tests (`test_column`, `run_table`).
- `TEXAU_MCP_MAX_CREDITS_PER_RUN` (default `50`) and `TEXAU_MCP_MAX_ROWS_PER_RUN` (default `100`) cap each test or run. All of them together are held to the session budget (`TEXAU_MCP_MAX_CREDITS_PER_SESSION`, default `500`, and `TEXAU_MCP_MAX_RUNS_PER_SESSION`, default `50` starts); a staged comparison uses several starts, so check `sessionBudget` in `whoami` first. These limits still apply when `get_credit_balance` returns `metered: false` and omits the workspace balance.
- **BYOK caveat:** Actions with `requiresApiKey: true` (or `texauProvidedKey: false`) may show `creditsPerRow: 0` because they bill the user's own external API key rather than TexAu credits. Always flag BYOK cost separately so `0` credits is not mistaken for free.

## Steps

1. **Search candidate actions.** Call the `list_actions` tool with `catalog: "actions"` and a `query` for the data type (for example `"email finder"`, `"verify email"`, `"company enrich"`). Page through `nextOffset` until `null` if there are more results.

2. **Inspect full details for each candidate.** Call the `list_actions` tool with `action_id` alone for each shortlisted action. Record:
   - `creditsPerRow` (in credits, not millicredits) and `creditsPerRecord` if present
   - `chargedOnlyOnResult` (`true` means empty lookups are not charged)
   - `requiresApiKey` and `texauProvidedKey`
   - `inputs` (required vs optional) and `outputs`
   - `agentRunnable` and `agentRunnableReason` (remember the list view returns `agentRunnable: null` until `action_id` is checked)

3. **Check connected integrations and waterfall templates.**
   - Call the `list_integrations` tool so you know which `requiresApiKey: true` providers the user already connected.
   - Call the `list_templates` tool with `kind: "waterfall"` and `query` to see if a built-in waterfall matches (`providerCount`, `creditCostEstimate`, `inputs`).

4. **Present a cost comparison table and choose an order.**
   - Rank `agentRunnable: true` candidates from lowest `creditsPerRow` to highest, noting `chargedOnlyOnResult`, required inputs, and BYOK status.
   - **Bridge limit on custom waterfalls:** `add_column` (`kind: "waterfall"`) only creates a waterfall from an existing `waterfall_template_id` returned by `list_templates`; `texau-mcp` cannot compose a custom-ordered waterfall or reorder providers inside a waterfall.
   - When no waterfall template matches the cheapest-first order, offer two options:
     1. **Staged columns via `texau-mcp`**: add separate enrichment columns cheapest-first with `add_column` (`kind: "enrichment"`), run the cheapest column first, read which rows stayed empty (`read_rows`), run the second column only on those empty `row_ids`, and combine outputs with a `COALESCE` formula column (`add_column` `kind: "formula"`).
     2. **Custom waterfall in the web app**: have the user create or reorder the waterfall in the TexAu web app, then run its parent column via `run_table`.

5. **Estimate before running.** Call the `get_table_schema` tool to confirm column IDs, then call the `estimate_run` tool on the chosen column(s) for a small sample (for example 5-10 rows with `row_limit: 10`, `only_empty: true`). Report `willRun`, `credits`, `aiUsd`, and `lookups`.

6. **Run a small sample and measure hit rate.**
   - Test 1 row with the `test_column` tool (`row_offset: 0`, `max_credits`) first to confirm inputs and outputs map cleanly.
   - If the user approves a 5-10 row comparison sample, call the `run_table` tool (`row_limit` or `row_ids`, `only_empty: true`, `max_credits`), poll with `get_run_status`, and read results with `read_rows`.

7. **Report cost per row and cost per found result.**
   - Compute and display both numbers for each provider tested:
     - **Cost per row** = `credits / rowsRun` (from `estimate_run` / actual sample)
     - **Found rate** = `foundRows / rowsRun`
     - **Cost per found result** = `credits / foundRows` (or note `0 found` if none matched)
   - Recommend the cheapest provider or cheapest-first cascade that meets the user's quality bar before running the full table.

## Stop and ask the user

- Before adding columns or running a comparison sample that spends credits or bills BYOK keys.
- When the cheapest action has `requiresApiKey: true` and no matching connection appears in `list_integrations` (the user must connect the key in the web app first).
- When a candidate action returns `agentRunnable: false` (`side_effect_refused`, for example a web-scrape enricher that takes a `url` input).
- Before scaling from the sample to the full table.

## If something goes wrong

- **`over_credit_cap` / `over_row_cap`**: Reduce the sample size (`row_limit` or `row_ids`) or run in chunks within `TEXAU_MCP_MAX_CREDITS_PER_RUN` and `TEXAU_MCP_MAX_ROWS_PER_RUN`.
- **`side_effect_refused`**: The candidate action fetches a URL from the row or acts externally. Pick an `agentRunnable: true` enrichment action instead, or ask whether the user wants to run it in the web app.
- **`insufficient_credits`**: Report the workspace balance (`get_credit_balance`) and stop.
- **`invalid_arguments`**: Check that every required input from `list_actions` (`action_id`) is mapped and that `integration_id` matches the action's provider.
- **`session_budget_exceeded`**: The comparison has used this session's budget. Stop and report what was measured so far.
- **`upstream_error` with `outcomeUnknown: true`**: Do not re-run `run_table` or `test_column` immediately; check `get_run_status`, then `read_rows`. On metered workspaces also check `get_credit_balance`.

## Worked example

User: "Find the cheapest way to enrich work emails on my 80-row Leads table."

1. Call `list_actions` (`query: "email finder"`) -> finds Provider A (`1` credit/row, `chargedOnlyOnResult: true`, `agentRunnable: true`) and Provider B (`3` credits/row, `chargedOnlyOnResult: true`, `agentRunnable: true`), plus Provider C (`0` TexAu credits, `requiresApiKey: true`, not in `list_integrations`).
2. Call `list_templates` (`kind: "waterfall"`, `query: "email"`) -> no template puts Provider A before Provider B.
3. Recommend staged columns: Provider A first, then Provider B only on rows Provider A misses, plus a `COALESCE` formula column.
4. Add Provider A with `add_column` (`kind: "enrichment"`), estimate 10 rows with `estimate_run` (`credits: 10`), run 10-row sample with `run_table` (`max_credits: 10`), poll `get_run_status`, read with `read_rows`: 7 of 10 found -> charged only on results, so 7 credits: **0.7 credits/row** and **1.0 credit/found result**.
5. Run Provider B only on the 3 missing `row_ids` (`max_credits: 9`): 2 of 3 found, so 6 credits -> **2.0 credits/row** on the fallback rows and **3.0 credits/found result**, bringing total sample coverage to 9/10 at 13 credits, **1.44 credits per found email**.

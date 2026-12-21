---
name: texau-setup-mcp
description: Installs, signs into (password or API token), configures, and verifies the local texau-mcp server for a TexAu workspace. Use when the user asks to set up texau-mcp, connect Claude or Cursor or Codex to TexAu, sign in with an API token, fix not_logged_in, token_expired or api_token_invalid errors, or enable write tools.
---

# Set up texau-mcp

Tools used: `whoami`, `list_workspaces`, `list_tables`

## When to use

Use this skill when the user wants to build `texau-mcp`, sign in to a TexAu server, register the MCP server in an AI client, verify the connection, turn on write tools, or diagnose setup and auth errors.

## Before you start

- Two ways to sign in. An API token (personal access token, `txp_...`) works on any TexAu server whose operator switched API tokens on (`AGENT_ACCESS_ENABLED=true`), TexAu Cloud included: prefer it, because the server limits it to one workspace, the scopes the user picks and the columns a token may use. A password works on self-hosted TexAu (`EDITION=oss`) only, and then `texau-mcp` acts as the user with their full workspace role.
- In both cases Keep tool-call approval enabled in the AI client so the user reviews every write or run.
- Default settings are read-only:
  - `TEXAU_API_URL` (default `http://localhost:8080/api/v1`, must end in `/api/v1`)
  - `TEXAU_WORKSPACE_ID` (optional; if unset, pass `workspace_id` on each call)
  - `TEXAU_MCP_ENABLE_WRITES` (default `false`; must be exact lowercase `true` to expose write tools)
  - `TEXAU_MCP_TOKEN_FILE` (default `<user config folder>/texau/token`)
  - `TEXAU_MCP_LOG_LEVEL` (default `warn`; set `debug` to inspect stderr logs)

## Steps

1. **Build the binary.** Ask the user to run this from the root of their TexAu checkout (Go is required):
   ```sh
   make build-mcp
   ```
   Confirm the binary works with `/path/to/texau-mcp version`. The build writes to `services/backend/bin/texau-mcp`; the user can move it anywhere.

2. **Sign in.** Ask the user which way. Never ask them to paste a password or token into chat: they run `login` in their own terminal.

   **With an API token (preferred when the server has them):**
   - The user creates a token in the web app, **Settings → API tokens** (or `POST /api/v1/agent-tokens` if their web app has no such page yet), for one workspace. Suggest the fewest scopes: `tables:read` to read; add `tables:write` to edit cells, `rows:write` and `tables:write` to add or import rows, `runs:execute` to estimate and start runs (and to price writes that start paid auto-runs), `tables:build` to build tables and list templates. A full build-and-run agent needs all five. `runs:execute` can also cancel other people's runs on a table.
   - They give it to `texau-mcp` on standard input or from a file, never as an argument or environment variable. `TEXAU_API_URL` defaults to `http://localhost:8080/api/v1`, so for TexAu Cloud or any other server they set it to the server's `https://` API address (ending in `/api/v1`) for this one command, and later to the same value in the MCP config:
     ```sh
     TEXAU_API_URL=https://api.example.com/api/v1 /path/to/texau-mcp login --token < token.txt
     ```
     (`/path/to/texau-mcp login --token` alone prompts for it; `--token-file-in token.txt` reads a file.) Then they delete `token.txt`.
   - `login --token` checks the token with the server, saves it in the token file (`0600`) with the `TEXAU_API_URL` it was checked against, and prints its name, workspace, scopes and expiry. The workspace comes from the token: leave `TEXAU_WORKSPACE_ID` unset or set it to that workspace.
   - With a token, `list_integrations` is not offered, `list_actions` lists actions only (no single action, no AI models), `list_templates` lists table templates only, and enrichment, AI and waterfall columns cannot be added; text and formula columns, rows, cell edits and runs of allowed columns work, within the scopes.
   - If `login --token` says the server "does not support API tokens" or that they are "switched off", the operator must enable them (or the user signs in with a password on a self-hosted server).

   **With a password (self-hosted only):**
   ```sh
   TEXAU_API_URL=http://localhost:8080/api/v1 /path/to/texau-mcp login --email you@example.com
   ```
   - `login` prompts for the password on the terminal (never pass `--password`; the CLI rejects it).
   - It stores the session token with mode `0600` inside a `0700` directory (`~/.config/texau/token` on Linux, `~/Library/Application Support/texau/token` on macOS, `%AppData%\texau\token` on Windows).
   - If the server is on another machine, `TEXAU_API_URL` must use `https://`: texau-mcp refuses to send a password or token over plain `http://` to another machine (`insecure_transport`) unless `TEXAU_MCP_ALLOW_INSECURE_HTTP=true`, which only belongs on a trusted network.
   - If the user sets `TEXAU_MCP_TOKEN_FILE`, they must set the exact same path in their AI client config too.

3. **Connect the MCP client.** Use only the formats documented in `docs/public/mcp.md`:
   - **Claude Code:**
     ```sh
     claude mcp add texau \
       -e TEXAU_API_URL=http://localhost:8080/api/v1 \
       -e TEXAU_WORKSPACE_ID=<your-workspace-id> \
       -- /path/to/texau-mcp serve
     ```
     For a server that is not on this computer, pass the same `TEXAU_API_URL` as at login: `claude mcp add texau -e TEXAU_API_URL=https://api.example.com/api/v1 -- /path/to/texau-mcp serve` (each `-e` goes after the name and before `--`). Verify registration with `claude mcp list`. Leave out `-e TEXAU_WORKSPACE_ID=...` if the user does not know their workspace ID yet.
   - **Claude Desktop, Cursor, and other MCP apps using `mcpServers` JSON:**
     ```json
     {
       "mcpServers": {
         "texau": {
           "command": "/path/to/texau-mcp",
           "args": ["serve"],
           "env": {
             "TEXAU_API_URL": "http://localhost:8080/api/v1",
             "TEXAU_WORKSPACE_ID": "<your-workspace-id>"
           }
         }
       }
     }
     ```
   - **Clients with another config format (such as Codex):** `docs/public/mcp.md` does not ship a client-specific snippet for non-JSON configs. Tell the user to register the same stdio command (`/path/to/texau-mcp serve`) and environment variables using their client's MCP documentation.
   - Never put a password or token in the MCP config file because `texau-mcp` reads the token from the token file.

4. **Verify the connection and pick a workspace.**
   - Call the `whoami` tool first. It works even before a workspace is chosen and never returns the token. `authKind` says `session` or `api_token`; with a token, `apiToken` lists its `scopes` and `expiresAt`.
   - Confirm `user`, `apiHost`, `writesEnabled`, `optIns`, `importDir` (the import folder's own name only), `maxCreditsPerRun`, `maxRowsPerRun`, and `sessionBudget` (credits and paid starts used and left in this `texau-mcp` process).
   - If `workspace` is `null`, call the `list_workspaces` tool, show the user their workspace IDs and roles, and have them set `TEXAU_WORKSPACE_ID` (or pass `workspace_id` per call).
   - Call the `list_tables` tool to confirm the workspace is readable.

5. **Turn on writes deliberately (only when needed).**
   - Keep `TEXAU_MCP_ENABLE_WRITES` off while testing read access.
   - When the user is ready to edit cells, build tables, or start runs, add `TEXAU_MCP_ENABLE_WRITES=true` (exact lowercase `true`; `1` or `TRUE` leaves it off) to the client's MCP `env`, then restart the MCP server in the client.
   - Call the `whoami` tool again to verify `writesEnabled: true`.
   - Mention optional caps only if relevant: `TEXAU_MCP_MAX_CREDITS_PER_RUN` (default `50`, per call), `TEXAU_MCP_MAX_ROWS_PER_RUN` (default `100`, max `1000`, per call), `TEXAU_MCP_MAX_CREDITS_PER_SESSION` (default `500`; `0` turns off every run the agent starts, it is not "unlimited"), `TEXAU_MCP_MAX_RUNS_PER_SESSION` (default `50` paid starts), and `TEXAU_MCP_IMPORT_DIR` (absolute path to a dedicated import folder; refused if it is `/`, the home folder, a folder holding it, or the home folder's `Downloads`, `Desktop` or `Documents`, and it should never be any folder the browser saves to).
   - The session budget lives in the `texau-mcp` process: restarting the MCP server resets it, and a second AI app has its own.
   - Do not enable `TEXAU_MCP_ALLOW_AUTO_RUN` or `TEXAU_MCP_ALLOW_SIDE_EFFECT_ACTIONS` during initial setup; both expand what the agent can spend or send outside TexAu. A column left with auto-run on keeps spending on every later edit, schedule and webhook row, outside every `texau-mcp` cap.

6. **Sign out when finished (optional).** Remind the user that signing out in the web app does not delete the local token file; run `/path/to/texau-mcp logout` to end the session and remove the file. `logout` does not revoke an API token: revoke it in **Settings → API tokens**. A token cannot be renewed: before it expires, create a new one, run `login --token` with it, and revoke the old one.

## Stop and ask the user

- Before asking the user to enable `TEXAU_MCP_ENABLE_WRITES=true`, confirm they want the assistant to modify tables and start runs in that workspace.
- Before suggesting `TEXAU_MCP_ALLOW_AUTO_RUN=true` or `TEXAU_MCP_ALLOW_SIDE_EFFECT_ACTIONS=true`, explain the risk (unconfirmed credit spend or sending row data to third-party services) and get explicit approval.
- Never ask the user to paste a password, session token, or API key into chat.

## If something goes wrong

- **`not_logged_in`**: No token file exists, permissions are too open, or the sign-in was made for another `TEXAU_API_URL` ("made for another server"). Have the user run `texau-mcp login` with the same `TEXAU_API_URL` and `TEXAU_MCP_TOKEN_FILE` as the MCP config, or run `chmod 600` on the token file if the error says it is readable by group or other.
- **`insecure_transport`**: `TEXAU_API_URL` is plain `http://` to another machine, so nothing was sent. Use the server's `https://` address in both the login command and the MCP config.
- **`api_token_invalid`**: The API token expired or was revoked, its owner lost access, the workspace became read-only, or tokens were switched off. Do not retry: the user creates a new token in **Settings → API tokens** and runs `texau-mcp login --token`.
- **`insufficient_scope`** or **`route_not_allowed`**: The token lacks a scope, or the tool needs a route tokens cannot use. Do not retry; suggest a token with the scope, or a password sign-in on a self-hosted server.
- **`rate_limited`**, **`run_limit`**, **`table_busy`**, **`service_unavailable`**: Wait `retryAfterSeconds` before the next call; never retry in a loop. If the result has `partial: true`, part of the call landed: follow its message (for example write the values into the created `rowIds` with `update_cells`) instead of repeating the call.
- **`token_expired`**: The session expired, was logged out, or the password changed. Have the user run `texau-mcp login` again; restarting the AI client is not required.
- **`forbidden`**: The user is not a member of `TEXAU_WORKSPACE_ID`, their role is too low (writes require `EDITOR` or higher), or the workspace is read-only. Call the `list_workspaces` tool to check IDs and roles.
- **`not_found`**: The workspace ID is wrong or not visible to this account. Call the `list_workspaces` tool and update `TEXAU_WORKSPACE_ID`.
- **`invalid_arguments`**: Usually means neither `workspace_id` nor `TEXAU_WORKSPACE_ID` is set, or a UUID is malformed.
- **JSON-RPC `-32602` on a write tool**: Write tools are not registered because `TEXAU_MCP_ENABLE_WRITES` is not exact `true`, or the client did not restart the MCP server after changing `env`.
- **Server fails to start**: Check `TEXAU_API_URL` ends in `/api/v1`, `TEXAU_MCP_MAX_CREDITS_PER_RUN` is a positive number, `TEXAU_MCP_MAX_ROWS_PER_RUN` is an integer from `1` to `1000`, `TEXAU_MCP_MAX_CREDITS_PER_SESSION` is a number of `0` or more, `TEXAU_MCP_MAX_RUNS_PER_SESSION` is an integer from `1` to `10000`, and `TEXAU_MCP_IMPORT_DIR` (if set) is an existing absolute folder that is not `/`, the home folder, a folder holding it, or the home folder's `Downloads`, `Desktop` or `Documents`. Set `TEXAU_MCP_LOG_LEVEL=debug` to inspect stderr logs.

## Worked example

User: "Connect Claude Code to my local TexAu and let me test read-only access."

1. User builds and signs in:
   ```sh
   make build-mcp
   TEXAU_API_URL=http://localhost:8080/api/v1 ./services/backend/bin/texau-mcp login --email you@example.com
   claude mcp add texau -e TEXAU_API_URL=http://localhost:8080/api/v1 -- /abs/path/to/texau-mcp serve
   ```
2. Assistant calls `whoami` -> sees `user.email: "you@example.com"`, `writesEnabled: false`, `workspace: null`.
3. Assistant calls `list_workspaces` -> returns workspace `11111111-1111-4111-8111-111111111111` (`Sales Ops`, role `OWNER`).
4. Assistant calls `list_tables` with `workspace_id: "11111111-1111-4111-8111-111111111111"` -> returns 4 tables.
5. Assistant reports that read-only access is working and shows the `-e TEXAU_WORKSPACE_ID=...` and `-e TEXAU_MCP_ENABLE_WRITES=true` flags to add when the user is ready for writes.

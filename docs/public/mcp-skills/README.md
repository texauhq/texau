# Agent skills for texau-mcp

These seven agent skills teach an AI assistant (Claude Code, Claude Desktop, Cursor, Codex, and other MCP clients) how to work safely and accurately with [`texau-mcp`](../mcp.md). Each skill is written against the real tools, environment variables, caps, and error codes of `texau-mcp`.

## Skills

| Skill | What it does |
|---|---|
| [`texau-setup-mcp`](./texau-setup-mcp/SKILL.md) | Build `texau-mcp`, sign in with a password or an API token, configure an MCP client, verify with `whoami`, turn on writes deliberately, and troubleshoot auth or startup errors. |
| [`texau-run-safely`](./texau-run-safely/SKILL.md) | Check credits, schema, auto-run and schedule notes, estimate cost, test on one row, start capped runs, poll status, and handle refusals or unknown outcomes. |
| [`texau-personalize-rows`](./texau-personalize-rows/SKILL.md) | Read rows, draft personalized text directly in the assistant (0 TexAu credits), and write results back in small batches without triggering auto-runs. |
| [`texau-migrate-template`](./texau-migrate-template/SKILL.md) | Rebuild a table from another tool or CSV using templates, action mapping, column creation, row import, one-row testing, and an honest list of unmappable columns. |
| [`texau-build-http-column`](./texau-build-http-column/SKILL.md) | Guided hand-off for HTTP API columns (which `texau-mcp` cannot create or run): prepare a paste-ready spec without secrets, then verify the column and test downstream columns. |
| [`texau-choose-cheapest-provider`](./texau-choose-cheapest-provider/SKILL.md) | Compare enrichment actions by credit cost and BYOK status, run cheapest-first, estimate before running, and report cost per row and per found result. |
| [`texau-build-integration`](./texau-build-integration/SKILL.md) | Build, validate, test, export and import integration bundles without handling raw API keys. |

## Install in Claude Code

Copy one or all skill folders into your personal skills folder (`~/.claude/skills/`) or into a project's `.claude/skills/` folder:

```sh
# Install all seven skills for your user
mkdir -p ~/.claude/skills
cp -r docs/public/mcp-skills/texau-* ~/.claude/skills/

# Or install a single skill into the current project
mkdir -p .claude/skills
cp -r docs/public/mcp-skills/texau-run-safely .claude/skills/
```

Each folder contains a `SKILL.md` file with `name` and `description` frontmatter so Claude Code loads it automatically when relevant.

## Use them as MCP prompts

`texau-mcp` serves the same seven skills as MCP prompts (`prompts/list`, `prompts/get`), so an MCP app that shows prompts can use them without copying files. See [The skills as MCP prompts](../mcp.md#the-skills-as-mcp-prompts). After you change a skill here, run `go generate ./mcpbridge` in `services/backend` to refresh the copy the binary embeds.

## Use with other MCP clients

Other clients (Claude Desktop, Cursor, Codex, and similar tools) can load the same `SKILL.md` files as project rules, custom instructions, or system prompt snippets. Strip the YAML frontmatter if your client expects plain Markdown.

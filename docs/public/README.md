# TexAu V3 Documentation

Welcome to the public documentation for **TexAu V3**: the AI-powered spreadsheet and workflow automation platform.

---

## Documentation Map

### Getting Started & Self-Hosting
- **[Getting Started](./getting-started.md)**: Clone, start, and run your first template.
- **[Templates](./templates.md)**: Every active template with the keys and inputs it needs.
- **[Troubleshooting](./troubleshooting.md)**: Fixes for ports, memory, migrations, storage and keys.
- **[What is TexAu](./what-is-texau.md)**: Product overview, core concepts, and capabilities.
- **[Self-Hosting Guide](./self-hosting.md)**: Run TexAu (`EDITION=oss`) on your own infrastructure with Docker Compose.
- **[Self-Hosted CRM OAuth Setup](./self-hosting-crm-oauth.md)**: Register OAuth apps and configure callbacks for self-hosted installs.
- **[Connect an AI agent (texau-mcp, preview)](./mcp.md)**: Let Claude Code or another MCP app read your tables and, if you allow it, edit cells and start capped runs.
- **[Agent skills for texau-mcp](./mcp-skills/README.md)**: Seven skills for setup, safe runs, personalization in the assistant (0 TexAu credits), table migration, HTTP column hand-off, provider selection, and integration bundles.
- **[Telemetry & Audit Log](./telemetry.md)**: Zero-telemetry default and opt-in observability configuration.
- **[Third-Party Licenses](./third-party-licenses.md)**: Open-source and third-party license inventory (AGPL-3.0-only).

### Developers & Open-Source Contributors
- **[Developer & Contributor Hub](./developers/README.md)**: Local dev setup, contribution map, database migration rules, and PR quality gates.
- **[System Architecture](./architecture/system-architecture.md)**: End-to-end architecture of the Next.js frontend, Go backend, Go workflow engine, and self-hosted configuration (with editable diagrams).
- **[Building Integrations](./developers/building-integrations.md)**: Add native HTTP/REST integrations, OAuth2 & CRM sync, Composio toolkits, and native AI providers.
- **[Extending Engines, Formulas & Functions](./developers/plugins-engines-and-functions.md)**: Extend column engines, formula functions, custom functions, webhook presets, and Redis Lua scripts.
- **[Authoring Templates](./developers/authoring-templates.md)**: Author, validate, and test reusable Table and Waterfall templates.
- **[API Reference](./api/API_REFERENCE.md)**: REST endpoints, provider webhooks, gRPC services, SSE, and RabbitMQ events.

## Roadmap

- MCP: a local preview for self-hosted installs exists today ([texau-mcp](./mcp.md)). A remote MCP server with OAuth sign-in for TexAu Cloud is planned.
- An in-app builder for action configuration.
- A TLS server install guide.

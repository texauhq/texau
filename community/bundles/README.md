# Community Integration Bundles

This directory holds community-contributed `texau.integration-bundle` (v1) JSON files for packages, actions, and waterfall templates.

Every pull request touching `community/bundles/*.json` is automatically validated in CI by the same Go validator (`services/backend/pkg/bundlevalidator`) used by TexAu instances and `tools.texau.com`.

## File Naming

Name your file `<packageKey>.texau-bundle.json` using kebab-case (for example, `example-acme.texau-bundle.json`).

## Authoring a Bundle

You can build a bundle in three ways:

1. **Public Tools Site (`tools.texau.com`):** Use Package Studio, Action Studio, and Waterfall Studio to draft, test with an ephemeral key, and download a `*.texau-bundle.json`.
2. **In-App Builder:** Platform admins can author and export bundles from **Settings > Integrations > Builder**.
3. **AI Agent / CLI (`texau-mcp`):** Follow the `texau-build-integration` skill (`docs/public/mcp-skills/texau-build-integration/`) or author JSON directly against the schema in `services/backend/pkg/bundlevalidator`.

## Local Validation Before Opening a PR

Run the bundle validator CLI from `services/backend`:

```bash
cd services/backend
go run ./cmd/texau-mcp bundle validate ../../community/bundles/<your-bundle>.texau-bundle.json
```

A valid bundle prints JSON with `"valid": true` and exits with code `0`.

## Security & Review Checklist

All submitted bundles must satisfy:

- **HTTPS & `allowedHosts`:** Every `testConfig.endpoint`, `actionConfig.url`, `iconUrl`, and `documentationUrl` must use `https://` with a public DNS hostname matching `package.allowedHosts`. No raw IPs, `localhost`, `.local`, `.internal`, or overly broad wildcards (`*.com`, `*.workers.dev`, `*.ngrok.io`, etc.).
- **No embedded secrets:** Never commit real API keys, bearer tokens, or cookies. Always use template placeholders such as `{{api_key}}`.
- **Mandatory `/me` auth validator:** Packages using `api_key`, `bearer_token`, or `basic` auth must define `testConfig.endpoint` and `testConfig.method` on an allowed host.
- **API actions only:** Portable bundles only allow `"type": "api"`.
- **Safe metadata & bounds:** No HTML/script tags, Unicode bidi override characters, prompt-injection directives, forbidden HTTP headers, unsafe transform functions, or excessive retry/polling/JSONPath limits.

## Importing a Community Bundle

Self-hosted and platform admins can dry-run and import any bundle via the CLI:

```bash
# Dry-run preview (shows create/update/skip diff and outbound hosts)
texau-mcp bundle import community/bundles/example-acme.texau-bundle.json

# Apply import
texau-mcp bundle import community/bundles/example-acme.texau-bundle.json --apply
```

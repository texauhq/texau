# Third-party licences

TexAu is AGPL-3.0-only (see [LICENSE](../../LICENSE)). This page records the licences of the packages it is built from, and the few that need attention. It was last checked on 2026-12-18.

## Go services (`services/backend`, `services/workflow`)

The 117 third-party modules compiled into the two binaries are under MIT or ISC (53), Apache-2.0 (49), BSD (14) and MPL-2.0 (1, `github.com/hashicorp/golang-lru/v2`). All of these can be combined with AGPL-3.0.

## Web app (`web/`, runtime packages)

About 688 packages. Most are MIT, Apache-2.0, ISC or BSD. Others that can be combined with AGPL-3.0:
- BlueOak-1.0.0, 0BSD, Unlicense, CC0, MIT-0, WTFPL (`opener`, dual-licensed with MIT)
- MPL-2.0 (`lightningcss`, `@vercel/analytics`)
- LGPL-3.0 (`@img/sharp-libvips-*`, loaded as a shared library by `sharp`)
- CC-BY-4.0 (the `caniuse-lite` data)
- SIL Open Font License (the `geist` font)

Packages that need attention:

| Package | Licence | How TexAu handles it |
|---|---|---|
| `ag-grid-enterprise`, `ag-charts-enterprise` | Commercial | Used only when `NEXT_PUBLIC_AG_GRID_LICENSE` holds a key you bought from AG Grid. A build without a key replaces the package with a stub (`web/apps/app/lib/gridAliases.ts`). `web/scripts/v3/check-oss-bundle.mjs` fails such a build if Enterprise code appears in it. The open-source build uses the MIT-licensed AG Grid Community grid. |
| `@sentry/cli` | Functional Source License 1.1 (MIT after two years) | A build-time tool pulled in by `@sentry/nextjs` to upload source maps. It is not part of the running app, and nothing calls it unless Sentry is configured. |

## Checking again

```sh
cd web && pnpm licenses list --prod
```

For Go, list the modules with `go list -deps -f '{{with .Module}}{{.Path}}{{end}}' ./...` in each service, and read each module's licence file in `go env GOMODCACHE`.

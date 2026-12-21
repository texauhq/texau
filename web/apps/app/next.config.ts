import path from "node:path";
import { fileURLToPath } from "node:url";
import { withToolbar } from "@repo/feature-flags/lib/toolbar";
import { config, withAnalyzer } from "@repo/next-config";
import { withLogging, withSentry } from "@repo/observability/next-config";
import type { NextConfig } from "next";
import { authAliases } from "./lib/authAliases";
import { hasHostedSource, standaloneConfig } from "./lib/buildOutput";
import { buildCsp } from "./lib/csp";
import { edition } from "./lib/edition";
import { gridAliases } from "./lib/gridAliases";

// Keep package-level environment checks in sync with the installed edition.
if (!hasHostedSource) {
  process.env.NEXT_PUBLIC_TEXAU_EDITION = 'oss';
}

const repoRoot = path.resolve(
  path.dirname(fileURLToPath(import.meta.url)),
  "../.."
);

const aliasEntries = Object.entries({
  ...authAliases(edition()),
  ...gridAliases(process.env.NEXT_PUBLIC_AG_GRID_LICENSE),
});
const appDir = path.dirname(fileURLToPath(import.meta.url));
// Webpack matches a filesystem-absolute path. Turbopack 16.0.10 resolves
// resolveAlias targets from the app directory, and a leading `/` is a
// server-relative import ("not implemented yet"). Express the same absolute
// file as a path relative to apps/app.
const resolveAlias = Object.fromEntries(
  aliasEntries.map(([key, value]) => [key, path.resolve(repoRoot, value)])
);
const turbopackAlias = Object.fromEntries(
  aliasEntries.map(([key, value]) => {
    const relative = path
      .relative(appDir, path.resolve(repoRoot, value))
      .split(path.sep)
      .join("/");
    return [key, relative.startsWith(".") ? relative : `./${relative}`];
  })
);

const cspDirectives = buildCsp({
  edition: edition(),
  apiUrl: process.env.NEXT_PUBLIC_API_URL,
  assetsUrl: process.env.NEXT_PUBLIC_ASSETS_URL,
  legacyAssetsUrl: process.env.NEXT_PUBLIC_LEGACY_ASSETS_URL,
  storageUrl: process.env.NEXT_PUBLIC_STORAGE_URL,
  billingApiUrl: process.env.NEXT_PUBLIC_BILLING_API_URL,
  richApiUrl: process.env.NEXT_PUBLIC_RICHAPI_URL,
  clerkPublishableKey: process.env.NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY,
  posthog: Boolean(process.env.NEXT_PUBLIC_POSTHOG_KEY),
  sentry: Boolean(process.env.NEXT_PUBLIC_SENTRY_DSN),
  growthbook: Boolean(
    process.env.NEXT_PUBLIC_GROWTHBOOK_API_HOST &&
      process.env.NEXT_PUBLIC_GROWTHBOOK_CLIENT_KEY
  ),
});

const oss = edition() === "oss";

const appConfig: NextConfig = {
  ...config,
  ...standaloneConfig(process.env),
  // The shared config names Clerk so hosted image optimization and import
  // optimization keep working. Those strings are serialized into
  // required-server-files.json, which the oss bundle check scans. Drop them
  // only for oss; hosted keeps the shared object.
  ...(oss
    ? {
        images: {
          ...config.images,
          remotePatterns: (config.images?.remotePatterns ?? []).filter(
            (pattern) =>
              !("hostname" in pattern && pattern.hostname.includes("clerk"))
          ),
        },
        experimental: {
          ...config.experimental,
          optimizePackageImports: (
            config.experimental?.optimizePackageImports ?? []
          ).filter((name) => !name.includes("@clerk/")),
        },
      }
    : {}),
  compiler: {
    ...(config.compiler ?? {}),
    removeConsole: {
      exclude: ["error", "warn"],
    },
  },
  turbopack: {
    ...config.turbopack,
    // Pin the root only when aliases point outside apps/app. Hosted stays
    // on Next's inferred root.
    ...(aliasEntries.length > 0 ? { root: repoRoot } : {}),
    resolveAlias: turbopackAlias,
  },
  webpack(webpackConfig, options) {
    const resolved = config.webpack
      ? config.webpack(webpackConfig, options)
      : webpackConfig;
    const entries = Object.entries(resolveAlias);
    if (entries.length === 0) {
      return resolved;
    }
    resolved.resolve ??= {};
    const current = resolved.resolve.alias;
    const alias =
      current && typeof current === "object" && !Array.isArray(current)
        ? current
        : {};
    resolved.resolve.alias = alias;
    for (const [key, value] of entries) {
      alias[`${key}$`] = value;
    }
    return resolved;
  },
  // biome-ignore lint/suspicious/useAwait: headers is async
  async headers() {
    return [
      {
        // CSP on all routes
        source: "/(.*)",
        headers: [
          {
            key: "Content-Security-Policy",
            value: cspDirectives,
          },
        ],
      },
      {
        // Cache-Control: no-store on authenticated routes (everything except public auth pages, Next.js internals, and static assets)
        // Note: /api/* is intentionally included so new API routes default to no-store; individual handlers can override if needed.
        source: "/((?!sign-in|sign-up|invite|select-workspace|about-you|_next|favicon|apple-icon|icon\\.|opengraph-image|robots\\.txt|sitemap|ingest).*)",
        headers: [
          {
            key: "Cache-Control",
            value: "no-store, no-cache, must-revalidate, proxy-revalidate",
          },
        ],
      },
    ];
  },
};

let nextConfig: NextConfig = withToolbar(withLogging(appConfig));

if (process.env.VERCEL) {
  nextConfig = withSentry(nextConfig);
}

if (process.env.ANALYZE === "true") {
  nextConfig = withAnalyzer(nextConfig);
}

export default nextConfig;

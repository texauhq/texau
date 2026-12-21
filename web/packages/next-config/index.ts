import withBundleAnalyzer from "@next/bundle-analyzer";
import type { NextConfig } from "next";

const otelRegex = /@opentelemetry\/instrumentation/;

type RemotePattern = NonNullable<
  NonNullable<NextConfig["images"]>["remotePatterns"]
>[number];

// Hosted defaults. Unset env vars must leave this list unchanged.
const hostedRemotePatterns: RemotePattern[] = [
  {
    protocol: "https",
    hostname: "img.clerk.com",
  },
  {
    protocol: "https",
    hostname: "logos-api.apistemic.com",
  },
  {
    protocol: "https",
    hostname: "cdn.brandfetch.io",
  },
  {
    protocol: "https",
    hostname: "assets-of-v2.s3.amazonaws.com",
    port: "",
    pathname: "/platforms/logos/**",
  },
  {
    protocol: "https",
    hostname: "texau-v3-public-assets.s3.us-east-1.amazonaws.com",
  },
];

function assetHostPattern(value: string | undefined): RemotePattern | undefined {
  if (!value) {
    return undefined;
  }
  let parsed: URL;
  try {
    parsed = new URL(value);
  } catch {
    return undefined;
  }
  if (parsed.protocol !== "https:" && parsed.protocol !== "http:") {
    return undefined;
  }
  return {
    protocol: parsed.protocol === "http:" ? "http" : "https",
    hostname: parsed.hostname,
    ...(parsed.port ? { port: parsed.port } : {}),
    pathname: "/**",
  };
}

function remotePatterns(): RemotePattern[] {
  const extras = [
    assetHostPattern(process.env.NEXT_PUBLIC_ASSETS_URL),
    assetHostPattern(process.env.NEXT_PUBLIC_LEGACY_ASSETS_URL),
  ].filter((pattern): pattern is RemotePattern => pattern !== undefined);
  if (extras.length === 0) {
    return hostedRemotePatterns;
  }
  const seen = new Set(
    hostedRemotePatterns.map(
      (pattern) =>
        `${pattern.protocol ?? ""}|${pattern.hostname}|${"port" in pattern ? (pattern.port ?? "") : ""}`
    )
  );
  const added = extras.filter((pattern) => {
    const key = `${pattern.protocol ?? ""}|${pattern.hostname}|${pattern.port ?? ""}`;
    if (seen.has(key)) {
      return false;
    }
    seen.add(key);
    return true;
  });
  return added.length === 0 ? hostedRemotePatterns : [...hostedRemotePatterns, ...added];
}

export function posthogRewrites(env: {
  NEXT_PUBLIC_TEXAU_EDITION?: string;
  NEXT_PUBLIC_POSTHOG_KEY?: string;
  NEXT_PUBLIC_POSTHOG_HOST?: string;
}): { source: string; destination: string }[] {
  // Hosted always keeps the rewrites. The key is optional in hosted env
  // validation, so gating hosted on the key would drop them for a deploy
  // that has not set it. Oss relays /ingest only when the key is set.
  if (env.NEXT_PUBLIC_TEXAU_EDITION === 'oss' && !env.NEXT_PUBLIC_POSTHOG_KEY) {
    return [];
  }
  const posthogHost =
    env.NEXT_PUBLIC_POSTHOG_HOST ?? 'https://us.i.posthog.com';
  const posthogAssetsHost = posthogHost.replace(
    '.i.posthog.com',
    '-assets.i.posthog.com'
  );
  return [
    {
      source: '/ingest/static/:path*',
      destination: `${posthogAssetsHost}/static/:path*`,
    },
    {
      source: '/ingest/:path*',
      destination: `${posthogHost}/:path*`,
    },
    {
      source: '/ingest/decide',
      destination: `${posthogHost}/decide`,
    },
  ];
}

export const config: NextConfig = {
  images: {
    formats: ["image/avif", "image/webp"],
    remotePatterns: remotePatterns(),
  },

  // Experimental features for performance optimization
  experimental: {
    // Optimize package imports for better tree-shaking
    optimizePackageImports: [
      "lucide-react",
      "@repo/design-system",
      "date-fns",
      "lodash",
      // AG Grid packages - enable selective module loading
      "ag-grid-community",
      "ag-grid-enterprise",
      "ag-grid-react",
      // Clerk packages
      "@clerk/nextjs",
      "@clerk/shared",
      // Radix UI primitives
      "@radix-ui/react-dialog",
      "@radix-ui/react-dropdown-menu",
      "@radix-ui/react-popover",
      "@radix-ui/react-select",
      "@radix-ui/react-tooltip",
      // PostHog
      "posthog-js",
      // Sentry
      "@sentry/nextjs",
      "@sentry/react",
    ],
  },

  // biome-ignore lint/suspicious/useAwait: rewrites is async
  async rewrites() {
    return posthogRewrites({
      NEXT_PUBLIC_TEXAU_EDITION: process.env.NEXT_PUBLIC_TEXAU_EDITION,
      NEXT_PUBLIC_POSTHOG_KEY: process.env.NEXT_PUBLIC_POSTHOG_KEY,
      NEXT_PUBLIC_POSTHOG_HOST: process.env.NEXT_PUBLIC_POSTHOG_HOST,
    });
  },

  webpack(config) {
    config.ignoreWarnings = [{ module: otelRegex }];

    return config;
  },

  // This is required to support PostHog trailing slash API requests
  skipTrailingSlashRedirect: true,

  // Fix for require-in-the-middle version mismatch with Sentry/OpenTelemetry
  serverExternalPackages: ["require-in-the-middle"],

  // Next.js 16 builds with Turbopack by default. The empty config keeps
  // the webpack hook (OpenTelemetry warning filter) from failing that build.
  turbopack: {},
};

export const withAnalyzer = (sourceConfig: NextConfig): NextConfig =>
  withBundleAnalyzer()(sourceConfig as any) as NextConfig;

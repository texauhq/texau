import { z } from 'zod';
import type { Edition } from './edition';

const capabilitiesSchema = z.object({
  edition: z.enum(['hosted', 'oss']),
  auth: z.object({ provider: z.enum(['clerk', 'local']) }),
  billingEnabled: z.boolean(),
  copilotEnabled: z.boolean(),
  richApiRequired: z.boolean(),
  emailEnabled: z.boolean(),
  // Older servers do not send it; they accept sign-ups.
  allowSignup: z.boolean().default(true),
  // Older servers do not send it; builds without a version report 'dev'.
  version: z.string().default('dev'),
  // Older servers do not send it; personal access tokens stay hidden.
  agentAccessEnabled: z.boolean().default(false),
  // Providers with a key in the server environment. Older servers omit it.
  aiProviders: z.array(z.string()).default([]),
  integrations: z.object({
    hubspot: z.boolean(),
    pipedrive: z.boolean(),
    gohighlevel: z.boolean(),
  }),
  services: z.object({
    storage: z.boolean(),
    email: z.boolean(),
    analytics: z.boolean(),
    featureFlags: z.boolean(),
    tracing: z.boolean(),
  }),
});

export type Capabilities = {
  edition: Edition;
  auth: { provider: 'clerk' | 'local' };
  billingEnabled: boolean;
  copilotEnabled: boolean;
  richApiRequired: boolean;
  emailEnabled: boolean;
  allowSignup: boolean;
  version: string;
  agentAccessEnabled: boolean;
  aiProviders: string[];
  integrations: { hubspot: boolean; pipedrive: boolean; gohighlevel: boolean };
  services: {
    storage: boolean;
    email: boolean;
    analytics: boolean;
    featureFlags: boolean;
    tracing: boolean;
  };
};

export type CapabilitiesSource = 'backend' | 'default';

export function defaultCapabilities(edition: Edition): Capabilities {
  const hosted = edition === 'hosted';
  return {
    edition,
    auth: { provider: hosted ? 'clerk' : 'local' },
    billingEnabled: hosted,
    copilotEnabled: hosted,
    richApiRequired: !hosted,
    emailEnabled: hosted,
    allowSignup: true,
    version: 'dev',
    agentAccessEnabled: false,
    aiProviders: [],
    integrations: { hubspot: hosted, pipedrive: hosted, gohighlevel: hosted },
    services: {
      storage: hosted,
      email: hosted,
      analytics: hosted,
      featureFlags: hosted,
      tracing: hosted,
    },
  };
}

// Extra keys are dropped. Any missing or mistyped field gives null.
export function parseCapabilities(raw: unknown): Capabilities | null {
  const result = capabilitiesSchema.safeParse(raw);
  return result.success ? result.data : null;
}

export function configUrl(base: string | undefined): string | null {
  if (!base) {
    return null;
  }
  return `${base.endsWith('/') ? base.slice(0, -1) : base}/config`;
}

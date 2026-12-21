import type { Capabilities, CapabilitiesSource } from './capabilities';

export type FrontendServices = {
  sentry: boolean;
  posthog: boolean;
  growthbook: boolean;
  knock: boolean;
  arcjet: boolean;
  betterstack: boolean;
  agGridEnterprise: boolean;
};

export type SetupRow = {
  id: string;
  group: 'Server' | 'Backend services' | 'Integrations' | 'Frontend services';
  label: string;
  on: boolean;
  note: string;
};

// Presence only. The list never receives a value.
// Do not call keys() here: a bad observability env throws and 500s this
// page. An unset NEXT_PUBLIC_SENTRY_ENABLED means 'true', same as the schema.
export function frontendServices(): FrontendServices {
  return {
    sentry:
      (process.env.NEXT_PUBLIC_SENTRY_ENABLED ?? 'true') === 'true' &&
      Boolean(process.env.NEXT_PUBLIC_SENTRY_DSN),
    posthog: Boolean(process.env.NEXT_PUBLIC_POSTHOG_KEY),
    growthbook: Boolean(
      process.env.NEXT_PUBLIC_GROWTHBOOK_API_HOST &&
        process.env.NEXT_PUBLIC_GROWTHBOOK_CLIENT_KEY
    ),
    knock: Boolean(
      process.env.NEXT_PUBLIC_KNOCK_API_KEY &&
        process.env.NEXT_PUBLIC_KNOCK_FEED_CHANNEL_ID
    ),
    arcjet: Boolean(process.env.ARCJET_KEY),
    betterstack: Boolean(
      process.env.BETTERSTACK_API_KEY ||
        process.env.NEXT_PUBLIC_BETTER_STACK_SOURCE_TOKEN
    ),
    agGridEnterprise: Boolean(process.env.NEXT_PUBLIC_AG_GRID_LICENSE),
  };
}

const CONFIG_OFF_NOTE = 'Could not read /config. Showing defaults.';
const COMMUNITY_GRID_NOTE =
  'Community grid. Paste, copy and Run rows menus are limited.';

function authNote(
  provider: 'clerk' | 'local',
  buildAuth: 'clerk' | 'local'
): string {
  if (provider !== buildAuth) {
    return `The backend says ${provider} but this build uses ${buildAuth}. Rebuild with the matching NEXT_PUBLIC_TEXAU_EDITION.`;
  }
  return provider === 'local' ? 'Email and password on this server' : 'Clerk';
}

function row(
  id: string,
  group: SetupRow['group'],
  label: string,
  on: boolean,
  note = ''
): SetupRow {
  return { id, group, label, on, note };
}

// Top-level /config fields are Server. Nested services, integrations and
// frontend keys each get their own group, in that order.
export function setupRows(
  caps: Capabilities,
  source: CapabilitiesSource,
  fe: FrontendServices,
  buildAuth: 'clerk' | 'local'
): SetupRow[] {
  const configOn = source === 'backend';
  return [
    row(
      'config',
      'Server',
      'Backend config',
      configOn,
      configOn ? '' : CONFIG_OFF_NOTE
    ),
    row(
      'auth',
      'Server',
      'Sign-in',
      caps.auth.provider === buildAuth,
      authNote(caps.auth.provider, buildAuth)
    ),
    row('billing', 'Server', 'Billing', caps.billingEnabled),
    row('richapi', 'Server', 'RichAPI key required', caps.richApiRequired),
    row('email', 'Server', 'Email', caps.emailEnabled),
    row(
      'services.storage',
      'Backend services',
      'Storage',
      caps.services.storage
    ),
    row(
      'services.email',
      'Backend services',
      'Email service',
      caps.services.email
    ),
    row(
      'services.analytics',
      'Backend services',
      'Analytics',
      caps.services.analytics
    ),
    row(
      'services.featureFlags',
      'Backend services',
      'Feature flags',
      caps.services.featureFlags
    ),
    row(
      'services.tracing',
      'Backend services',
      'Tracing',
      caps.services.tracing
    ),
    row(
      'integrations.hubspot',
      'Integrations',
      'HubSpot',
      caps.integrations.hubspot
    ),
    row(
      'integrations.pipedrive',
      'Integrations',
      'Pipedrive',
      caps.integrations.pipedrive
    ),
    row(
      'integrations.gohighlevel',
      'Integrations',
      'GoHighLevel',
      caps.integrations.gohighlevel
    ),
    row('sentry', 'Frontend services', 'Sentry', fe.sentry),
    row('posthog', 'Frontend services', 'PostHog', fe.posthog),
    row('growthbook', 'Frontend services', 'GrowthBook', fe.growthbook),
    row('knock', 'Frontend services', 'Knock', fe.knock),
    row('arcjet', 'Frontend services', 'Arcjet', fe.arcjet),
    row('betterstack', 'Frontend services', 'Better Stack', fe.betterstack),
    row(
      'agGridEnterprise',
      'Frontend services',
      'AG Grid Enterprise',
      fe.agGridEnterprise,
      fe.agGridEnterprise ? '' : COMMUNITY_GRID_NOTE
    ),
  ];
}

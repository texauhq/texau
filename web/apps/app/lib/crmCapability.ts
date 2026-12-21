import type { Capabilities } from './capabilities';

type CrmName = keyof Capabilities['integrations'];

// OAuth CRM packages whose client id and secret the server operator supplies.
const CRM_BY_PACKAGE_KEY: Record<string, CrmName> = {
  HubspotPackage: 'hubspot',
  GoHighLeve1Package: 'gohighlevel',
};

// The capability flag for an OAuth provider, or null when the provider is not
// one that needs operator-supplied OAuth credentials.
export function crmCapabilityKey(
  packageKey: string,
  authType: string | undefined
): CrmName | null {
  if (authType !== 'oauth2') {
    return null;
  }
  return CRM_BY_PACKAGE_KEY[packageKey] ?? null;
}

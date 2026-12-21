import { getCapabilities } from '@/lib/capabilities.server';
import { notFound } from 'next/navigation';
import { ApiTokensPanel } from './ApiTokensPanel';

// Personal access tokens. The page exists only when the backend reports
// agentAccessEnabled in GET /api/v1/config; otherwise it is the app's 404,
// the same as the backend's /agent-tokens routes when the feature is off.
// An unreachable config endpoint gives the defaults, which keep it off.
export default async function ApiTokensPage() {
  const { capabilities } = await getCapabilities();
  if (!capabilities.agentAccessEnabled) {
    notFound();
  }
  return <ApiTokensPanel />;
}

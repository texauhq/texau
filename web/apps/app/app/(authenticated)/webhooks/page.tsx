import { isV3, V3_COOKIE, V3_FORCE_COOKIE } from '@/lib/v3';
import { cookies } from 'next/headers';
import { redirect } from 'next/navigation';

export const metadata = {
  title: 'Webhooks',
  description: 'Send webhooks to your users.',
};

const WebhooksPage = async () => {
  const jar = await cookies();
  const on = isV3({
    flag: jar.get(V3_COOKIE)?.value,
    force: jar.get(V3_FORCE_COOKIE)?.value,
  });
  // Flag off keeps the disabled path. The sidebar link stays on the settings list.
  redirect(on ? '/settings/webhooks' : '/workbooks');
};

export default WebhooksPage;

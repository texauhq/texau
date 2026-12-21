import { getCapabilities } from '@/lib/capabilities.server';
import { authProvider, edition } from '@/lib/edition';
import { frontendServices, setupRows } from '@/lib/setupStatus';
import { notFound } from 'next/navigation';
import { SetupList } from './SetupList';

export default async function SetupPage() {
  if (edition() !== 'oss') {
    notFound();
  }
  const { capabilities, source } = await getCapabilities();
  return (
    <SetupList
      version={capabilities.version}
      rows={setupRows(capabilities, source, frontendServices(), authProvider())}
    />
  );
}

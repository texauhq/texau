'use client';

import { selectCurrentUser } from '@/store/selectors';
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from '@repo/design-system/components/ui/alert';
import { Button } from '@repo/design-system/components/ui/button';
import { ShieldAlert } from 'lucide-react';
import Link from 'next/link';
import { useSelector } from 'react-redux';
import { InAppBuilderWorkspace } from './components/InAppBuilderWorkspace';

export default function IntegrationBuilderPage() {
  const user = useSelector(selectCurrentUser);
  const isPlatformAdmin = user?.isPlatformAdmin === true;

  if (!isPlatformAdmin) {
    return (
      <div className="space-y-4 py-6">
        <Alert variant="destructive">
          <ShieldAlert className="h-4 w-4" />
          <AlertTitle>Access restricted</AlertTitle>
          <AlertDescription>
            The Integration &amp; Action Builder is available to platform
            administrators only.
          </AlertDescription>
        </Alert>
        <Button variant="outline" size="sm" asChild>
          <Link href="/settings/integrations">Back to Integrations</Link>
        </Button>
      </div>
    );
  }

  return <InAppBuilderWorkspace />;
}

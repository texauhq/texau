'use client';

import TexAuLoader from './TexAuLoader';
import { Button } from '@repo/design-system/components/ui/button';

type MaintenanceScreenProps = {
  title?: string;
  message?: string;
  statusUrl?: string;
};

export function MaintenanceScreen({
  title = 'We’ll be back soon',
  message = 'TexAu is temporarily unavailable while we perform scheduled maintenance.',
  statusUrl,
}: MaintenanceScreenProps) {
  return (
    <div className="min-h-svh w-full bg-background">
      <div className="mx-auto flex min-h-svh w-full max-w-2xl flex-col items-center justify-center gap-6 px-6 text-center">
        <TexAuLoader size={72} />

        <div className="space-y-2">
          <h1 className="text-balance text-2xl font-semibold tracking-tight text-foreground sm:text-3xl">
            {title}
          </h1>
          <p className="text-pretty text-sm text-muted-foreground sm:text-base">{message}</p>
        </div>

        <div className="flex flex-wrap items-center justify-center gap-3">
          <Button type="button" variant="secondary" onClick={() => window.location.reload()}>
            Refresh
          </Button>
          {statusUrl ? (
            <Button asChild type="button" variant="outline">
              <a href={statusUrl} target="_blank" rel="noreferrer">
                View status
              </a>
            </Button>
          ) : null}
        </div>
      </div>
    </div>
  );
}


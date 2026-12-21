'use client';

import { UpdateNotice } from '@/app/(authenticated)/components/v3/UpdateBanner';
import { useUpdateStatus } from '@/hooks/useUpdateStatus';
import { bareVersion } from '@/lib/updates';

export function VersionLine({ version }: { readonly version: string }) {
  const { status } = useUpdateStatus();
  return (
    <>
      <p className="text-muted-foreground text-sm">
        Version {bareVersion(version)}
      </p>
      {status?.updateAvailable ? (
        <div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-foreground text-sm">
          <UpdateNotice status={status} />
        </div>
      ) : null}
    </>
  );
}

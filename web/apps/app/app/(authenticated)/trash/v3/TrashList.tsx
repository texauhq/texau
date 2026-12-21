'use client';

import { useRole } from '@/hooks/useRole';
import { isNotAvailable, purgeLabel } from '@/lib/wave4Format';
import {
  useRestoreTableMutation,
  useRestoreWorkbookMutation,
  useTrashQuery,
  type TrashItem,
} from '@/store/api/wave4Api';
import { selectActiveWorkspaceId } from '@/store/selectors';
import { RecordDetails } from '@/app/(authenticated)/components/v3/RecordDetails';
import { PageContainer } from '@/app/(authenticated)/components/v3/PageContainer';
import { Button } from '@repo/design-system/components/ui/button';
import { EmptyState } from '@repo/design-system/components/ui/empty-state';
import { Skeleton } from '@repo/design-system/components/ui/skeleton';
import { toast } from '@repo/design-system/components/ui/sonner';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@repo/design-system/components/ui/table';
import { Trash2 } from 'lucide-react';
import { useSelector } from 'react-redux';

function RestoreButton({ item, workspaceId, days }: {
  item: TrashItem;
  workspaceId: string;
  days: number;
}) {
  const [restoreWorkbook, { isLoading: busyWb }] = useRestoreWorkbookMutation();
  const [restoreTable, { isLoading: busyTb }] = useRestoreTableMutation();
  async function restore() {
    const run = item.type === 'workbook' ? restoreWorkbook : restoreTable;
    try {
      await run({ workspaceId, id: item.id }).unwrap();
      toast.success(`Restored ${item.name}.`);
    } catch {
      toast.error(`Could not restore ${item.name}. It may be past ${days} days.`);
    }
  }

  return (
    <Button variant="outline" size="sm" disabled={busyWb || busyTb} onClick={restore}>
      Restore
    </Button>
  );
}

export function TrashList() {
  const workspaceId = useSelector(selectActiveWorkspaceId);
  const { can } = useRole();
  const admin = can('admin');
  const { data, error, isLoading, isError, refetch } = useTrashQuery(workspaceId ?? '', {
    skip: !workspaceId,
    refetchOnMountOrArgChange: true,
  });
  const items = data?.items ?? [];
  const days = data?.retentionDays ?? 30;

  return (
    <PageContainer title="Trash" subtitle={<>Deleted workbooks and tables stay here for {days} days.
          {admin ? '' : ' Ask an admin to restore something.'}</>}>
      <div role="region" aria-label="Deleted items" aria-busy={isLoading}>
        {isNotAvailable(error) ? (
          <EmptyState
            variant="panel"
            icon={Trash2}
            title="Trash is not available on this server yet."
            description="Check back after the next server update."
          />
        ) : isError ? (
          <EmptyState
            variant="inline"
            title="Could not load the trash"
            description="Nothing was changed. Try again."
            action={{ label: 'Try again', onClick: () => refetch() }}
          />
        ) : isLoading ? (
          <div className="flex flex-col gap-3">
            {[0, 1, 2].map((i) => (
              <Skeleton key={i} className="h-9 w-full" />
            ))}
          </div>
        ) : items.length === 0 ? (
          <EmptyState
            variant="panel"
            icon={Trash2}
            title="Trash is empty"
            description="Deleted workbooks and tables show up here."
          />
        ) : (
          <div className="overflow-hidden rounded-md border border-[var(--border)]">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Name</TableHead>
                  <TableHead className="hidden lg:table-cell">Type</TableHead>
                  <TableHead className="hidden lg:table-cell">Deleted</TableHead>
                  <TableHead className="hidden lg:table-cell">Purge</TableHead>
                  {admin ? <TableHead className="lg:w-28">Actions</TableHead> : null}
                </TableRow>
              </TableHeader>
              <TableBody>
                {items.map((item) => (
                  <TableRow key={`${item.type}-${item.id}`} className="h-12">
                    <TableCell className="whitespace-normal wrap-anywhere">
                      <span className="font-medium">{item.name}</span>
                      <p className="text-xs text-muted-foreground">
                        {item.type === 'workbook'
                          ? `${item.tableCount ?? 0} ${item.tableCount === 1 ? 'table' : 'tables'}`
                          : item.workbookName
                            ? `In ${item.workbookName}`
                            : ''}
                      </p>
                      <p className="text-xs text-muted-foreground lg:hidden">{purgeLabel(item.purgeAt)}</p>
                      <RecordDetails>
                        <div>Type: {item.type === 'workbook' ? 'Workbook' : 'Table'}</div>
                        <div>Deleted: {new Date(item.deletedAt).toLocaleDateString()}</div>
                        <div>Purge date: {new Date(item.purgeAt).toLocaleDateString()}</div>
                      </RecordDetails>
                    </TableCell>
                    <TableCell className="hidden lg:table-cell">
                      {item.type === 'workbook' ? 'Workbook' : 'Table'}
                    </TableCell>
                    <TableCell className="hidden lg:table-cell">
                      {new Date(item.deletedAt).toLocaleDateString()}
                    </TableCell>
                    <TableCell className="hidden lg:table-cell">{purgeLabel(item.purgeAt)}</TableCell>
                    {admin ? (
                      <TableCell>
                        {workspaceId && <RestoreButton item={item} workspaceId={workspaceId} days={days} />}
                      </TableCell>
                    ) : null}
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </div>
    </PageContainer>
  );
}

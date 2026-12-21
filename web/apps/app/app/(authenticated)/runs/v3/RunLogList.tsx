'use client';

import { runErrorText } from '@/lib/cells';
import { useBillingEnabled, useCapabilities } from '@/providers/CapabilitiesProvider';
import { formatDuration, isNotAvailable, isUuid, personName } from '@/lib/wave4Format';
import { useTablesApi } from '@/services/tablesApi';
import { editedLabel } from '../../workbooks/v3/editedLabel';
import { useRunLogQuery, type RunLogEntry } from '@/store/api/wave4Api';
import { selectActiveWorkspaceId } from '@/store/selectors';
import { RecordDetails } from '@/app/(authenticated)/components/v3/RecordDetails';
import { PageContainer } from '@/app/(authenticated)/components/v3/PageContainer';
import {
  groupTablesByWorkbook,
  type TableEntry,
} from '@/app/(authenticated)/components/v3/TablePicker';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Button } from '@repo/design-system/components/ui/button';
import { EmptyState } from '@repo/design-system/components/ui/empty-state';
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectTrigger,
  SelectValue,
} from '@repo/design-system/components/ui/select';
import { Skeleton } from '@repo/design-system/components/ui/skeleton';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@repo/design-system/components/ui/table';
import { History } from 'lucide-react';
import Link from 'next/link';
import { useSearchParams } from 'next/navigation';
import { useEffect, useState } from 'react';
import { useSelector } from 'react-redux';

const PAGE_SIZE = 20;
const NUM = new Intl.NumberFormat('en-US');
const ALL_FILTER_VALUE = 'all';

const STATUS = {
  running: { label: 'Running', variant: 'running' },
  completed: { label: 'Completed', variant: 'success' },
  failed: { label: 'Failed', variant: 'destructive' },
  cancelled: { label: 'Stopped', variant: 'warning' },
} as const satisfies Record<RunLogEntry['status'], { label: string; variant: string }>;

export function StatusPill({ status }: { status: RunLogEntry['status'] }) {
  const { label, variant } = STATUS[status] ?? STATUS.completed;
  return <Badge variant={variant}>{label}</Badge>;
}

export function RunLogList() {
  const workspaceId = useSelector(selectActiveWorkspaceId);
  const billing = useBillingEnabled();
  const { richApiRequired } = useCapabilities();
  const params = useSearchParams();
  const [page, setPage] = useState(1);
  const initialTable = params.get('tableId') ?? '';
  // A hand-edited ?tableId that is not a uuid would only earn a 400.
  const [tableId, setTableId] = useState(isUuid(initialTable) ? initialTable : '');
  const [userId, setUserId] = useState('');
  const { getTables, isAuthReady } = useTablesApi();
  const [tableOptions, setTableOptions] = useState<TableEntry[]>([]);
  useEffect(() => {
    if (!isAuthReady) return;
    let live = true;
    getTables({ page: 1, limit: 100 })
      .then(
        (res) =>
          live &&
          setTableOptions(
            (res.data ?? []).map((t) => ({
              id: t.id,
              name: t.name,
              workbookId: t.workbookId,
              workbookName: t.workbookName,
              workbookOrder: t.workbookOrder,
            }))
          )
      )
      .catch(() => undefined);
    return () => {
      live = false;
    };
  }, [isAuthReady, getTables]);
  const [running, setRunning] = useState(false);
  const { data, error, isLoading, isFetching, isError, refetch } = useRunLogQuery(
    {
      workspaceId: workspaceId ?? '',
      tableId: tableId || undefined,
      userId: userId || undefined,
      page,
      limit: PAGE_SIZE,
    },
    { skip: !workspaceId, pollingInterval: running ? 5000 : 0 }
  );
  const rows = data?.data ?? [];
  const anyRunning = rows.some((r) => r.status === 'running');
  useEffect(() => setRunning(anyRunning), [anyRunning]);
  const pagination = data?.pagination;
  const filtered = Boolean(tableId || userId);

  // Tables come from the tables API; users from the runs already loaded.
  const tablesById = new Map<string, TableEntry>(tableOptions.map((t) => [t.id, t]));
  const users = new Map<string, string>();
  for (const run of rows) {
    if (!run.tableDeleted && !tablesById.has(run.tableId)) {
      tablesById.set(run.tableId, { id: run.tableId, name: run.tableName });
    }
    if (run.user) users.set(run.user.id, personName(run.user));
  }
  if (tableId && !tablesById.has(tableId)) {
    tablesById.set(tableId, { id: tableId, name: 'Selected table' });
  }
  if (userId && !users.has(userId)) users.set(userId, 'Selected user');

  const tableGroups = groupTablesByWorkbook(Array.from(tablesById.values()));
  const selectedTable = tableId ? tablesById.get(tableId) : undefined;
  const selectedTableWorkbook = selectedTable?.workbookName?.trim();
  const selectedTableLabel = selectedTable
    ? selectedTableWorkbook
      ? `${selectedTableWorkbook} / ${selectedTable.name}`
      : selectedTable.name
    : undefined;

  return (
    <PageContainer title="Run log" subtitle={<>Every run in this workspace, newest first.</>}>
      <div className="flex flex-wrap items-center gap-2">
        <Select
          value={tableId || ALL_FILTER_VALUE}
          onValueChange={(value) => {
            setTableId(value === ALL_FILTER_VALUE ? '' : value);
            setPage(1);
          }}
        >
          <SelectTrigger aria-label="Filter by table" title={selectedTableLabel} className="h-9 w-full sm:w-[220px]">
            <SelectValue>{selectedTableLabel ?? 'All tables'}</SelectValue>
          </SelectTrigger>
          <SelectContent>
            <SelectItem value={ALL_FILTER_VALUE}>All tables</SelectItem>
            {tableGroups.map((group) => (
              <SelectGroup key={group.key}>
                <SelectLabel>{group.name}</SelectLabel>
                {group.tables.map((t) => (
                  <SelectItem key={t.id} value={t.id}>
                    {t.name}
                  </SelectItem>
                ))}
              </SelectGroup>
            ))}
          </SelectContent>
        </Select>
        <Select
          value={userId || ALL_FILTER_VALUE}
          onValueChange={(value) => {
            setUserId(value === ALL_FILTER_VALUE ? '' : value);
            setPage(1);
          }}
        >
          <SelectTrigger aria-label="Filter by user" className="h-9 w-full sm:w-[180px]">
            <SelectValue placeholder="All users" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value={ALL_FILTER_VALUE}>All users</SelectItem>
            {[...users].map(([id, name]) => (
              <SelectItem key={id} value={id}>
                {name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      <div role="region" aria-label="Runs" aria-busy={isLoading || isFetching}
        className={isFetching && !isLoading ? 'opacity-60 transition-opacity' : undefined}
      >
        {isNotAvailable(error) ? (
          <EmptyState
            variant="panel"
            icon={History}
            title="Run history is not available on this server yet."
            description="Your runs still work."
          />
        ) : isError ? (
          <EmptyState
            variant="inline"
            title="Could not load the run log"
            description="Nothing was changed. Try again."
            action={{ label: 'Try again', onClick: () => refetch() }}
          />
        ) : isLoading ? (
          <div className="flex flex-col gap-3">
            {[0, 1, 2, 3].map((i) => (
              <Skeleton key={i} className="h-9 w-full" />
            ))}
          </div>
        ) : rows.length === 0 ? (
          <EmptyState
            variant={filtered ? 'inline' : 'panel'}
            icon={History}
            title={filtered ? 'No runs match' : 'No runs yet'}
            description={
              filtered
                ? 'Try another table or user.'
                : 'Runs show up here after you run a column.'
            }
          />
        ) : (
          <div className="overflow-hidden rounded-md border border-[var(--border)]">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Table</TableHead>
                  <TableHead className="hidden xl:table-cell">Who</TableHead>
                  <TableHead className="hidden xl:table-cell">Started</TableHead>
                  <TableHead className="hidden xl:table-cell">Duration</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead className="hidden text-right tabular-nums xl:table-cell">Rows</TableHead>
                  <TableHead className="hidden text-right tabular-nums xl:table-cell">Found</TableHead>
                  <TableHead className="hidden text-right tabular-nums xl:table-cell">Not found</TableHead>
                  <TableHead className="hidden text-right tabular-nums xl:table-cell">Failed</TableHead>
                  {billing ? (
                    <TableHead className="hidden text-right tabular-nums xl:table-cell">Credits</TableHead>
                  ) : null}
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((run) => (
                  <TableRow key={run.id} className="h-12">
                    <TableCell className="whitespace-normal wrap-anywhere">
                      {run.tableDeleted ? (
                        <span className="text-muted-foreground">
                          {run.tableName} (deleted)
                        </span>
                      ) : (
                        <Link
                          href={`/workbooks/open/${run.tableId}`}
                          className="font-medium underline-offset-2 hover:underline"
                        >
                          {run.tableName}
                        </Link>
                      )}
                      {(run.columns ?? []).length > 0 ? (
                        <p className="text-xs text-muted-foreground">
                          {(run.columns ?? []).map((c) => c.name).join(', ')}
                        </p>
                      ) : null}
                      {run.status === 'failed' && run.errorMessage ? (
                        <p className="mt-1 text-xs text-destructive">{runErrorText(run.errorMessage, richApiRequired)}</p>
                      ) : null}
                      <RecordDetails className="xl:hidden">
                        <div>Who: {personName(run.user)}</div>
                        <div>Started: {editedLabel(run.startedAt, new Date())}</div>
                        <div>Duration: {formatDuration(run.startedAt, run.completedAt) || '—'}</div>
                        <div>Rows: {NUM.format(run.rows)}</div>
                        <div>Found: {NUM.format(run.found)}</div>
                        <div>Not found: {NUM.format(run.notFound)}</div>
                        <div>Failed: {NUM.format(run.failed)}</div>
                        {billing ? <div>Credits: {NUM.format(run.creditsUsed)}</div> : null}
                      </RecordDetails>
                    </TableCell>
                    <TableCell className="hidden whitespace-normal wrap-anywhere xl:table-cell">{personName(run.user)}</TableCell>
                    <TableCell className="hidden xl:table-cell">
                      {editedLabel(run.startedAt, new Date())}
                    </TableCell>
                    <TableCell className="hidden xl:table-cell">
                      {formatDuration(run.startedAt, run.completedAt) || '—'}
                    </TableCell>
                    <TableCell className="align-top xl:align-middle"><StatusPill status={run.status} /></TableCell>
                    <TableCell className="hidden text-right tabular-nums xl:table-cell">{NUM.format(run.rows)}</TableCell>
                    <TableCell className="hidden text-right tabular-nums xl:table-cell">{NUM.format(run.found)}</TableCell>
                    <TableCell className="hidden text-right tabular-nums xl:table-cell">{NUM.format(run.notFound)}</TableCell>
                    <TableCell className="hidden text-right tabular-nums xl:table-cell">{NUM.format(run.failed)}</TableCell>
                    {billing ? (
                      <TableCell className="hidden text-right tabular-nums xl:table-cell">
                        {NUM.format(run.creditsUsed)}
                      </TableCell>
                    ) : null}
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </div>
      {pagination && pagination.totalPages > 1 ? (
        <div className="flex flex-wrap items-center gap-2 text-sm">
          <Button
            variant="outline"
            size="sm"
            disabled={page <= 1}
            onClick={() => setPage(page - 1)}
          >
            Previous
          </Button>
          <span className="text-muted-foreground">
            Page {pagination.page} of {pagination.totalPages}
          </span>
          <Button
            variant="outline"
            size="sm"
            disabled={page >= pagination.totalPages}
            onClick={() => setPage(page + 1)}
          >
            Next
          </Button>
        </div>
      ) : null}
    </PageContainer>
  );
}

'use client';

import type { CreateColumnRequest, TableColumn, WebhookAuth } from '@/services/types';
import { useWebhooksApi } from '@/services/webhooksApi';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { toast } from '@repo/design-system/components/ui/sonner';
import { Textarea } from '@repo/design-system/components/ui/textarea';
import { ChevronRight, Loader2 } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import {
  calculateColumnOrder,
  detectValueType,
  generateColumnName,
} from '../../../MenuModalBody/WebhooksModal/webhookMappingUtils';

type Props = {
  /** Name the new table will be given, shown in the hint text. */
  tableName: string;
  /**
   * Deferred table creation: creates the table (only) when the user saves and returns its id.
   * Same callback the CRM/Lead Search flows use, so nothing is created until this point.
   */
  resolveTableId: () => Promise<string | null>;
  /**
   * Fires with the new table id after the table, its columns, and the webhook are all created.
   * The created webhook's config id is passed through so the destination table can auto-open the
   * Edit Incoming Webhook view (which shows the webhook URL) instead of dropping the user on a bare
   * table with no idea where the URL is. `runInfo` is unused here (CRM/Lead Search only) but kept so
   * this matches the shared `onDataSourceSuccess` signature.
   */
  onSuccess: (
    tableId?: string,
    runInfo?: { columnId: string; jobId: string },
    webhookConfigId?: string,
  ) => void;
  /** Return to Guided Setup's main option list without creating anything. */
  onBack: () => void;
};

const DEFAULT_AUTH: WebhookAuth = { type: 'none' };

/** A row in the header → column-name editor. `key` is the JSON top-level key (also the jsonPath). */
type HeaderRow = { key: string; columnName: string; value: unknown };

/** Single-letter type badge matching JSONTreeView (T/N/B/O/A). */
const typeIndicator = (value: unknown): string => {
  if (Array.isArray(value)) return 'A';
  if (value === null || value === undefined) return 'T';
  switch (typeof value) {
    case 'number':
      return 'N';
    case 'boolean':
      return 'B';
    case 'object':
      return 'O';
    default:
      return 'T';
  }
};

/** Compact preview of a sample value, mirroring JSONTreeView's inline value display. */
const valuePreview = (value: unknown): string => {
  if (value === null) return 'null';
  if (value === undefined) return '';
  if (Array.isArray(value)) return `[${value.length}]`;
  if (typeof value === 'object') return `{${Object.keys(value as object).length}}`;
  const str = String(value);
  return str.length > 40 ? `${str.slice(0, 40)}…` : str;
};

/**
 * Guided "Import from Webhook" — the table-less variant of WebhookConfigView.
 *
 * Because no table exists yet, we can't map JSON fields onto existing columns. Instead the user
 * pastes a sample payload and we pre-fill one column per top-level key, named after the key
 * (editable). On save we create the table, then those columns, then the incoming webhook with the
 * resulting body mapping — so cancelling never leaves behind an unwanted empty table.
 */
export function GuidedWebhookFlow({ tableName, resolveTableId, onSuccess, onBack }: Props) {
  const { createColumn, deleteColumn, getWorkspaceTable } = useWorkspaceTablesApi();
  const { createWebhook } = useWebhooksApi();

  const [jsonInput, setJsonInput] = useState('');
  const [parsedJson, setParsedJson] = useState<Record<string, unknown> | null>(null);
  const [jsonError, setJsonError] = useState<string | null>(null);
  // Column-name overrides keyed by JSON key; absent keys fall back to the key itself.
  const [nameOverrides, setNameOverrides] = useState<Record<string, string>>({});
  const [isSaving, setIsSaving] = useState(false);

  // Parse the sample payload; only a plain object (not an array/primitive) yields mappable headers.
  useEffect(() => {
    if (!jsonInput.trim()) {
      setParsedJson(null);
      setJsonError(null);
      return;
    }
    try {
      const parsed = JSON.parse(jsonInput);
      if (parsed === null || typeof parsed !== 'object' || Array.isArray(parsed)) {
        setParsedJson(null);
        setJsonError('Provide a JSON object like {"firstName": "John", "email": "john@example.com"}');
        return;
      }
      setParsedJson(parsed as Record<string, unknown>);
      setJsonError(null);
    } catch {
      setParsedJson(null);
      setJsonError('Invalid JSON format');
    }
  }, [jsonInput]);

  // One row per top-level key, defaulting the column name to the key (user-editable).
  const headerRows = useMemo<HeaderRow[]>(() => {
    if (!parsedJson) return [];
    return Object.keys(parsedJson).map((key) => ({
      key,
      columnName: nameOverrides[key] ?? key,
      value: parsedJson[key],
    }));
  }, [parsedJson, nameOverrides]);

  const canProceed =
    !isSaving &&
    headerRows.length > 0 &&
    headerRows.every((row) => row.columnName.trim().length > 0);

  const handleCreate = async () => {
    if (!parsedJson || headerRows.length === 0) {
      toast.error('Add a sample JSON payload with at least one field');
      return;
    }
    if (headerRows.some((row) => row.columnName.trim().length === 0)) {
      toast.error('Every field needs a column name');
      return;
    }

    setIsSaving(true);
    try {
      const tableId = await resolveTableId();
      if (!tableId) {
        setIsSaving(false);
        return;
      }

      // The table is created with its backend defaults (a starter column + row); the row keeps it
      // from being a 0-row table (which makes the live view refetch rows non-stop). We remove the
      // stray default column below, but first seed the uniqueness/order tracking with it so a
      // header named like the default column doesn't produce a duplicate columnName.
      let defaultColumns: TableColumn[] = [];
      try {
        const existing = await getWorkspaceTable(tableId);
        defaultColumns = existing.data.columns ?? [];
      } catch {
        // Non-fatal: fall back to deduping within just this batch of headers.
      }

      // Create one column per header, tracking created columns so names stay unique and ordered.
      const createdColumns: TableColumn[] = [...defaultColumns];
      const bodyMapping: Record<string, string> = {};
      for (const row of headerRows) {
        const displayName = row.columnName.trim();
        const columnData: CreateColumnRequest = {
          columnName: generateColumnName(displayName, createdColumns),
          displayName,
          columnType: 'static',
          dataType: detectValueType(row.value),
          columnOrder: calculateColumnOrder(createdColumns),
        };
        const res = await createColumn(tableId, columnData);
        createdColumns.push(res.data);
        bodyMapping[row.key] = `{{${res.data.id}}}`;
      }

      // Drop the backend's stray default column now that the real header columns exist (deleting
      // the only column can fail, so this must run after ours are created). The starter row stays,
      // so the table still isn't empty. Best-effort — a failure just leaves the extra column.
      for (const col of defaultColumns) {
        try {
          await deleteColumn(tableId, col.id);
        } catch {
          // Leave the column in place if the API rejects the delete.
        }
      }

      const webhookRes = await createWebhook({
        tableInstanceId: tableId,
        type: 'INCOMING',
        auth: DEFAULT_AUTH,
        event: { event_type: 'insert_row' },
        bodyMapping,
        examplePayload: parsedJson,
        isActive: true,
        columnOrder: 0,
      });

      toast.success('Webhook created successfully');
      // Navigate to the new table (also unmounts this component, so no post-unmount setState) and
      // pass the webhook id so the table auto-opens the Edit Incoming Webhook view, surfacing the
      // webhook URL the user needs to start sending events.
      onSuccess(tableId, undefined, webhookRes?.data?.id);
    } catch (error) {
      console.error('[GuidedWebhookFlow] Failed to create webhook:', error);
      // API errors are auto-toasted by the API client; re-enable the form so the user can retry.
      setIsSaving(false);
    }
  };

  return (
    <div className="flex min-h-0 flex-1 flex-col animate-in fade-in-0 slide-in-from-right-4 duration-200">
      <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto p-4">
        <p className="text-xs text-muted-foreground">
          Paste a sample payload to set up &ldquo;{tableName}&rdquo;. We&rsquo;ll create one column per
          field — rename them below if you like. The table is created only when you save.
        </p>

        <div className="flex flex-col gap-2">
          <label className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">
            Sample JSON payload
          </label>
          <div className="flex flex-col rounded-lg border shadow-sm" style={{ borderColor: 'var(--border)', backgroundColor: 'var(--background)' }}>
            <Textarea
              value={jsonInput}
              onChange={(e) => setJsonInput(e.target.value)}
              placeholder='{"firstName": "John", "lastName": "Doe", "email": "john@example.com"}'
              className="resize-none border-0 font-mono text-sm"
              style={{ color: 'var(--foreground)', height: '120px' }}
              disabled={isSaving}
            />
          </div>
          {jsonError ? <p className="text-sm text-destructive">{jsonError}</p> : null}
        </div>

        {headerRows.length > 0 ? (
          <div className="flex min-h-0 flex-1 flex-col gap-2">
            <label className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">
              Fields → Columns
            </label>
            <div
              className="min-h-0 flex-1 space-y-0.5 overflow-y-auto rounded-lg border p-2"
              style={{ borderColor: 'var(--border)', backgroundColor: 'var(--background)' }}
            >
              {headerRows.map((row) => {
                const preview = valuePreview(row.value);
                return (
                  <div key={row.key} className="flex items-center gap-2 rounded px-2 py-1.5 hover:bg-muted">
                    <span className="w-4 shrink-0 text-center text-sm font-medium" style={{ color: 'var(--muted-foreground)' }}>
                      {typeIndicator(row.value)}
                    </span>
                    <div className="flex min-w-0 flex-1 items-center gap-2">
                      <span className="truncate text-sm" style={{ color: 'var(--foreground)' }} title={row.key}>
                        {row.key}
                      </span>
                      {preview ? (
                        <span className="truncate text-sm" style={{ color: 'var(--muted-foreground)' }}>
                          {preview}
                        </span>
                      ) : null}
                    </div>
                    <ChevronRight className="h-4 w-4 shrink-0" style={{ color: 'var(--muted-foreground)' }} />
                    <Input
                      value={row.columnName}
                      onChange={(e) =>
                        setNameOverrides((prev) => ({ ...prev, [row.key]: e.target.value }))
                      }
                      placeholder="Column name"
                      className="h-8 w-[42%] shrink-0 text-sm"
                      style={{ borderColor: 'var(--border)' }}
                      disabled={isSaving}
                    />
                  </div>
                );
              })}
            </div>
          </div>
        ) : null}
      </div>

      <div className="flex shrink-0 items-center justify-between gap-2 border-t bg-background px-4 py-3">
        <Button size="sm" variant="outline" onClick={onBack} disabled={isSaving} className="h-8 px-4 text-sm">
          Back
        </Button>
        <Button
          size="sm"
          onClick={handleCreate}
          disabled={!canProceed}
          className="h-8 gap-1 px-4 text-sm"
        >
          {isSaving ? (
            <>
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
              Creating…
            </>
          ) : (
            <>
              Create webhook
              <ChevronRight className="h-3.5 w-3.5" />
            </>
          )}
        </Button>
      </div>
    </div>
  );
}

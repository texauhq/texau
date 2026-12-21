'use client';

import {
  type CrmSyncConfig,
  type CrmSyncConflictPolicy,
  type CrmSyncDirection,
  type CrmSyncFieldMapping,
  type CrmSyncObjectType,
  useCrmSyncApi,
} from '@/services/crmSyncApi';
import { type IntegrationConnection, useIntegrationsApi } from '@/services/integrationsApi';
import type { TableColumn } from '@/services/types';
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from '@repo/design-system/components/ui/alert-dialog';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@repo/design-system/components/ui/select';
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetTitle,
} from '@repo/design-system/components/ui/sheet';
import { toast } from '@repo/design-system/components/ui/sonner';
import { Switch } from '@repo/design-system/components/ui/switch';
import { Loader2, Plus, RefreshCw, Trash2, X } from 'lucide-react';
import Link from 'next/link';
import { useCallback, useEffect, useMemo, useState } from 'react';

export interface HubSpotSyncDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  workspaceId: string | undefined;
  tableId: string;
  tableName?: string;
  workbookName?: string;
  columns: readonly TableColumn[];
}

const OBJECT_TYPE_OPTIONS: ReadonlyArray<{ value: CrmSyncObjectType; label: string }> = [
  { value: 'contacts', label: 'Contacts' },
  { value: 'companies', label: 'Companies' },
  { value: 'deals', label: 'Deals' },
];

const DIRECTION_OPTIONS: ReadonlyArray<{ value: CrmSyncDirection; label: string }> = [
  { value: 'inbound', label: 'Inbound (HubSpot -> Table)' },
  { value: 'outbound', label: 'Outbound (Table -> HubSpot)' },
  { value: 'bidirectional', label: 'Bidirectional (Two-way)' },
];

const CONFLICT_POLICY_OPTIONS: ReadonlyArray<{ value: CrmSyncConflictPolicy; label: string }> = [
  { value: 'crm_wins', label: 'HubSpot wins' },
  { value: 'texau_wins', label: 'TexAu wins' },
  { value: 'last_write_wins', label: 'Most recently updated wins' },
];

function isHubSpotConnection(conn: IntegrationConnection): boolean {
  const pkg = conn.packageKey?.toLowerCase() ?? '';
  const name = conn.providerName?.toLowerCase() ?? '';
  return pkg.includes('hubspot') || name.includes('hubspot');
}

function formatLastSynced(iso?: string | null): string {
  if (!iso) return 'Never synced';
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return 'Never synced';
  return date.toLocaleString('en-US', {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
}

export function HubSpotSyncDrawer({
  open,
  onOpenChange,
  workspaceId,
  tableId,
  tableName,
  workbookName,
  columns,
}: HubSpotSyncDrawerProps) {
  const { listConnections, isAuthReady: isIntegrationsReady } = useIntegrationsApi();
  const {
    getTableSync,
    createTableSync,
    updateTableSync,
    deleteTableSync,
    runTableSync,
    isAuthReady: isSyncReady,
  } = useCrmSyncApi();

  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [syncingNow, setSyncingNow] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [confirmRemoval, setConfirmRemoval] = useState(false);
  const [connectionLoadFailed, setConnectionLoadFailed] = useState(false);
  const [reloadConnections, setReloadConnections] = useState(0);

  const [connections, setConnections] = useState<IntegrationConnection[]>([]);
  const [existingConfig, setExistingConfig] = useState<CrmSyncConfig | null>(null);

  // Form state (note: portal_id is derived server-side from connectionId and never edited here)
  const [connectionId, setConnectionId] = useState('');
  const [objectType, setObjectType] = useState<CrmSyncObjectType>('contacts');
  const [direction, setDirection] = useState<CrmSyncDirection>('bidirectional');
  const [conflictPolicy, setConflictPolicy] = useState<CrmSyncConflictPolicy>('last_write_wins');
  const [isActive, setIsActive] = useState(true);
  const [fieldMappings, setFieldMappings] = useState<CrmSyncFieldMapping[]>([
    { tableColumnId: '', crmProperty: '' },
  ]);

  const hubSpotConnections = useMemo(
    () => connections.filter(isHubSpotConnection),
    [connections]
  );

  const applyConfigToForm = useCallback((cfg: CrmSyncConfig | null, avail: IntegrationConnection[]) => {
    setExistingConfig(cfg);
    if (cfg) {
      setConnectionId(cfg.connectionId);
      setObjectType(cfg.objectType);
      setDirection(cfg.direction);
      setConflictPolicy(cfg.conflictPolicy);
      setIsActive(cfg.isActive);
      setFieldMappings(
        cfg.fieldMappings?.length > 0
          ? cfg.fieldMappings
          : [{ tableColumnId: '', crmProperty: '' }]
      );
    } else {
      setConnectionId(avail[0]?.id ?? '');
      setObjectType('contacts');
      setDirection('bidirectional');
      setConflictPolicy('last_write_wins');
      setIsActive(true);
      setFieldMappings([{ tableColumnId: '', crmProperty: '' }]);
    }
  }, []);

  useEffect(() => {
    if (!open || !workspaceId || !tableId || !isIntegrationsReady || !isSyncReady) {
      return;
    }

    let live = true;
    setLoading(true);
    setConnectionLoadFailed(false);

    Promise.all([
      listConnections().catch(() => null),
      getTableSync(workspaceId, tableId).catch(() => ({ data: null })),
    ])
      .then(([connRes, syncRes]) => {
        if (!live) return;
        setConnectionLoadFailed(connRes === null);
        const allConns = connRes?.data ?? [];
        setConnections(allConns);
        const hsConns = allConns.filter(isHubSpotConnection);
        applyConfigToForm(syncRes.data ?? null, hsConns);
      })
      .finally(() => {
        if (live) setLoading(false);
      });

    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, workspaceId, tableId, isIntegrationsReady, isSyncReady, reloadConnections]);

  const handleAddMapping = () => {
    setFieldMappings((prev) => [...prev, { tableColumnId: '', crmProperty: '' }]);
  };

  const handleRemoveMapping = (index: number) => {
    setFieldMappings((prev) => {
      const next = prev.filter((_, idx) => idx !== index);
      return next.length > 0 ? next : [{ tableColumnId: '', crmProperty: '' }];
    });
  };

  const handleUpdateMapping = (
    index: number,
    key: keyof CrmSyncFieldMapping,
    value: string
  ) => {
    setFieldMappings((prev) =>
      prev.map((row, idx) => (idx === index ? { ...row, [key]: value } : row))
    );
  };

  const validMappings = useMemo(
    () =>
      fieldMappings
        .map((m) => ({
          tableColumnId: m.tableColumnId.trim(),
          crmProperty: m.crmProperty.trim(),
        }))
        .filter((m) => m.tableColumnId && m.crmProperty),
    [fieldMappings]
  );

  const duplicateColumnIds = useMemo(() => {
    const seen = new Set<string>();
    const dupes = new Set<string>();
    for (const m of fieldMappings) {
      const colId = m.tableColumnId.trim();
      if (!colId) continue;
      if (seen.has(colId)) {
        dupes.add(colId);
      } else {
        seen.add(colId);
      }
    }
    return dupes;
  }, [fieldMappings]);

  const hasDuplicateColumns = duplicateColumnIds.size > 0;
  const destination = [workbookName, tableName].filter(Boolean).join(' / ') || 'this table';
  const unavailableConnection = (id: string) => {
    if (connectionLoadFailed) return 'Could not load HubSpot connections.';
    const connection = hubSpotConnections.find((item) => item.id === id);
    if (!connection) return 'Select an available HubSpot connection.';
    if (Date.parse(connection.expiresAt) <= Date.now()) return 'This HubSpot connection has expired.';
    if (connection.isActive === false) return 'This HubSpot connection is inactive.';
    return null;
  };
  const draftConnectionIssue = connectionId ? unavailableConnection(connectionId) : null;
  const syncConnectionIssue = existingConfig ? unavailableConnection(existingConfig.connectionId) : null;

  const canSave = Boolean(
    workspaceId && tableId && connectionId && !draftConnectionIssue && validMappings.length > 0 && !hasDuplicateColumns
  );

  const handleSave = async () => {
    if (!workspaceId || !canSave || saving) return;
    setSaving(true);
    try {
      const payload = {
        connectionId,
        provider: 'hubspot',
        objectType,
        direction,
        conflictPolicy,
        fieldMappings: validMappings,
        isActive,
      };
      const res = existingConfig
        ? await updateTableSync(workspaceId, tableId, payload)
        : await createTableSync(workspaceId, tableId, payload);
      applyConfigToForm(res.data ?? null, hubSpotConnections);
      toast.success(existingConfig ? 'HubSpot sync updated' : 'HubSpot sync configured');
    } catch {
      // apiClient surfaces error toast
    } finally {
      setSaving(false);
    }
  };

  const handleToggleActive = async (nextActive: boolean) => {
    setIsActive(nextActive);
    if (!existingConfig || !workspaceId) return;
    try {
      const res = await updateTableSync(workspaceId, tableId, { isActive: nextActive });
      if (res.data) {
        setExistingConfig(res.data);
      }
      toast.success(nextActive ? 'HubSpot sync resumed' : 'HubSpot sync paused');
    } catch {
      setIsActive(!nextActive);
    }
  };

  const handleSyncNow = async () => {
    if (!workspaceId || !existingConfig || !isActive || syncingNow || syncConnectionIssue) return;
    setSyncingNow(true);
    try {
      const res = await runTableSync(workspaceId, tableId);
      // The run answers 2xx even when HubSpot rejected the poll or some rows, so read its errors.
      const runErrors = res.data?.errors ?? [];
      if (runErrors.length > 0) {
        const more = runErrors.length > 1 ? ` (and ${runErrors.length - 1} more)` : '';
        toast.error(`HubSpot sync finished with errors: ${runErrors[0]}${more}`);
      } else if (res.data) {
        toast.success(
          `HubSpot sync finished: ${res.data.pulled_count ?? 0} pulled, ${res.data.pushed_count ?? 0} pushed`
        );
      } else {
        toast.info(res.message || 'HubSpot sync queued');
      }
      const refreshed = await getTableSync(workspaceId, tableId).catch(() => null);
      if (refreshed?.data) {
        setExistingConfig(refreshed.data);
      }
    } catch {
      // apiClient surfaces error toast
    } finally {
      setSyncingNow(false);
    }
  };

  const handleDelete = async () => {
    if (!workspaceId || !existingConfig || deleting) return;
    setDeleting(true);
    try {
      await deleteTableSync(workspaceId, tableId);
      setConfirmRemoval(false);
      toast.success('HubSpot sync removed');
      applyConfigToForm(null, hubSpotConnections);
    } catch {
      // apiClient surfaces error toast
    } finally {
      setDeleting(false);
    }
  };

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        side="right"
        className="w-[min(460px,100%)] overflow-y-auto bg-background shadow-2xl sm:max-w-[460px] [&>button]:hidden"
      >
        <div className="flex flex-col gap-5 p-6">
          <div className="flex items-start justify-between gap-3 border-b border-border pb-3">
            <div className="flex flex-col gap-1">
              <SheetTitle className="font-semibold text-base text-foreground">
                HubSpot Two-Way Sync
              </SheetTitle>
              <SheetDescription className="text-xs text-muted-foreground">
                Sync mapped records between {destination} and HubSpot.
              </SheetDescription>
            </div>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              className="h-8 w-8"
              aria-label="Close HubSpot sync drawer"
              onClick={() => onOpenChange(false)}
            >
              <X className="h-4 w-4" />
            </Button>
          </div>

          {loading ? (
            <div className="flex h-48 items-center justify-center">
              <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
            </div>
          ) : (
            <div className="flex flex-col gap-4">
              {existingConfig && (
                <div className="flex items-center justify-between gap-2 rounded-lg border border-border bg-muted/30 p-3">
                  <div className="flex flex-col gap-1">
                    <div className="flex items-center gap-2">
                      <Badge variant={isActive ? 'success-subtle' : 'neutral-subtle'}>
                        {isActive ? 'Active' : 'Paused'}
                      </Badge>
                      <span className="text-xs text-muted-foreground">
                        Last synced: {formatLastSynced(existingConfig.lastSyncedAt)}
                      </span>
                    </div>
                    {existingConfig.lastError && (
                      <p className="text-xs text-destructive">{existingConfig.lastError}</p>
                    )}
                  </div>
                  <div className="flex items-center gap-2">
                    <Switch
                      checked={isActive}
                      aria-label={isActive ? 'Pause HubSpot sync' : 'Resume HubSpot sync'}
                      onCheckedChange={(checked) => void handleToggleActive(checked)}
                    />
                  </div>
                </div>
              )}

              <div className="flex flex-col gap-1.5">
                <Label htmlFor="hubspot-connection">HubSpot Connection</Label>
                {connectionLoadFailed ? (
                  <div className="flex items-center justify-between gap-2">
                    <p role="alert" className="text-sm">Could not load HubSpot connections.</p>
                    <Button type="button" size="sm" onClick={() => setReloadConnections((n) => n + 1)}>Retry</Button>
                  </div>
                ) : hubSpotConnections.length === 0 ? (
                  <div className="rounded-md border border-border bg-muted/30 p-3 text-xs text-muted-foreground">
                    No HubSpot connection found in this workspace.{' '}
                    <Link href="/settings/integrations" className="underline text-foreground">
                      Connect HubSpot in Settings
                    </Link>
                    .
                  </div>
                ) : (
                  <Select value={connectionId} onValueChange={setConnectionId}>
                    <SelectTrigger id="hubspot-connection" className="w-full">
                      <SelectValue placeholder="Select a HubSpot connection" />
                    </SelectTrigger>
                    <SelectContent>
                      {hubSpotConnections.map((conn) => (
                        <SelectItem key={conn.id} value={conn.id}>
                          {conn.keyName || conn.providerName || conn.id}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                )}
                {!connectionLoadFailed && (draftConnectionIssue || syncConnectionIssue) && (
                  <p role="alert" className="text-sm text-destructive">
                    {draftConnectionIssue || syncConnectionIssue}{' '}
                    <Link href="/settings/integrations" className="underline">Manage connections</Link>
                  </p>
                )}
              </div>

              <div className="grid grid-cols-2 gap-3">
                <div className="flex flex-col gap-1.5">
                  <Label htmlFor="hubspot-object-type">Object Type</Label>
                  <Select
                    value={objectType}
                    onValueChange={(v) => setObjectType(v as CrmSyncObjectType)}
                  >
                    <SelectTrigger id="hubspot-object-type" className="w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {OBJECT_TYPE_OPTIONS.map((opt) => (
                        <SelectItem key={opt.value} value={opt.value}>
                          {opt.label}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>

                <div className="flex flex-col gap-1.5">
                  <Label htmlFor="hubspot-direction">Direction</Label>
                  <Select
                    value={direction}
                    onValueChange={(v) => setDirection(v as CrmSyncDirection)}
                  >
                    <SelectTrigger id="hubspot-direction" className="w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {DIRECTION_OPTIONS.map((opt) => (
                        <SelectItem key={opt.value} value={opt.value}>
                          {opt.label}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>
              </div>

              <div className="flex flex-col gap-1.5">
                <Label htmlFor="hubspot-conflict-policy">Conflict Policy</Label>
                <Select
                  value={conflictPolicy}
                  onValueChange={(v) => setConflictPolicy(v as CrmSyncConflictPolicy)}
                >
                  <SelectTrigger id="hubspot-conflict-policy" className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {CONFLICT_POLICY_OPTIONS.map((opt) => (
                      <SelectItem key={opt.value} value={opt.value}>
                        {opt.label}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>

              <div className="flex flex-col gap-2">
                <div className="flex items-center justify-between">
                  <Label>Field Mappings</Label>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    className="h-7 gap-1 px-2 text-xs"
                    onClick={handleAddMapping}
                  >
                    <Plus className="h-3.5 w-3.5" />
                    Add mapping
                  </Button>
                </div>

                <div className="flex flex-col gap-2">
                  {fieldMappings.map((mapping, index) => {
                    const selectedInOtherRows = new Set(
                      fieldMappings
                        .filter((_, idx) => idx !== index)
                        .map((m) => m.tableColumnId.trim())
                        .filter(Boolean)
                    );
                    return (
                      <div key={index} className="flex items-center gap-2">
                        <Select
                          value={mapping.tableColumnId}
                          onValueChange={(val) =>
                            handleUpdateMapping(index, 'tableColumnId', val)
                          }
                        >
                          <SelectTrigger className="flex-1" aria-label={`Table column ${index + 1}`}>
                            <SelectValue placeholder="Table column" />
                          </SelectTrigger>
                          <SelectContent>
                            {columns.map((col) => (
                              <SelectItem
                                key={col.id}
                                value={col.id}
                                disabled={selectedInOtherRows.has(col.id)}
                              >
                                {col.displayName || col.name}
                              </SelectItem>
                            ))}
                          </SelectContent>
                        </Select>

                        <Input
                          placeholder="HubSpot property (e.g. email)"
                          aria-label={`HubSpot property ${index + 1}`}
                          value={mapping.crmProperty}
                          onChange={(e) =>
                            handleUpdateMapping(index, 'crmProperty', e.target.value)
                          }
                          className="flex-1 text-sm"
                        />

                        <Button
                          type="button"
                          variant="ghost"
                          size="icon"
                          className="h-8 w-8 shrink-0 text-muted-foreground hover:text-destructive"
                          aria-label={`Remove mapping ${index + 1}`}
                          onClick={() => handleRemoveMapping(index)}
                        >
                          <Trash2 className="h-4 w-4" />
                        </Button>
                      </div>
                    );
                  })}
                </div>
                {hasDuplicateColumns && (
                  <p role="alert" className="text-xs text-destructive">
                    Each table column can only be mapped once. Remove or change duplicate columns to
                    save.
                  </p>
                )}
              </div>

              <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border pt-4">
                <div className="flex items-center gap-2">
                  {existingConfig && (
                    <>
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        disabled={!isActive || syncingNow || saving || !!syncConnectionIssue}
                        title={!isActive ? 'Resume sync to run a manual sync' : syncConnectionIssue ?? undefined}
                        onClick={() => void handleSyncNow()}
                      >
                        {syncingNow ? (
                          <Loader2 className="mr-1.5 h-3.5 w-3.5 animate-spin" />
                        ) : (
                          <RefreshCw className="mr-1.5 h-3.5 w-3.5" />
                        )}
                        Sync Now
                      </Button>
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        disabled={deleting || saving}
                        onClick={() => setConfirmRemoval(true)}
                      >
                        {deleting ? 'Removing...' : 'Remove'}
                      </Button>
                    </>
                  )}
                </div>

                <Button
                  type="button"
                  size="sm"
                  disabled={!canSave || saving}
                  onClick={() => void handleSave()}
                >
                  {saving ? (
                    <>
                      <Loader2 className="mr-1.5 h-3.5 w-3.5 animate-spin" />
                      Saving...
                    </>
                  ) : existingConfig ? (
                    'Save changes'
                  ) : (
                    'Enable sync'
                  )}
                </Button>
              </div>
            </div>
          )}
        </div>
        <AlertDialog open={confirmRemoval} onOpenChange={(next) => { if (!deleting) setConfirmRemoval(next); }}>
          <AlertDialogContent>
            <AlertDialogHeader>
              <AlertDialogTitle>Remove HubSpot sync?</AlertDialogTitle>
              <AlertDialogDescription>
                Remove the sync configuration for {destination}. Existing records stay in both places. You can set up sync again.
              </AlertDialogDescription>
            </AlertDialogHeader>
            <AlertDialogFooter>
              <AlertDialogCancel disabled={deleting}>Cancel</AlertDialogCancel>
              <AlertDialogAction
                className="bg-destructive text-white hover:bg-destructive/90"
                disabled={deleting}
                onClick={(event) => {
                  event.preventDefault();
                  void handleDelete();
                }}
              >
                {deleting ? 'Removing…' : 'Remove sync'}
              </AlertDialogAction>
            </AlertDialogFooter>
          </AlertDialogContent>
        </AlertDialog>
      </SheetContent>
    </Sheet>
  );
}

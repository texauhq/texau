'use client';

import type { TableColumn, WebhookAuth, WebhookConfig, WebhookPreset } from '@/services/types';
import { useWebhooksApi } from '@/services/webhooksApi';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import { Button } from '@repo/design-system/components/ui/button';
import { toast } from '@repo/design-system/components/ui/sonner';
import { ArrowLeft, ArrowRight } from 'lucide-react';
import { useParams } from 'next/navigation';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { AuthenticationTab } from './AuthenticationTab';
import { DEFAULT_WEBHOOK_PRESETS, webhookAuthKey } from './webhookAuthUtils';
import { type ColumnMapping, ColumnMappingSection } from './ColumnMappingSection';
import { type ConfigTabType, ConfigTabs } from './ConfigTabs';
import { FieldMappingTab } from './FieldMappingTab';
import { WebhookUrlDisplay } from './WebhookUrlDisplay';

export interface WebhookConfigViewProps {
  onBack: () => void;
  webhookConfig?: WebhookConfig | null;
  workspaceId?: string;
  webhookId?: string | null;
  onWebhookCreated?: () => void;
  /** Fires when a table column is created during field mapping, so the host can refresh its grid */
  onColumnCreated?: (column: TableColumn) => void;
  /** When true: hides internal title + Back button; uses transparent backgrounds to blend into the host panel */
  panelMode?: boolean;
}

const DEFAULT_AUTH: WebhookAuth = {
  type: 'none',
};

type EditableFields = {
  bodyMapping: Record<string, string>;
  examplePayload: Record<string, unknown>;
  auth: WebhookAuth | null;
};

// Extract editable fields from config with defaults
const extractEditableFields = (config: WebhookConfig | null | undefined): EditableFields => ({
  bodyMapping: config?.bodyMapping || {},
  examplePayload: config?.examplePayload || {},
  auth: config?.auth || null,
});

// Deep equality check for editable fields
const areFieldsEqual = (a: EditableFields, b: EditableFields): boolean => {
  return (
    JSON.stringify(a.bodyMapping) === JSON.stringify(b.bodyMapping) &&
    JSON.stringify(a.examplePayload) === JSON.stringify(b.examplePayload) &&
    webhookAuthKey(a.auth) === webhookAuthKey(b.auth)
  );
};

export const WebhookConfigView = ({ onBack, webhookConfig, workspaceId, webhookId, onWebhookCreated, onColumnCreated, panelMode = false }: WebhookConfigViewProps) => {
  const { tableId } = useParams();
  const { getWorkspaceTable, isAuthReady } = useWorkspaceTablesApi();
  const { createWebhook, updateWebhookConfig, getWebhookPresets, isAuthReady: isWebhookAuthReady } = useWebhooksApi();

  const [configTab, setConfigTab] = useState<ConfigTabType>('field-mapping');
  const [tableColumns, setTableColumns] = useState<TableColumn[]>([]);
  const [presets, setPresets] = useState<readonly WebhookPreset[]>(DEFAULT_WEBHOOK_PRESETS);
  const [isLoadingColumns, setIsLoadingColumns] = useState(false);
  const [isSaving, setIsSaving] = useState(false);

  // Local form state for editable fields
  const [currentMappings, setCurrentMappings] = useState<Record<string, string>>({});
  const [currentExamplePayload, setCurrentExamplePayload] = useState<Record<string, unknown>>({});
  const [currentAuth, setCurrentAuth] = useState<WebhookAuth | null>(null);
  const [authValid, setAuthValid] = useState(true);

  // Store the authoritative webhook config (from prop or after create/update)
  // This view is specifically for INCOMING webhooks, so we harden against
  // accidentally receiving an OUTGOING config by ignoring non-INCOMING types.
  const [localWebhookConfig, setLocalWebhookConfig] = useState<WebhookConfig | null>(null);

  // Snapshot of initial editable values for change detection
  const [initialSnapshot, setInitialSnapshot] = useState<EditableFields | null>(null);

  // Effective config: local state takes precedence over prop, but only for INCOMING type
  const rawConfig = localWebhookConfig || webhookConfig || null;
  const effectiveConfig = rawConfig?.type === 'INCOMING' ? rawConfig : null;
  const effectiveWebhookId = effectiveConfig?.id || webhookId;
  const isEditMode = Boolean(effectiveConfig);
  const isCreateMode = !effectiveConfig && !webhookId;

  // Sync local webhook config when prop changes
  useEffect(() => {
    if (webhookConfig?.type === 'INCOMING') {
      setLocalWebhookConfig(webhookConfig);
    } else {
      setLocalWebhookConfig(null);
    }
  }, [webhookConfig]);

  // Initialize form state when effective config changes
  useEffect(() => {
    if (effectiveConfig) {
      const fields = extractEditableFields(effectiveConfig);
      setCurrentMappings(fields.bodyMapping);
      setCurrentExamplePayload(fields.examplePayload);
      setCurrentAuth(fields.auth);
      setInitialSnapshot(fields);
    } else {
      // Create mode defaults
      setCurrentMappings({});
      setCurrentExamplePayload({});
      setCurrentAuth(DEFAULT_AUTH);
      setInitialSnapshot(null);
    }
  }, [effectiveConfig]);

  // Fetch table columns
  useEffect(() => {
    const fetchColumns = async () => {
      if (!isAuthReady || !tableId || typeof tableId !== 'string') return;

      try {
        setIsLoadingColumns(true);
        const response = await getWorkspaceTable(tableId);
        setTableColumns(response.data.columns || []);
      } catch (error) {
        console.error('[WebhookConfigView] Failed to fetch table columns:', error);
      } finally {
        setIsLoadingColumns(false);
      }
    };

    fetchColumns();
  }, [isAuthReady, tableId]);

  // Load vendor webhook presets from backend (falls back to built-in defaults)
  useEffect(() => {
    if (!isWebhookAuthReady) return;
    let active = true;
    getWebhookPresets()
      .then((res) => {
        if (active && Array.isArray(res?.data) && res.data.length > 0) {
          setPresets(res.data);
        }
      })
      .catch(() => {
        // Keep built-in DEFAULT_WEBHOOK_PRESETS on network/endpoint failure.
      });
    return () => {
      active = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isWebhookAuthReady]);

  // Check for unsaved changes
  const hasUnsavedChanges = useMemo(() => {
    if (!effectiveConfig || !initialSnapshot) return false;

    const currentFields: EditableFields = {
      bodyMapping: currentMappings,
      examplePayload: currentExamplePayload,
      auth: currentAuth,
    };

    return !areFieldsEqual(currentFields, initialSnapshot);
  }, [effectiveConfig, initialSnapshot, currentMappings, currentExamplePayload, currentAuth]);

  // Parse bodyMapping into ColumnMapping array
  const columnMappings = useMemo((): ColumnMapping[] => {
    if (!currentMappings || Object.keys(currentMappings).length === 0) {
      return [];
    }

    return Object.entries(currentMappings)
      .map(([jsonPath, columnIdValue]) => {
        const rawValue =
          typeof columnIdValue === 'string'
            ? columnIdValue
            : columnIdValue != null
              ? String(columnIdValue)
              : '';
        const columnIdMatch = rawValue.match(/\{\{([^}]+)\}\}/);
        const columnId = columnIdMatch ? columnIdMatch[1] : rawValue;
        const column = tableColumns.find(col => col.id === columnId);

        if (!column) {
          return {
            columnId,
            columnName: columnId,
            displayName: columnId,
            jsonPath,
            dataType: 'unknown',
          };
        }

        return {
          columnId: column.id,
          columnName: column.columnName || column.name,
          displayName: column.displayName || column.name,
          jsonPath,
          dataType: column.dataType || column.type || 'text',
        };
      })
      .filter(Boolean) as ColumnMapping[];
  }, [currentMappings, tableColumns]);

  const handleColumnCreated = useCallback((column: TableColumn) => {
    setTableColumns(prev => [...prev, column]);
    onColumnCreated?.(column);
  }, [onColumnCreated]);

  const handleRemoveMapping = useCallback((columnId: string) => {
    setCurrentMappings(prev => {
      const updated = { ...prev };
      Object.keys(updated).forEach(jsonPath => {
        const value = updated[jsonPath];
        const rawValue =
          typeof value === 'string'
            ? value
            : value != null
              ? String(value)
              : '';
        const match = rawValue.match(/\{\{([^}]+)\}\}/);
        const id = match ? match[1] : rawValue;
        if (id === columnId) {
          delete updated[jsonPath];
        }
      });
      return updated;
    });
  }, []);

  // Update local state from server response and reset change tracking
  const syncFromServerResponse = useCallback((serverConfig: WebhookConfig) => {
    setLocalWebhookConfig(serverConfig);

    const fields = extractEditableFields(serverConfig);
    setCurrentMappings(fields.bodyMapping);
    setCurrentExamplePayload(fields.examplePayload);
    setCurrentAuth(fields.auth);
    setInitialSnapshot(fields);
  }, []);

  const handleCreate = async () => {
    if (!workspaceId || !tableId || typeof tableId !== 'string' || !isWebhookAuthReady) {
      toast.error('Unable to create: Missing required information');
      return;
    }

    if (!currentMappings || Object.keys(currentMappings).length === 0) {
      toast.error('At least one field mapping is required');
      return;
    }

    setIsSaving(true);
    try {
      const response = await createWebhook({
        tableInstanceId: tableId,
        type: 'INCOMING' as const,
        auth: currentAuth || DEFAULT_AUTH,
        event: { event_type: 'insert_row' },
        bodyMapping: currentMappings,
        examplePayload: currentExamplePayload,
        isActive: true,
        columnOrder: 0
      });

      toast.success('Webhook created successfully');
      onWebhookCreated?.();
      syncFromServerResponse(response.data);
    } catch (error) {
      console.error('[WebhookConfigView] Failed to create webhook:', error);
      // API errors are automatically toasted by the API client
    } finally {
      setIsSaving(false);
    }
  };

  const handleSave = async () => {
    if (!effectiveConfig || !workspaceId || !effectiveWebhookId || !isWebhookAuthReady) {
      toast.error('Unable to save: Missing required information');
      return;
    }

    setIsSaving(true);
    try {
      const response = await updateWebhookConfig(effectiveWebhookId, {
        bodyMapping: currentMappings,
        examplePayload: currentExamplePayload,
        ...(currentAuth && { auth: currentAuth }),
      });

      toast.success('Webhook configuration saved successfully');
      syncFromServerResponse(response.data);
    } catch (error) {
      console.error('[WebhookConfigView] Failed to save webhook config:', error);
      // API errors are automatically toasted by the API client
    } finally {
      setIsSaving(false);
    }
  };

  const handleWebhookUpdate = useCallback(() => {
    // Notify parent to refresh webhook data
    onWebhookCreated?.();
  }, [onWebhookCreated]);

  const title = isCreateMode
    ? 'Create webhook'
    : effectiveConfig?.columnName || effectiveConfig?.tableName || 'Edit Webhook';

  const hasMappings = Object.keys(currentMappings).length > 0;

  const bg = panelMode ? '' : 'bg-background';

  return (
    <div className="flex flex-col">
      {!panelMode && (
        <div className={`${bg} px-4 pt-2 pb-4`}>
          <h2 className='font-semibold text-lg leading-[145%]' style={{ color: 'var(--foreground)' }}>
            {title}
          </h2>
        </div>
      )}

      {isEditMode && (
        <div className={`${bg} px-4 pt-4 pb-4`}>
          <WebhookUrlDisplay
            slug={effectiveConfig?.slug}
            webhookConfig={effectiveConfig}
            onUpdate={handleWebhookUpdate}
            compact={panelMode}
          />
        </div>
      )}

      <ConfigTabs activeTab={configTab} onTabChange={setConfigTab} />

      <div className={`flex flex-col gap-4 ${bg} px-4 pt-4 pb-6`}>
        {configTab === 'field-mapping' && (
          <>
            <FieldMappingTab
              initialBodyMapping={currentMappings}
              initialExamplePayload={currentExamplePayload}
              onMappingsChange={setCurrentMappings}
              onExamplePayloadChange={setCurrentExamplePayload}
              onColumnCreated={handleColumnCreated}
              compact={panelMode}
            />
            {!isLoadingColumns && (
              <ColumnMappingSection
                mappings={columnMappings}
                onRemoveMapping={handleRemoveMapping}
                isReadOnly={false}
                compact={panelMode}
              />
            )}
          </>
        )}
        {configTab === 'authentication' && (
          <AuthenticationTab
            initialAuth={effectiveConfig?.auth}
            presets={presets}
            onAuthChange={setCurrentAuth}
            onValidityChange={setAuthValid}
          />
        )}
      </div>

      {/* Footer */}
      <div className={`flex items-center justify-between border-t ${bg} px-4 ${panelMode ? 'py-3' : 'pt-4 pb-6'}`} style={{ borderColor: 'var(--border)' }}>
          {!panelMode && (
            <Button
              variant="outline"
              size="sm"
              className='flex items-center gap-0.5 rounded-md px-1 py-1 pr-2'
              onClick={onBack}
            >
              <ArrowLeft className='h-5 w-5' style={{ color: 'var(--muted-foreground)' }} />
              <span className='font-semibold text-sm leading-[145%]' style={{ color: 'var(--foreground)' }}>Back</span>
            </Button>
          )}
          <div className={`flex items-center gap-2 ${panelMode ? 'w-full justify-end' : ''}`}>
            {isCreateMode ? (
              <>
                {!hasMappings && (
                  <span className='rounded-full bg-warning/10 px-2 py-1 font-medium text-warning text-xs'>
                    At least one mapping required
                  </span>
                )}
                <Button
                  onClick={handleCreate}
                  size="sm"
                  className='h-8 gap-1 px-4 text-sm'
                  disabled={!hasMappings || !authValid || isSaving}
                >
                  {isSaving ? 'Creating…' : 'Create webhook'}
                  {!isSaving && <ArrowRight className='ml-1.5 h-3.5 w-3.5' />}
                </Button>
              </>
            ) : (
              <>
                {!hasMappings ? (
                  <span className='rounded-full bg-warning/10 px-2 py-1 font-medium text-warning text-xs'>
                    At least one mapping required
                  </span>
                ) : hasUnsavedChanges && (
                  <span className='rounded-full bg-warning/10 px-2 py-1 font-medium text-warning text-xs'>
                    Unsaved changes
                  </span>
                )}
                <Button
                  onClick={handleSave}
                  size="sm"
                  className='h-8 gap-1 px-4 text-sm'
                  disabled={!hasUnsavedChanges || !hasMappings || !authValid || isSaving}
                >
                  {isSaving ? 'Saving…' : 'Save changes'}
                  {!isSaving && <ArrowRight className='ml-1.5 h-3.5 w-3.5' />}
                </Button>
              </>
            )}
          </div>
      </div>
    </div>
  );
};
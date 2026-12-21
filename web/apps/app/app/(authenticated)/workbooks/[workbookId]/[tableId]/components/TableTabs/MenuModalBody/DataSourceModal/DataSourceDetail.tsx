import { useRichApiConnected } from '@/hooks/useRichApiConnected';
import { catalogDescription, runsOnTexauCredits } from '@/lib/texauServices';
import { useBillingEnabled, useCapabilities } from '@/providers/CapabilitiesProvider';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { ChevronRight, Coins, Loader2, AlertCircle, ExternalLink, RefreshCw, Check, Plus, Minus, Trash2, Search, KeyRound } from 'lucide-react';
import { useState, useEffect, useCallback, useMemo, useRef, type FormEvent } from 'react';
import { Action, CreateColumnRequest, TableColumn } from '@/services/types';
import type { IntegrationConnection, IntegrationProvider } from '@/services/integrationsApi';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import { useIntegrationsApi } from '@/services/integrationsApi';
import { useUser, useUserComputed } from '@/store/hooks/useUser';
import { toast } from '@repo/design-system/lib/utils';
import { InputParameterField } from '../InputParameterField';
import { runJobIds } from '@/lib/runPlan';

function RichApiStatusLabel() {
    const status = useRichApiConnected();
    if (status === 'connected') return 'RichAPI connected';
    if (status === 'missing') return 'RichAPI key required';
    return 'Uses RichAPI';
}

interface DataSourceDetailProps {
    action: Action;
    tableId: string;
    tableColumns: TableColumn[];
    /** `runInfo` carries the column+job that was just kicked off, so a destination table can poll it. */
    onSave: (tableId?: string, runInfo?: { columnId: string; jobId: string }) => void;
    /** Use processorConfig instead of datasourceConfig when saving. */
    useProcessorConfig?: boolean;
    /**
     * Deferred table creation. When `tableId` is empty (e.g. Guided Setup "Lead Search"), this is
     * called on Save — after validation — to create the table and return its id. Returning null
     * aborts the save. When a `tableId` is already provided this is ignored.
     */
    resolveTableId?: () => Promise<string | null>;
    onPollTableRows?: (
        pollInterval: number,
        targetType: string,
        targetIds: string[],
        jobId?: string | string[]
    ) => void;
    /** Notified whenever the save request starts/finishes, so a caller-owned back control can disable itself mid-save. */
    onSavingChange?: (isSaving: boolean) => void;
    /** Pre-populate specific input fields (e.g. tour mode prefills limit). Keys match action input param names. */
    initialFormValues?: Record<string, string>;
    /** Tour mode: the optional field chips are shown for demonstration but can't be picked. */
    disableOptionalFieldSelection?: boolean;
}

/** Optional outputs a GTM list needs, selected by default when the source has them. */
const DEFAULT_OPTIONAL_OUTPUTS = ['full_name', 'first_name', 'last_name', 'current_title', 'job_title', 'current_company_name', 'company_name', 'location'];

function extractErrorMessage(err: unknown, fallback: string): string {
    const errObj = err as {
        message?: string;
        response?: { data?: { message?: string; error?: string } };
    } | null;
    return (
        errObj?.response?.data?.message ||
        errObj?.response?.data?.error ||
        errObj?.message ||
        fallback
    );
}

export const DataSourceDetail = ({
    action,
    tableId,
    tableColumns,
    onSave,
    resolveTableId,
    onPollTableRows,
    onSavingChange,
    initialFormValues,
    disableOptionalFieldSelection,
    useProcessorConfig = false,
}: DataSourceDetailProps) => {
    const billing = useBillingEnabled();

    const [inputMappings, setInputMappings] = useState<Record<string, string>>({});
    const [patternErrors, setPatternErrors] = useState<Record<string, boolean>>({});
    const [filterValidityByParam, setFilterValidityByParam] = useState<Record<string, boolean>>({});
    const [outputMappings, setOutputMappings] = useState<Record<string, boolean>>({});
    const [isLoading, setIsLoading] = useState(false);
    const [runError, setRunError] = useState<string | null>(null);
    const [pendingRunTarget, setPendingRunTarget] = useState<{
        tableId: string;
        columnId?: string;
        displayName?: string;
    } | null>(null);
    const lastSavedConfigRef = useRef<string | null>(null);
    // Table id from a deferred resolveTableId(), kept even when createColumn throws before
    // pendingRunTarget is committed, so a retry reuses it. Abandoning the flow is handled by the
    // workbook layout's guided cancel, which opens the created table.
    const createdTableIdRef = useRef<string | null>(null);

    // UI state for collapsible panels
    const [activeOptionalParams, setActiveOptionalParams] = useState<string[]>([]);
    const [isOptionalInputPanelOpen, setIsOptionalInputPanelOpen] = useState(false);
    const [isOutputPanelOpen, setIsOutputPanelOpen] = useState(false);
    const [optionalOutputOrder, setOptionalOutputOrder] = useState<string[]>([]);
    const [outputSearchQuery, setOutputSearchQuery] = useState('');

    const { createColumn, updateColumn, getActionChoices, runTable, getWorkspaceTable, deleteColumn } = useWorkspaceTablesApi();
    const { user } = useUser();
    const { activeWorkspace } = useUserComputed();

    useEffect(() => {
        onSavingChange?.(isLoading);
    }, [isLoading, onSavingChange]);

    const uniqueOutputSchema = useMemo(() => {
        const seen = new Set<string>();
        return (action?.outputParameterSchema || []).filter((p) => {
            if (!p?.name) return false;
            if (seen.has(p.name)) return false;
            seen.add(p.name);
            return true;
        });
    }, [action?.outputParameterSchema]);

    // Select required outputs plus the common GTM fields (name, title, company, location) by default
    useEffect(() => {
        const initialMappings: Record<string, boolean> = {};
        uniqueOutputSchema.forEach((param) => {
            initialMappings[param.name] = (param as any).optional === false;
        });
        const defaults = DEFAULT_OPTIONAL_OUTPUTS.filter((name) =>
            uniqueOutputSchema.some((p) => p.name === name && (p as any).optional)
        );
        defaults.forEach((name) => { initialMappings[name] = true; });
        setOutputMappings(initialMappings);
        setOptionalOutputOrder(defaults);
    }, [uniqueOutputSchema]);

    // Do not prefill select-type params; user must explicitly choose an option

    useEffect(() => {
        if (action?.inputParameterSchema?.length) {
            const defaults: Record<string, string> = {};
            action.inputParameterSchema.forEach((param) => {
                if ((param as any).defaultValue !== undefined && (param as any).defaultValue !== null) {
                    defaults[param.name] = String((param as any).defaultValue);
                }
            });
            if (Object.keys(defaults).length > 0) {
                setInputMappings((prev) => ({ ...defaults, ...prev }));
            }
        }
    }, [action?.inputParameterSchema]);

    // Reset form UI state only when switching actions/tables
    useEffect(() => {
        setFilterValidityByParam({});
        setActiveOptionalParams([]);
        setIsOptionalInputPanelOpen(false);
        setIsOutputPanelOpen(false);
        setOutputSearchQuery('');
        setApiKeyInput('');
        setKeyConnectError(null);
        setIsConnectingKey(false);
        setRunError(null);
        setPendingRunTarget(null);
        lastSavedConfigRef.current = null;
        setResolvedProvider(null);
    }, [action?.id, tableId]);

    useEffect(() => {
        if (!initialFormValues || !action?.id) return;
        setInputMappings((prev) => ({ ...prev, ...initialFormValues }));
    }, [action?.id, initialFormValues]);

    // Connection fetching hooks and state
    const {
        getConnectionsByPackageId,
        getProviders,
        addApiKey,
        isAuthReady: isIntegrationsAuthReady,
    } = useIntegrationsApi();
    // Keep unstable hook function references out of useEffect deps to avoid refetch loops.
    const getConnectionsByPackageIdRef = useRef(getConnectionsByPackageId);
    getConnectionsByPackageIdRef.current = getConnectionsByPackageId;
    const getProvidersRef = useRef(getProviders);
    getProvidersRef.current = getProviders;
    const [connectedAccount, setConnectedAccount] = useState<IntegrationConnection | null>(null);
    const [resolvedProvider, setResolvedProvider] = useState<IntegrationProvider | null>(null);
    const [isLoadingAccount, setIsLoadingAccount] = useState(false);
    const [apiKeyInput, setApiKeyInput] = useState('');
    const [isConnectingKey, setIsConnectingKey] = useState(false);
    const [keyConnectError, setKeyConnectError] = useState<string | null>(null);

    const { richApiRequired } = useCapabilities();
    const effectivePackage = action?.package ?? resolvedProvider ?? null;
    const isLeadSearch = action?.actionKey === 'texau-lead-search';
    const leadSearchUnavailable = isLeadSearch && action.isActive === false;
    const usesTexAuAccount =
        !richApiRequired &&
        (isLeadSearch ||
            action?.package?.isTexauProvided === true ||
            runsOnTexauCredits(effectivePackage?.packageKey, richApiRequired));
    const requiresCrmAccount = useMemo(() => {
        const categories = action?.categories || [];
        const hasAccountCategory =
            Array.isArray(categories) &&
            (categories.includes('crm') || categories.includes('integration'));
        if (!hasAccountCategory || leadSearchUnavailable || usesTexAuAccount) return false;
        if (effectivePackage?.authConfig?.type === 'none') return false;
        return true;
    }, [action?.categories, leadSearchUnavailable, usesTexAuAccount, effectivePackage]);

    const loadAccountAndProvider = useCallback(async (signal?: { cancelled: boolean }) => {
        if (!action?.packageId || !activeWorkspace?.id || !isIntegrationsAuthReady) {
            return;
        }

        setIsLoadingAccount(true);
        setConnectedAccount(null);

        try {
            const getProvidersFn = getProvidersRef.current;
            const [connResult, providersResult] = await Promise.allSettled([
                getConnectionsByPackageIdRef.current(action.packageId),
                !action?.package && typeof getProvidersFn === 'function'
                    ? getProvidersFn()
                    : Promise.resolve(null),
            ]);

            if (signal?.cancelled) {
                return;
            }

            if (connResult.status === 'fulfilled' && connResult.value.data?.length) {
                setConnectedAccount(connResult.value.data[0]);
            } else {
                if (connResult.status === 'rejected') {
                    console.error('Failed to fetch connection:', connResult.reason);
                }
                setConnectedAccount(null);
            }

            if (providersResult.status === 'fulfilled' && providersResult.value?.data) {
                const matched = providersResult.value.data.find((p) => p.id === action.packageId) ?? null;
                setResolvedProvider(matched);
            }
        } finally {
            if (!signal?.cancelled) {
                setIsLoadingAccount(false);
            }
        }
    }, [action?.packageId, action?.package, activeWorkspace?.id, isIntegrationsAuthReady]);

    // Fetch connected account for CRM/integration actions
    useEffect(() => {
        if (!action || !activeWorkspace?.id || !isIntegrationsAuthReady) {
            return;
        }

        if (!requiresCrmAccount || !action.packageId) {
            setConnectedAccount(null);
            setIsLoadingAccount(false);
            return;
        }

        const signal = { cancelled: false };
        loadAccountAndProvider(signal);

        return () => {
            signal.cancelled = true;
        };
    }, [action, requiresCrmAccount, activeWorkspace?.id, isIntegrationsAuthReady, loadAccountAndProvider]);

    const handleRefetchConnection = useCallback(async () => {
        await loadAccountAndProvider();
    }, [loadAccountAndProvider]);

    const getPackageName = () => {
        return effectivePackage?.displayName || 'Provider';
    };

    const firstAuthField = Array.isArray(effectivePackage?.authConfig?.fields)
        ? effectivePackage.authConfig.fields[0]
        : undefined;

    const isApiKeyAuth =
        effectivePackage?.authConfig?.type === 'api_key' ||
        effectivePackage?.authConfig?.type === 'bearer_token' ||
        effectivePackage?.packageKey === 'ai-ark';

    const handleConnectApiKey = async (event?: FormEvent) => {
        event?.preventDefault();
        const trimmedKey = apiKeyInput.trim();
        const providerName = getPackageName();
        if (!trimmedKey) {
            setKeyConnectError('Paste an API key first. Nothing was saved.');
            return;
        }
        if (!action?.packageId) {
            setKeyConnectError('Integration package is missing for this action.');
            return;
        }
        setIsConnectingKey(true);
        setKeyConnectError(null);
        try {
            const response = await addApiKey({
                packageId: action.packageId,
                credentials: { api_key: trimmedKey },
                keyName: `${providerName} key`,
            });
            if (response?.data?.id) {
                setConnectedAccount({
                    ...response.data,
                    expiresAt: (response.data as Partial<IntegrationConnection>).expiresAt ?? '',
                });
            } else {
                await loadAccountAndProvider();
            }
            setApiKeyInput('');
            setRunError(null);
            toast.success(`${providerName} API key connected.`);
        } catch (err: unknown) {
            const errObj = err as {
                status?: number;
                message?: string;
                response?: { status?: number; data?: { message?: string; error?: string } };
            } | null;
            const status = errObj?.status ?? errObj?.response?.status;
            const serverMessage =
                errObj?.response?.data?.message ||
                errObj?.response?.data?.error ||
                errObj?.message;
            const message =
                status === 422 || status === 401
                    ? `${providerName} did not accept this key. Check your key and try again.`
                    : serverMessage || `Could not save the ${providerName} API key.`;
            setKeyConnectError(message);
        } finally {
            setIsConnectingKey(false);
        }
    };

    const handleInputChange = (paramName: string, value: string, pattern?: string) => {
        setRunError(null);
        setInputMappings((prev) => ({
            ...prev,
            [paramName]: value
        }));
        if (pattern) {
            const isValid = value === '' || new RegExp(pattern).test(value);
            setPatternErrors((prev) => ({ ...prev, [paramName]: !isValid }));
        }
    };

    const handleFilterParamValidity = useCallback((paramName: string, valid: boolean) => {
        setFilterValidityByParam((prev) => {
            if (prev[paramName] === valid) return prev;
            return { ...prev, [paramName]: valid };
        });
    }, []);

    const handleOutputChange = (paramName: string, checked: boolean) => {
        setRunError(null);
        setOutputMappings(prev => ({
            ...prev,
            [paramName]: checked
        }));
    };

    const addOptionalParam = (paramName: string) => {
        setRunError(null);
        setActiveOptionalParams(prev => (prev.includes(paramName) ? prev : [...prev, paramName]));
    };

    const removeOptionalParam = (paramName: string) => {
        setRunError(null);
        setActiveOptionalParams(prev => prev.filter(p => p !== paramName));
        setInputMappings(prev => {
            const next = { ...prev };
            delete next[paramName];
            return next;
        });
        setPatternErrors(prev => {
            const next = { ...prev };
            delete next[paramName];
            return next;
        });
        setFilterValidityByParam(prev => {
            const next = { ...prev };
            delete next[paramName];
            return next;
        });
    };

    const handleSave = async () => {
        // A table may only have one data source column. Block creating a second one here — this
        // is the chokepoint for the Sources-tab paths (CRM search results / provider drill-down)
        // that reach this view without passing through the Sources cards' own disabled guard.
        // Deferred-table flows (Guided Setup / Lead Search) pass an empty `tableColumns`, so they
        // are naturally unaffected. Skip when retrying runTable on the column we just created.
        if (!pendingRunTarget && tableColumns.some(col => col.columnType === 'datasource' || col.type === 'datasource')) {
            toast.error('This table already has a data source. Delete the existing one before adding another.');
            return;
        }

        if (requiresCrmAccount && !connectedAccount) {
            const providerName = getPackageName();
            toast.error(
                `A connected ${providerName} account is required for this action. Please connect your ${providerName} account first.`
            );
            return;
        }

        const requiredInputs = (action.inputParameterSchema || []).filter(param => !param.optional);
        const missingInputs = requiredInputs.filter(param => !String(inputMappings[param.name] ?? '').trim());

        if (missingInputs.length > 0) {
            toast.error(`Please fill in all required input fields: ${missingInputs.map(p => p.displayName).join(', ')}`);
            return;
        }

        const incompleteFilter = (action.inputParameterSchema || []).find(
            (p: any) => p.type === 'filter' &&
            (!p.optional || activeOptionalParams.includes(p.name)) &&
            filterValidityByParam[p.name] !== true
        );
        if (incompleteFilter) {
            toast.error(
                `Complete all filter rows for: ${incompleteFilter.displayName || incompleteFilter.name}`
            );
            return;
        }

        const selectedOutputs = Object.entries(outputMappings).filter(([_, selected]) => selected);
        if (selectedOutputs.length === 0) {
            toast.error('Please select at least one output parameter');
            return;
        }

        setIsLoading(true);
        setRunError(null);
        try {
            let effectiveTableId = pendingRunTarget?.tableId || tableId || createdTableIdRef.current || '';
            let columnId = pendingRunTarget?.columnId;
            let columnDisplayName = pendingRunTarget?.displayName || `${action.displayName} Data`;

            const filteredInputMapping = Object.fromEntries(
                Object.entries(inputMappings).filter(([, value]) => value !== '')
            );
            const configKey = useProcessorConfig ? 'processorConfig' : 'datasourceConfig';
            const configBody = {
                action_id: action.id,
                input_mapping: filteredInputMapping,
                output_mapping: outputMappings,
                run_settings: {
                    auto_trigger: false,
                    depends_on: [],
                    run_conditions: '',
                    trigger_columns: [],
                },
            };
            const accountIdPayload = requiresCrmAccount && connectedAccount?.id
                ? { accountId: connectedAccount.id }
                : {};
            const configSnapshot = JSON.stringify({
                input_mapping: filteredInputMapping,
                output_mapping: outputMappings,
                accountId: accountIdPayload.accountId ?? null,
                configKey,
            });

            if (!columnId) {
                // Resolve the target table. In Guided Setup / Lead Search the table doesn't exist yet
                // and is created here (only after the form is valid). Remember that id before
                // createColumn so a failed save retries the same table, and leaving the modal opens it.
                const isDeferredTableCreation = !tableId;
                if (!effectiveTableId) {
                    if (!resolveTableId) {
                        toast.error('No table selected to add this data source to');
                        return;
                    }
                    const resolved = await resolveTableId();
                    if (!resolved) {
                        // resolveTableId already surfaced any error; abort quietly.
                        return;
                    }
                    effectiveTableId = resolved;
                    createdTableIdRef.current = resolved;
                    setPendingRunTarget((prev) => (prev?.columnId ? prev : { tableId: resolved }));
                }

                // The freshly-created guided table keeps the backend's default column + starter row
                // (a 0-row table makes the live view's SSE refresh loop re-fetch rows non-stop). Note
                // the stray default column now so it can be removed once the real datasource column
                // exists — same pattern GuidedWebhookFlow uses. Best-effort: a failure here just leaves
                // the extra column in place.
                let defaultColumnsToRemove: TableColumn[] = [];
                if (isDeferredTableCreation) {
                    try {
                        const existing = await getWorkspaceTable(effectiveTableId);
                        defaultColumnsToRemove = existing.data.columns ?? [];
                    } catch {
                        // Non-fatal: skip cleanup if we can't read the table's current columns.
                    }
                }

                const columnOrder = 0;
                const columnName = `datasource_${Date.now()}_${Math.random().toString(36).substring(2, 9)}`;

                const payload: CreateColumnRequest = {
                    displayName: `${action.displayName} Data`,
                    columnName,
                    columnType: 'datasource',
                    dataType: 'text',
                    columnOrder,
                    actionId: action.id,
                    ...accountIdPayload,
                    [configKey]: configBody,
                };
                const createResponse = await createColumn(effectiveTableId, payload);
                columnId = createResponse?.data?.id;
                columnDisplayName = createResponse?.data?.displayName || `${action.displayName} Data`;
                lastSavedConfigRef.current = configSnapshot;

                // Drop the backend's stray default column now that the real datasource column exists
                // (deleting the only column can fail, so this must run after ours is created). The
                // starter row stays, so the table still isn't 0-row.
                for (const col of defaultColumnsToRemove) {
                    try {
                        await deleteColumn(effectiveTableId, col.id);
                    } catch {
                        // Leave the column in place if the API rejects the delete.
                    }
                }

                toast.success('Data source column created successfully');
            } else if (
                lastSavedConfigRef.current !== configSnapshot &&
                typeof updateColumn === 'function'
            ) {
                // Persist edits made after a failed run before retrying runTable on the existing column.
                await updateColumn(effectiveTableId, columnId, {
                    ...accountIdPayload,
                    [configKey]: configBody,
                });
                lastSavedConfigRef.current = configSnapshot;
            }

            // Kick off the run right after creating the column so the table starts populating.
            // If starting the run fails or returns no jobId, keep the modal open and surface the
            // error rather than navigating silently to a blank table. Remember the created column
            // in `pendingRunTarget` so retrying does not create a duplicate table/column.
            const orgId = activeWorkspace?.orgId;
            if (!columnId || !orgId || !user?.id) {
                const message = 'Column could not start because workspace or user details are missing. Please try again.';
                console.warn('[DataSourceDetail] Skipped auto-run: missing columnId/orgId/userId', {
                    columnId, orgId, userId: user?.id,
                });
                if (columnId) {
                    setPendingRunTarget({ tableId: effectiveTableId, columnId, displayName: columnDisplayName });
                }
                setRunError(message);
                toast.error(message);
                return;
            }

            let runInfo: { columnId: string; jobId: string } | undefined;
            try {
                const runData = {
                    organizationId: orgId,
                    userId: user.id,
                    targetType: 'column',
                    columnIds: [columnId],
                    jobType: 'table_execution',
                };
                const runResponse = await runTable(effectiveTableId, runData);
                // A run over many rows is one job per batch; the column runs until all end.
                // runInfo travels in the URL, so its jobId holds the ids comma-separated.
                const jobIds = runJobIds(runResponse);
                if (jobIds.length === 0) {
                    console.warn('[DataSourceDetail] runTable succeeded but no jobId was found in the response — nothing will be polled', runResponse);
                    const message = 'Run could not start because no job was scheduled. Please try again.';
                    setPendingRunTarget({ tableId: effectiveTableId, columnId, displayName: columnDisplayName });
                    setRunError(message);
                    toast.error(message);
                    return;
                }
                runInfo = { columnId, jobId: jobIds.join(',') };
                onPollTableRows?.(2000, 'jobColumn', [columnId], jobIds);
                toast.success(`Running column: ${columnDisplayName}...`);
            } catch (err: unknown) {
                console.error('[DataSourceDetail] Failed to run column:', err, (err as { response?: { data?: unknown } })?.response?.data);
                const message = extractErrorMessage(
                    err,
                    'Failed to run column. Please check your configuration and try again.'
                );
                setPendingRunTarget({ tableId: effectiveTableId, columnId, displayName: columnDisplayName });
                setRunError(message);
                toast.error(message);
                return;
            }

            createdTableIdRef.current = null;
            setPendingRunTarget(null);
            lastSavedConfigRef.current = null;
            setRunError(null);
            onSave(effectiveTableId, runInfo);
        } catch (error: unknown) {
            console.error(pendingRunTarget ? 'Error updating data source column:' : 'Error creating data source column:', error);
            const message = extractErrorMessage(
                error,
                pendingRunTarget ? 'Failed to update data source column' : 'Failed to create data source column'
            );
            setRunError(message);
            toast.error(message);
        } finally {
            setIsLoading(false);
        }
    };

    // Split params into required and optional
    const requiredParams = (action.inputParameterSchema || []).filter(param => !param.optional);
    const optionalParams = (action.inputParameterSchema || []).filter(param => param.optional);
    const shownOptionalParams = optionalParams.filter(p => activeOptionalParams.includes(p.name));
    const hiddenOptionalParams = optionalParams.filter(p => !activeOptionalParams.includes(p.name));

    // Validation
    const allRequiredInputsFilled = requiredParams.every(param => Boolean(String(inputMappings[param.name] ?? '').trim()));
    const atLeastOneOutputSelected = Object.values(outputMappings).some(selected => selected);
    const hasPatternErrors = Object.values(patternErrors).some(Boolean);

    const allFilterParamsValid = useMemo(() => {
        const filterParams = (action.inputParameterSchema || []).filter(
            (p: any) => p.type === 'filter' && (!p.optional || activeOptionalParams.includes(p.name))
        );
        return filterParams.every((p: any) => filterValidityByParam[p.name] === true);
    }, [action.inputParameterSchema, filterValidityByParam, activeOptionalParams]);

    const isFormValid =
        !leadSearchUnavailable &&
        allRequiredInputsFilled &&
        atLeastOneOutputSelected &&
        !isLoading &&
        !(requiresCrmAccount && !connectedAccount) &&
        !hasPatternErrors &&
        allFilterParamsValid;

    const credits = action.pricingConfig?.credits;
    const costCredits = isLeadSearch ? credits?.per_record : credits?.basic ?? 0;
    let costDisplay: React.ReactNode = costCredits ? `${costCredits}/row` : 'Free';
    if (isLeadSearch) {
        if (richApiRequired) {
            costDisplay = <RichApiStatusLabel />;
        } else if (costCredits == null) {
            costDisplay = 'Uses TexAu credits';
        } else {
            costDisplay = `${costCredits} ${costCredits === 1 ? 'credit' : 'credits'} per record`;
        }
    }

    const showSuccess = costCredits === 0 && !(isLeadSearch && richApiRequired);

    const outputParamByName = useMemo(
        () => new Map(uniqueOutputSchema.filter((p) => p?.name).map((p) => [p.name, p])),
        [uniqueOutputSchema]
    );

    const requiredSelectedOutputs = uniqueOutputSchema.filter(
        (p) => (p as any).optional === false && outputMappings[p.name]
    );

    const optionalSelectedOutputs = optionalOutputOrder
        .map((name) => outputParamByName.get(name))
        .filter((p): p is any => Boolean(p && p?.name && outputMappings[p.name] && (p as any).optional));

    const selectedOutputParams = [...requiredSelectedOutputs, ...optionalSelectedOutputs];
    const unselectedOutputParams = uniqueOutputSchema.filter(p => !outputMappings[p.name]);

    const renderParamField = (param: any, isOptionalRow?: boolean) => (
        <div key={param.name} className={isOptionalRow ? 'flex items-start gap-1.5' : ''}>
            <div className={isOptionalRow ? 'flex-1 min-w-0' : ''}>
                <label className="block text-xs text-muted-foreground mb-1">
                    {param.displayName || param.name}
                    {!param.optional && <span className="text-destructive ml-0.5">*</span>}
                </label>
                <InputParameterField
                    key={param.type === "dynamic_select" ? `${action?.id ?? ""}:${connectedAccount?.id ?? ""}` : undefined}
                    param={param as any}
                    value={inputMappings[param.name] || ''}
                    onChange={(value) =>
                        handleInputChange(
                            param.name,
                            value,
                            (param as any).type === 'filter' ? undefined : (param as any).pattern
                        )
                    }
                    onFetchDynamicOptions={() =>
                        getActionChoices(
                            action?.id ?? '',
                            param.name,
                            connectedAccount?.id ?? undefined
                        )
                    }
                    onFilterValidityChange={handleFilterParamValidity}
                    placeholder={`Enter ${(param.displayName || param.name).toLowerCase()}`}
                    wrapperClassName="flex items-center gap-2"
                    inputClassName={`w-full ${patternErrors[param.name] ? 'border-destructive' : ''}`}
                    clearButtonTitle={
                        (param as any).type === 'filter'
                            ? 'Clear all filters'
                            : 'Clear selection'
                    }
                />
                {patternErrors[param.name] && (
                    <p className="text-xs text-destructive mt-0.5">Please enter correct value</p>
                )}
                {param.description && (
                    <p className="text-xs text-muted-foreground mt-0.5">{param.description}</p>
                )}
            </div>
            {isOptionalRow && (
                <button
                    onClick={() => removeOptionalParam(param.name)}
                    className="mt-5 h-9 w-9 flex items-center justify-center rounded-md border border-border text-muted-foreground hover:text-destructive hover:border-destructive/24 hover:bg-destructive/10 shrink-0 transition-colors"
                    title="Remove field"
                >
                    <Trash2 className="h-4 w-4" />
                </button>
            )}
        </div>
    );

    return (
        <div className="flex flex-1 min-h-0 flex-col animate-in fade-in-0 slide-in-from-right-4 duration-200">
            {/* Content — scrolls on its own; the footer below stays pinned. */}
            <div className="flex flex-1 min-h-0 flex-col gap-3 overflow-y-auto p-4">

                {/* Credits banner */}
                <div className={`flex items-start gap-2.5 rounded-lg border p-3 ${showSuccess ? "border-success/24 bg-success/10" : "border-warning/24 bg-warning/10"}`}>
                    <Coins className={`mt-0.5 h-4 w-4 shrink-0 ${showSuccess ? "text-success" : "text-warning"}`} />
                    <div className="min-w-0">
                        <span className={`text-sm font-medium ${showSuccess ? "text-success" : "text-warning"}`}>
                            {costDisplay}
                        </span>
                        <p className="mt-0.5 text-xs text-muted-foreground leading-snug">
                            {isLeadSearch && richApiRequired
                                ? 'Your provider may charge for results. Manage your key in Settings under Integrations.'
                                : catalogDescription(action.description, richApiRequired)}
                        </p>
                    </div>
                </div>

                {leadSearchUnavailable ? (
                    <p role="status" className="text-sm text-muted-foreground">Lead Search is unavailable.</p>
                ) : isLeadSearch && usesTexAuAccount ? (
                    <p className="text-sm text-muted-foreground">Lead Search uses TexAu’s account.</p>
                ) : null}
                {/* Account Section */}
                {requiresCrmAccount && (
                    isLoadingAccount ? (
                        <div className="flex items-center gap-2 rounded-lg border p-3">
                            <Loader2 className="h-4 w-4 animate-spin text-muted-foreground shrink-0" />
                            <span className="text-sm text-muted-foreground">Loading account...</span>
                        </div>
                    ) : connectedAccount ? (
                        <div className="flex items-center gap-2 rounded-lg border border-success/24 bg-success/10 p-3">
                            <div className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-success">
                                <Check className="h-3 w-3 text-white" />
                            </div>
                            <div className="flex-1 min-w-0">
                                <span className="text-sm font-medium text-foreground">
                                    {isLeadSearch ? getPackageName() : connectedAccount.providerName} · {connectedAccount.keyName}
                                </span>
                                <span className="text-xs text-muted-foreground ml-1.5">
                                    via {connectedAccount.authType === 'oauth2' ? 'OAuth' : connectedAccount.authType}
                                </span>
                            </div>
                        </div>
                    ) : isApiKeyAuth ? (
                        <form
                            onSubmit={handleConnectApiKey}
                            noValidate
                            className="rounded-lg border border-warning/30 bg-warning/10 p-3 space-y-2.5"
                        >
                            <div className="flex items-center justify-between gap-2">
                                <div className="flex items-center gap-2">
                                    <KeyRound className="h-4 w-4 text-warning shrink-0" />
                                    <span className="text-sm font-medium text-foreground">
                                        Connect {getPackageName()} API key
                                    </span>
                                </div>
                                <div className="flex items-center gap-1.5">
                                    <Button
                                        type="button"
                                        variant="ghost"
                                        size="sm"
                                        onClick={handleRefetchConnection}
                                        disabled={isLoadingAccount || isConnectingKey}
                                        className="h-6 px-2 text-xs text-muted-foreground"
                                        title="Reload connection status"
                                    >
                                        <RefreshCw className="h-3 w-3" />
                                    </Button>
                                    <Button
                                        type="button"
                                        variant="ghost"
                                        size="sm"
                                        onClick={() => window.open('/settings/integrations', '_blank')}
                                        className="h-6 px-2 text-xs text-muted-foreground"
                                    >
                                        Integrations
                                        <ExternalLink className="h-3 w-3 ml-1" />
                                    </Button>
                                </div>
                            </div>
                            <p className="text-xs text-muted-foreground">
                                {firstAuthField?.description
                                    ? `${firstAuthField.description}. `
                                    : ''}
                                Tested before saving.{billing ? ' 0 TexAu credits charged.' : ''}
                            </p>
                            {keyConnectError && (
                                <p className="text-xs text-destructive" role="alert">
                                    {keyConnectError}
                                </p>
                            )}
                            <div className="flex items-center gap-2">
                                <Input
                                    id="datasource-inline-api-key"
                                    type="password"
                                    autoComplete="off"
                                    spellCheck={false}
                                    value={apiKeyInput}
                                    onChange={(e) => {
                                        setApiKeyInput(e.target.value);
                                        if (keyConnectError) setKeyConnectError(null);
                                    }}
                                    placeholder={
                                        firstAuthField?.placeholder ||
                                        `Enter your ${getPackageName()} API key`
                                    }
                                    className="h-8 text-xs bg-background"
                                    disabled={isConnectingKey}
                                />
                                <Button
                                    type="submit"
                                    size="sm"
                                    disabled={isConnectingKey || !apiKeyInput.trim()}
                                    className="h-8 px-3 text-xs shrink-0"
                                >
                                    {isConnectingKey ? (
                                        <><Loader2 className="h-3 w-3 mr-1 animate-spin" />Testing...</>
                                    ) : (
                                        'Save & connect'
                                    )}
                                </Button>
                            </div>
                        </form>
                    ) : (
                        <div className="rounded-lg border border-destructive/24 bg-destructive/10 p-3">
                            <div className="flex items-center gap-2 mb-2">
                                <AlertCircle className="h-4 w-4 text-destructive shrink-0" />
                                <span className="text-sm font-medium text-destructive">Account required</span>
                            </div>
                            <p className="text-xs text-destructive mb-2.5">
                                This action requires a connected {getPackageName()} account.
                            </p>
                            <div className="flex gap-2">
                                <Button
                                    variant="destructive-outline"
                                    size="sm"
                                    onClick={handleRefetchConnection}
                                    disabled={isLoadingAccount}
                                    className="flex-1 h-7 text-xs disabled:opacity-50"
                                >
                                    {isLoadingAccount ? (
                                        <><Loader2 className="h-3 w-3 mr-1.5 animate-spin" />Reloading...</>
                                    ) : (
                                        <><RefreshCw className="h-3 w-3 mr-1.5" />Reload</>
                                    )}
                                </Button>
                                <Button
                                    variant="destructive-outline"
                                    size="sm"
                                    onClick={() => window.open('/settings/integrations', '_blank')}
                                    className="flex-1 h-7 text-xs"
                                >
                                    Connect Account
                                    <ExternalLink className="h-3 w-3 ml-1.5" />
                                </Button>
                            </div>
                        </div>
                    )
                )}

                {/* Input Configuration */}
                {action.inputParameterSchema && action.inputParameterSchema.length > 0 && (
                    <div className="rounded-lg border">
                        <div className="flex items-center justify-between border-b bg-muted/40 px-3 py-2 rounded-t-lg">
                            <span className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">Input mapping</span>
                            {requiredParams.length > 0 && (
                                <span className="text-xs text-muted-foreground">Required fields</span>
                            )}
                        </div>
                        <div className="p-3 space-y-3">
                                {/* Required params */}
                                {requiredParams.map((param) => renderParamField(param, false))}

                                {/* Divider before optional section */}
                                {optionalParams.length > 0 && (requiredParams.length > 0 || shownOptionalParams.length > 0) && (
                                    <hr className="border-t border-dashed border-border" />
                                )}

                                {/* Active optional param rows */}
                                {shownOptionalParams.map((param) => renderParamField(param, true))}

                                {/* Add more input fields button */}
                                {hiddenOptionalParams.length > 0 && (
                                    <button
                                        onClick={() => setIsOptionalInputPanelOpen(v => !v)}
                                        data-tour="add-more-input-fields-btn"
                                        className="inline-flex items-center gap-1 text-xs text-primary border border-dashed border-primary/24 rounded-full px-3 py-1.5 hover:bg-accent transition-colors"
                                    >
                                        {isOptionalInputPanelOpen
                                            ? <><Minus className="h-3 w-3" />Hide fields</>
                                            : <><Plus className="h-3 w-3" />Add more input fields</>
                                        }
                                    </button>
                                )}

                                {/* Optional chip panel */}
                                {isOptionalInputPanelOpen && hiddenOptionalParams.length > 0 && (
                                    <div data-tour="input-optional-fields-panel" className="rounded-lg border border-border bg-muted p-3 space-y-2">
                                        <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">Optional fields</p>
                                        <div className="flex flex-wrap gap-1.5">
                                            {hiddenOptionalParams.map(param => (
                                                <button
                                                    key={param.name}
                                                    disabled={disableOptionalFieldSelection}
                                                    onClick={() => {
                                                        addOptionalParam(param.name);
                                                        if (hiddenOptionalParams.length === 1) {
                                                            setIsOptionalInputPanelOpen(false);
                                                        }
                                                    }}
                                                    className="inline-flex items-center gap-1 text-xs border border-border rounded-full px-2.5 py-1 bg-card text-muted-foreground hover:border-primary hover:text-primary hover:bg-accent transition-colors disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:border-border disabled:hover:text-muted-foreground disabled:hover:bg-card"
                                                >
                                                    <Plus className="h-3 w-3" />
                                                    {param.displayName || param.name}
                                                </button>
                                            ))}
                                        </div>
                                    </div>
                                )}
                            </div>
                        </div>
                    )}

                {/* Output Selection */}
                {action.outputParameterSchema && action.outputParameterSchema.length > 0 && (
                    <div className="rounded-lg border">
                        <div className="flex items-center justify-between border-b bg-muted/40 px-3 py-2 rounded-t-lg">
                            <span className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">Output columns</span>
                            <span className="text-xs text-muted-foreground">
                                {selectedOutputParams.length} column{selectedOutputParams.length !== 1 ? 's' : ''}
                            </span>
                        </div>
                        <div className="p-3 space-y-3">
                                {/* Selected outputs list */}
                                {selectedOutputParams.length > 0 && (
                                    <div className="flex flex-wrap gap-2">
                                        {selectedOutputParams.map((param) => (
                                            <div
                                                key={param.name}
                                                className="flex items-center justify-between gap-2 rounded-lg border border-border bg-card px-3 py-2"
                                            >
                                                <div className="flex items-center gap-2 min-w-0">
                                                    <span className="text-sm text-foreground" title={param.displayName || param.name}>{param.displayName || param.name}</span>
                                                </div>
                                                <div className="flex items-center gap-1.5 shrink-0">
                                                    <button
                                                        onClick={() => {
                                                            handleOutputChange(param.name, false);
                                                            if ((param as any).optional) {
                                                                setOptionalOutputOrder((prev) => prev.filter((n) => n !== param.name));
                                                            }
                                                        }}
                                                        className="h-5 w-5 flex items-center justify-center rounded border border-border text-muted-foreground hover:text-destructive hover:border-destructive/24 hover:bg-destructive/10 shrink-0 transition-colors"
                                                        title="Remove"
                                                    >
                                                        <Trash2 className="h-3 w-3" />
                                                    </button>
                                                </div>
                                            </div>
                                        ))}
                                    </div>
                                )}

                                {/* Add output fields button */}
                                {unselectedOutputParams.length > 0 && (
                                    <button
                                        onClick={() => { setIsOutputPanelOpen(v => !v); setOutputSearchQuery(''); }}
                                        data-tour="add-more-output-fields-btn"
                                        className="inline-flex items-center gap-1 text-xs text-primary border border-dashed border-primary/24 rounded-full px-3 py-1.5 hover:bg-accent transition-colors"
                                    >
                                        {isOutputPanelOpen
                                            ? <><Minus className="h-3 w-3" />Hide fields</>
                                            : <><Plus className="h-3 w-3" />Add more output fields</>
                                        }
                                    </button>
                                )}

                                {/* Output chip panel */}
                                {isOutputPanelOpen && unselectedOutputParams.length > 0 && (
                                    <div data-tour="output-optional-fields-panel" className="rounded-lg border border-border bg-muted p-3 space-y-2">
                                        <div className="flex items-center justify-between gap-2">
                                            <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">Available outputs</p>
                                            <div className="relative">
                                                <Search className="absolute left-2 top-1/2 -translate-y-1/2 h-3 w-3 text-muted-foreground pointer-events-none" />
                                                <input
                                                    type="text"
                                                    value={outputSearchQuery}
                                                    onChange={(e) => setOutputSearchQuery(e.target.value)}
                                                    placeholder="Search..."
                                                    className="h-6 pl-6 pr-2 text-xs border border-border rounded-md bg-card focus:outline-none focus:border-primary/24 w-28"
                                                />
                                            </div>
                                        </div>
                                        <div className="flex flex-wrap gap-1.5">
                                            {unselectedOutputParams
                                                .filter(param => !outputSearchQuery || (param.displayName || param.name).toLowerCase().includes(outputSearchQuery.toLowerCase()))
                                                .map(param => (
                                                <button
                                                    key={param.name}
                                                    disabled={disableOptionalFieldSelection}
                                                    onClick={() => {
                                                        handleOutputChange(param.name, true);
                                                        setOptionalOutputOrder((prev) => (prev.includes(param.name) ? prev : [...prev, param.name]));
                                                    }}
                                                    className="inline-flex items-center gap-1 text-xs border border-border rounded-full px-2.5 py-1 bg-card text-muted-foreground hover:border-primary hover:text-primary hover:bg-accent transition-colors disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:border-border disabled:hover:text-muted-foreground disabled:hover:bg-card"
                                                >
                                                    <Plus className="h-3 w-3" />
                                                    {param.displayName || param.name}
                                                </button>
                                            ))}
                                        </div>
                                    </div>
                                )}
                            </div>
                        </div>
                )}
            </div>

            {/* Run / Save error banner */}
            {runError && (
                <div
                    role="alert"
                    className="mx-4 mb-2 flex items-start gap-2 rounded-lg border border-destructive/24 bg-destructive/10 px-3 py-2 text-xs text-destructive"
                >
                    <AlertCircle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
                    <span className="min-w-0 flex-1">{runError}</span>
                </div>
            )}

            {/* Footer */}
            <div className="flex items-center justify-between gap-3 border-t px-4 py-3">
                <Button
                    size="sm"
                    onClick={handleSave}
                    disabled={!isFormValid}
                    data-tour="datasource-save-btn"
                    className="ml-auto flex items-center gap-1 h-8 px-4 text-sm"
                >
                    {isLoading ? (
                        <><Loader2 className="h-3.5 w-3.5 animate-spin" />{pendingRunTarget?.columnId ? 'Running...' : 'Saving...'}</>
                    ) : pendingRunTarget?.columnId ? (
                        <>Retry run<ChevronRight className="h-3.5 w-3.5" /></>
                    ) : (
                        <>Save<ChevronRight className="h-3.5 w-3.5" /></>
                    )}
                </Button>
            </div>
        </div>
    );
};

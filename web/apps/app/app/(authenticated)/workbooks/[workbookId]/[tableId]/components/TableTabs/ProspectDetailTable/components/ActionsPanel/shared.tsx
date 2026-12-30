"use client";

import { AssetIcon } from '@/components/AssetIcon';
import { Button } from "@repo/design-system/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@repo/design-system/components/ui/select";
import { MultiSelect } from "@repo/design-system/components/ui/multi-select";
import { parseMultiSelectValue, serializeMultiSelectValue } from "@/lib/multiSelectValue";
import { DynamicSelect } from "@repo/design-system/components/ui/dynamic-select";
import { Input } from "@repo/design-system/components/ui/input";
import { SlateColumnBadgeEditor } from "../../../MenuModalBody/EditColumnModal/ColumnBadgeEditor";
import { isTemplateInput, toEditorValue } from "../../../MenuModalBody/EditColumnModal/ColumnBadgeEditor/serialization";
import { KeyRound, Coins, Database, Download, Globe, Sigma, Sparkles, Upload, UserSearch, Webhook, X, Zap, Plus, Minus, Star, ChevronRight, Loader2, Check, AlertCircle, RefreshCw, ExternalLink, Trash2, Lock } from "lucide-react";
import { useCallback, useEffect, useId, useMemo, useRef, useState, type FC, type ReactNode } from "react";
import { useParams, useRouter } from "next/navigation";
import { useV3 } from "@/providers/V3Provider";
import { useSelector } from "react-redux";
import { selectSubscription } from "@/billing/billingSlice";
import { selectActiveWorkspaceId } from "@/store/selectors";
import { useFillRatesQuery } from "@/store/api/wave4Api";
import { fillRatePercent } from "@/lib/wave4Format";
import { useBillingEnabled, useCapabilities } from "@/providers/CapabilitiesProvider";
import { useMoney } from "@/hooks/useMoney";
import { matchColumn } from "@/lib/columnMatch";
import { actionBadge, actionCostLabel, billedProviderName } from "../v3/EnrichmentPanel";
import { Switch } from "@repo/design-system/components/ui/switch";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@repo/design-system/components/ui/collapsible";
import { SlackFieldsInput, dropUnpickedSlackDeps, useActionPreviewRow } from "./SlackFieldsInput";

const SLACK_MESSAGE_ACTION_KEY = "slack-send-channel-message";
import { Label } from "@repo/design-system/components/ui/label";
import { Tooltip, TooltipContent, TooltipTrigger } from "@repo/design-system/components/ui/tooltip";
import { toast } from "@repo/design-system/components/ui/sonner";
import { useWorkspaceTablesApi } from "@/services/workspaceTablesApi";
import { LINKEDIN_EMAIL_ACTION_KEY, WORK_EMAIL_TEMPLATE_ID } from "@/lib/richapi";
import { richApiPublishedRateLabel } from "@/lib/richapiPricing";
import { useTablesApi } from "@/services/tablesApi";
import { useUser, useUserComputed } from "@/store/hooks/useUser";
import { useActiveWorkspace } from "@/hooks/useActiveWorkspace";
import { actionRunsOnTexauCredits, catalogDescription, runsOnTexauCredits } from "@/lib/texauServices";
import { useIntegrationsApi, type IntegrationProvider, type IntegrationConnection } from "@/services/integrationsApi";
import type { Action, ActionInputParameter, ActionOutputParameter, RunConditions, TableColumn, WorkspaceTableItem } from "@/services/types";
import { useWorkbookTargetTable } from "../../../MenuModalBody/shared/useWorkbookTargetTable";
import { WorkbookTargetTableSelector } from "../../../MenuModalBody/shared/WorkbookTargetTableSelector";
import { CreateColumnDialog } from "../../../MenuModalBody/shared/CreateColumnDialog";
import { generateUniqueDisplayName, mapSchemaTypeToDataType } from "../../../MenuModalBody/shared/columnCreationHelpers";
import { RunConditionSection } from "../../../MenuModalBody/RunConditionSection";
import { runJobIds } from "@/lib/runPlan";

export const actionRequiresCrmAccount = (action: Action, richApiRequired = true): boolean => {
    // Hosted binds the TexAu key for TexAu-provided packages; self-hosted still needs the user's account.
    if (action.package?.isTexauProvided && !richApiRequired) return false;
    if (runsOnTexauCredits(action.package?.packageKey, richApiRequired)) return false;
    const categories = action.categories || [];
    return categories.includes("crm") || categories.includes("integration");
};

export const parseActionSchema = (schema: unknown): ActionInputParameter[] | ActionOutputParameter[] => {
    if (Array.isArray(schema)) return schema;
    if (typeof schema === "string") {
        try {
            const parsed = JSON.parse(schema);
            return Array.isArray(parsed) ? parsed : [];
        } catch {
            return [];
        }
    }
    return [];
};

export const isProcessorMultiOutputAction = (action: Action): boolean =>
    Boolean((action.actionLabels as unknown as { isProcessorMultiOutput?: boolean })?.isProcessorMultiOutput);

/**
 * A "source" action returns multiple result rows and backs a table's data source column
 * (e.g. List Contacts, Lead Search) — the same set the Sources tab lists via
 * `getActions({ outputsMultipleResults: true })`. A table may only have one data source, so
 * these must not be addable as an extra column once one already exists (SourcesTab enforces
 * this on its side; the general Actions search must too). A multi-output *processor*
 * enrichment also returns multiple rows but writes them to a separate target table rather than
 * becoming the data source, so it is explicitly excluded.
 */
export const isSourceAction = (action: Action): boolean =>
    Boolean(action.outputsMultipleResults) && !isProcessorMultiOutputAction(action);

/** True for a table's data source column, which the backend may mark on `columnType` or `type`. */
export const isDataSourceColumn = (column: TableColumn): boolean =>
    column.columnType === "datasource" || column.type === "datasource";

// Sentinel used as the selected target-table id when the user chose "Create New Table" but the
// table hasn't been created yet. We defer the actual createTable call to Save time so cancelling
// the panel doesn't leave behind an unused table.
const PENDING_NEW_TABLE_ID = "__new_table__";
// Matches maxTablesPerWorkbook in services/backend/services/services.go.
const MAX_WORKBOOK_TABLES = 10;

export interface ActionSaveConfig {
    draftId?: string;
    inputMapping: Record<string, string>;
    selectedOutputs: string[];
    autoTrigger: boolean;
    /** Set when the action returns multiple result rows and outputs go to a separate table */
    targetTableId?: string;
    /** Connected CRM/integration account id, resolved internally by ApiActionDetailView */
    accountId?: string;
    runConditions?: RunConditions | null;
    /** Position for the new column, e.g. when opened from a specific column's "add enrichment" menu */
    columnOrder?: number;
}

/** Parse run_conditions, which the backend may return as a JSON string or an object. */
const parseRunConditions = (value: unknown): RunConditions | null => {
    if (!value) return null;
    if (typeof value === "object" && "conditions" in (value as object)) {
        return value as RunConditions;
    }
    if (typeof value === "string") {
        try {
            const parsed = JSON.parse(value);
            if (parsed && typeof parsed === "object" && "conditions" in parsed) {
                return parsed as RunConditions;
            }
        } catch {
            // not JSON, ignore
        }
    }
    return null;
};

/** Reads the action-backed config (processorConfig or datasourceConfig) off a column. */
const getActionColumnConfig = (column: TableColumn): Record<string, any> | undefined =>
    column.columnType === "datasource" ? column.datasourceConfig : column.processorConfig;

type ActionSaveError = { actionId: string; field: string; message: string };

function actionFieldError(actionId: string, error: unknown): ActionSaveError | null {
    if (typeof error !== "object" || !error) return null;
    const { status, code, message, data } = error as {
        status?: number;
        code?: string;
        message?: string;
        data?: { field?: unknown };
    };
    if (status !== 400 || code !== "VALIDATION_FAILED" || typeof message !== "string" || typeof data?.field !== "string") {
        return null;
    }
    return { actionId, field: data.field, message };
}

// Shared save logic for action-backed columns (enrichment/tools/CRM). Builds the
// same `processorConfig` shape used by SelectActionModal's handleSave so the
// backend sees a consistent payload regardless of which panel created the column.
export const useSaveActionColumn = (tableId: string) => {
    const { createColumn, updateColumn, getWorkspaceTable, updateColumnsVisibility } = useWorkspaceTablesApi();
    const [isSaving, setIsSaving] = useState(false);
    const [saveError, setSaveError] = useState<ActionSaveError | null>(null);

    // Keep acknowledged target columns until their source column has saved.
    const pendingOutputs = useRef(new Map<string, Record<string, { tableInstanceId: string; columnId: string }>>());
    const saveTargetOutputs = useCallback(async (
        draftKey: string,
        action: Action,
        { targetTableId, selectedOutputs }: ActionSaveConfig,
        existing: Record<string, boolean | { tableInstanceId: string; columnId: string }> = {},
    ) => {
        if (!targetTableId) return Object.fromEntries(selectedOutputs.map(name => [name, true]));
        const saved = pendingOutputs.current.get(draftKey) ?? {};
        pendingOutputs.current.set(draftKey, saved);
        const selected = new Set(selectedOutputs);
        const mapping: Record<string, { tableInstanceId: string; columnId: string }> = {};
        for (const output of parseActionSchema(action.outputParameterSchema) as ActionOutputParameter[]) {
            if (!selected.has(output.name) || Object.hasOwn(mapping, output.name)) continue;
            const prior = saved[output.name] ?? existing[output.name];
            if (prior && typeof prior === "object" && prior.tableInstanceId === targetTableId) {
                mapping[output.name] = prior;
                continue;
            }
            const colResp = await createColumn(targetTableId, {
                displayName: output.displayName || output.name,
                columnType: "static",
                dataType: String(output.type || "").toLowerCase() === "array" ? "json" : "text",
            });
            saved[output.name] = mapping[output.name] = { tableInstanceId: targetTableId, columnId: colResp.data.id };
        }
        return mapping;
    }, [createColumn]);

    const saveActionColumn = useCallback(
        async (action: Action, config: ActionSaveConfig) => {
            const accountId = config.accountId;
            setSaveError(null);
            setIsSaving(true);
            try {
                if (action.actionKey === LINKEDIN_EMAIL_ACTION_KEY) {
                    const created = await createColumn(tableId, {
                        displayName: "Work Email",
                        columnType: "processor",
                        dataType: "text",
                        waterfallTemplateId: WORK_EMAIL_TEMPLATE_ID,
                        ...(config.columnOrder !== undefined ? { columnOrder: config.columnOrder } : {}),
                        processorConfig: {
                            input_mapping: config.inputMapping,
                            run_settings: {
                                auto_trigger: config.autoTrigger,
                                run_conditions: config.runConditions ?? { conditions: [], operator: "and" },
                                depends_on: [],
                                trigger_columns: [],
                            },
                        },
                    });
                    // The create response has only the parent. Hide its provider columns so users see one "Work Email".
                    // Cosmetic: a failure here must not reject the save, or a retry would create a second waterfall.
                    try {
                        const table = await getWorkspaceTable(tableId);
                        const providerIds = table.data.columns
                            .filter(c => c.parentColumnId === created.data.id && c.columnType === "processor")
                            .map(c => c.id);
                        if (providerIds.length > 0) {
                            await updateColumnsVisibility(tableId, { isVisible: false, columnIds: providerIds });
                        }
                    } catch (hideError) {
                        console.error("Failed to hide waterfall provider columns:", hideError);
                    }
                    return created;
                }

                const draftKey = JSON.stringify([tableId, action.id, config.targetTableId, config.draftId]);
                const outputMapping = await saveTargetOutputs(draftKey, action, config);
                const created = await createColumn(tableId, {
                    displayName: action.displayName,
                    columnType: "processor",
                    dataType: "json",
                    actionId: action.id,
                    ...(accountId ? { accountId } : {}),
                    ...(config.columnOrder !== undefined ? { columnOrder: config.columnOrder } : {}),
                    processorConfig: {
                        action_id: action.id,
                        input_mapping: config.inputMapping,
                        output_mapping: outputMapping,
                        run_settings: {
                            auto_trigger: config.autoTrigger,
                            run_conditions: config.runConditions ?? { conditions: [], operator: "and" },
                            depends_on: [],
                            trigger_columns: [],
                        },
                    },
                });
                pendingOutputs.current.delete(draftKey);
                return created;
            } catch (error) {
                setSaveError(actionFieldError(action.id, error));
                throw error;
            } finally {
                setIsSaving(false);
            }
        },
        [createColumn, getWorkspaceTable, updateColumnsVisibility, tableId, saveTargetOutputs]
    );

    // Update an existing action-backed column (processor or datasource). Preserves
    // previously-created multi-output target columns instead of re-creating them.
    const updateActionColumn = useCallback(
        async (column: TableColumn, action: Action, config: ActionSaveConfig) => {
            const accountId = config.accountId;
            const existingConfig = getActionColumnConfig(column) || {};
            const existingOutputMapping = (existingConfig.output_mapping || {}) as Record<
                string,
                boolean | { tableInstanceId: string; columnId: string }
            >;

            setSaveError(null);
            setIsSaving(true);
            try {
                const draftKey = JSON.stringify([tableId, action.id, config.targetTableId, column.id]);
                const outputMapping = await saveTargetOutputs(draftKey, action, config, existingOutputMapping);

                const configKey = column.columnType === "datasource" ? "datasourceConfig" : "processorConfig";

                const updatePayload: any = {
                    ...(accountId ? { accountId } : {}),
                    [configKey]: {
                        action_id: action.id,
                        input_mapping: config.inputMapping,
                        output_mapping: outputMapping,
                        run_settings: {
                            auto_trigger: config.autoTrigger,
                            run_conditions: config.runConditions ?? { conditions: [], operator: "and" },
                            depends_on: action.actionKey === SLACK_MESSAGE_ACTION_KEY
                                ? dropUnpickedSlackDeps(existingConfig.run_settings?.depends_on || [], existingConfig.input_mapping, config.inputMapping)
                                : existingConfig.run_settings?.depends_on || [],
                            trigger_columns: existingConfig.run_settings?.trigger_columns || [],
                        },
                    },
                };

                const updated = await updateColumn(tableId, column.id, updatePayload);
                pendingOutputs.current.delete(draftKey);
                return updated;
            } catch (error) {
                setSaveError(actionFieldError(action.id, error));
                throw error;
            } finally {
                setIsSaving(false);
            }
        },
        [saveTargetOutputs, updateColumn, tableId]
    );

    return { saveActionColumn, updateActionColumn, isSaving, saveError };
};

export const CATEGORIES = ["source", "enrichments", "tools", "export"] as const;
export type Category = typeof CATEGORIES[number];

export type CreditBadge =
    | { type: "free" }
    | { type: "paid"; amount: number; unit: "row" | "record" }
    | { type: "upgrade" }
    | { type: "key" };

export type ChipCategory = Category | 'all';
export const ALL_CHIPS: ChipCategory[] = ['all', ...CATEGORIES];

export const CHIP_LABELS: Record<ChipCategory, string> = {
    all: "All",
    source: "Sources",
    enrichments: "Enrichments",
    tools: "Tools",
    export: "Export",
};

export type SubViewHeaderState = {
    title: string;
    icon?: ReactNode;
    onBack: () => void;
    /** Hosted: the open action runs on TexAu credits, so it needs no key. */
    onTexauCredits?: boolean;
} | null;

export type FixedActionItem = {
    id: string;
    icon: ReactNode;
    label: string;
    description: string;
    badge?: CreditBadge;
};

// Fixed shortcuts shown at the top of Enrichments and All tabs, above the fetched action list
export const AI_HTTP_ITEMS: FixedActionItem[] = [
    {
        id: "ai-column",
        icon: <Sparkles className="h-4 w-4" />,
        label: "AI column",
        description: "Generate content with a custom AI prompt",
    },
    {
        id: "http-column",
        icon: <Globe className="h-4 w-4" />,
        label: "HTTP column",
        description: "Call any external API and map the response",
        badge: { type: "free" },
    },
    {
        id: "formula-column",
        icon: <Sigma className="h-4 w-4" />,
        label: "Formula column",
        description: "Compute a value from other columns with a formula",
        badge: { type: "free" },
    },
];

// Fixed source items — not from mock, shown in Sources tab.
// No badge here: these entries either lead to a list of actions with their own
// real, varying prices (CRM / Data Source) or to a single action whose actual
// price is shown once opened (Lead Search) — a flat "Free" pill would be misleading.
export const SOURCE_ITEMS: FixedActionItem[] = [
    {
        id: "import-csv",
        icon: <Upload className="h-4 w-4" />,
        label: "Import CSV",
        description: "Upload a CSV file to populate rows",
    },
    {
        id: "crm-datasource",
        icon: <Database className="h-4 w-4" />,
        label: "CRM / data source",
        description: "Connect HubSpot, Pipedrive and more",
    },
    {
        id: "lead-search",
        icon: <UserSearch className="h-4 w-4" />,
        label: "Lead search",
        description: "Find and pull leads directly from a data source",
    },
    {
        id: "incoming-webhook",
        icon: <Webhook className="h-4 w-4" />,
        label: "Incoming webhook",
        description: "Receive rows via webhook from any source",
    },
];

// Fixed export items — shown in Export tab. Same reasoning as SOURCE_ITEMS: no
// flat badge on entries that lead to actions with their own real prices.
export const EXPORT_ITEMS: FixedActionItem[] = [
    {
        id: "export-csv",
        icon: <Download className="h-4 w-4" />,
        label: "Export as CSV",
        description: "Download the current view as a CSV file",
    },
    {
        id: "export-crm",
        icon: <Database className="h-4 w-4" />,
        label: "CRM / integrations",
        description: "Push rows to HubSpot and more",
    },
    {
        id: "export-webhook",
        icon: <Webhook className="h-4 w-4" />,
        label: "Send via webhook",
        description: "POST rows to any external endpoint",
    },
];

export type ExportSubView = "main" | "integrations" | "crm-actions" | "action-detail" | "webhook-out";
export type SourceSubView = "main" | "csv-import" | "integrations" | "crm-actions" | "action-detail" | "webhook-incoming";

export const CreditBadgeDisplay: FC<{ badge: CreditBadge; title?: string }> = ({ badge, title }) => {
    if (badge.type === "key") {
        return (
            <span title={title} className="flex shrink-0 items-center gap-1 rounded-full bg-muted px-2 py-0.5 text-xs font-medium text-muted-foreground ring-1 ring-inset ring-border">
                <KeyRound className="h-3 w-3" />
                Your key
            </span>
        );
    }
    if (badge.type === "upgrade") {
        return (
            <span title={title} className="flex shrink-0 items-center gap-1 rounded-full bg-accent px-2 py-0.5 text-xs font-medium text-primary ring-1 ring-inset ring-primary/24">
                <Zap className="h-3 w-3" />
                Upgrade
            </span>
        );
    }
    if (badge.type === "free") {
        return (
            <span title={title} className="flex shrink-0 items-center gap-1 rounded-full bg-success/10 px-2 py-0.5 text-xs font-medium text-success ring-1 ring-inset ring-success/24">
                Free
            </span>
        );
    }
    return (
        <span title={title} className="flex shrink-0 items-center gap-1 rounded-full bg-warning/10 px-2 py-0.5 text-xs font-medium text-warning ring-1 ring-inset ring-warning/24">
            <Coins className="h-3 w-3" />
            {badge.amount}/{badge.unit}
        </span>
    );
};

// Card for fixed shortcut items (source items, export items, AI/HTTP column shortcuts).
// When `disabled` is set the card is greyed out and non-interactive, and hovering it
// reveals `disabledReason` in a tooltip (e.g. the one-data-source-per-table limit).
export const SourceItemCard: FC<{
    item: FixedActionItem;
    onClick: () => void;
    disabled?: boolean;
    disabledReason?: string;
}> = ({ item, onClick, disabled = false, disabledReason }) => {
    const billing = useBillingEnabled();
    const resolvedBadge: CreditBadge | undefined =
        item.badge ??
        (item.id === "ai-column"
            ? billing
                ? { type: "paid", amount: 1, unit: "row" }
                : { type: "free" }
            : undefined);
    const card = (
        <button
            type="button"
            onClick={disabled ? undefined : onClick}
            aria-disabled={disabled || undefined}
            className={
                disabled
                    ? "group flex w-full cursor-not-allowed flex-col gap-1 rounded-lg border bg-card px-3 py-2.5 text-left opacity-50"
                    : "group flex w-full flex-col gap-1 rounded-lg border bg-card px-3 py-2.5 text-left transition-all duration-150 hover:bg-accent hover:border-border/80 active:scale-[0.99]"
            }
        >
            <span className="flex w-full items-start gap-2">
                <span className="grid size-5 shrink-0 place-items-center text-muted-foreground transition-colors group-hover:text-foreground">{item.icon}</span>
                <span title={item.label} className="line-clamp-2 min-w-0 flex-1 break-words text-sm font-medium leading-5">{item.label}</span>
                {resolvedBadge && <span className="mt-5 self-end"><CreditBadgeDisplay badge={resolvedBadge} /></span>}
            </span>
            <span className="w-full text-xs leading-snug text-muted-foreground">{item.description}</span>
        </button>
    );

    if (disabled && disabledReason) {
        return (
            <Tooltip>
                <TooltipTrigger asChild>{card}</TooltipTrigger>
                <TooltipContent className="max-w-[240px] text-center">{disabledReason}</TooltipContent>
            </Tooltip>
        );
    }

    return card;
};

// Card for real API integration providers
export const IntegrationCard: FC<{ provider: IntegrationProvider; onClick: () => void }> = ({ provider, onClick }) => (
    <button
        type="button"
        onClick={onClick}
        className="group flex w-full items-center gap-3 rounded-lg border bg-card px-3 py-2.5 text-left transition-all duration-150 hover:bg-accent hover:border-border/80 active:scale-[0.99]"
    >
        <span className="grid size-6 shrink-0 place-items-center">
            <AssetIcon
                src={provider.iconUrl}
                alt={provider.displayName}
                className="size-5 rounded object-contain"
                fallback={<Database className="size-4 text-muted-foreground" />}
            />
        </span>
        <span className="flex min-w-0 flex-1 flex-col gap-0.5">
            <span className="text-sm font-medium leading-tight">{provider.displayName}</span>
            <span className="text-xs text-muted-foreground leading-snug line-clamp-1">{provider.description}</span>
        </span>
        {provider.isConnected && (
            <span className="flex shrink-0 items-center gap-1 rounded-full bg-success/10 px-2 py-0.5 text-xs font-medium text-success ring-1 ring-inset ring-success/24">
                Connected
            </span>
        )}
    </button>
);

// Locked state for plan-gated features (e.g. webhooks). Mirrors the upgrade
// treatment used by WebhookTypeSelectionDialog / OutgoingWebhooksTab.
export const UpgradeLockView: FC<{ description: string }> = ({ description }) => {
    const router = useRouter();
    const billing = useBillingEnabled();
    return (
        <div className="flex flex-1 flex-col items-center justify-center gap-3 p-8 text-center">
            <div className="flex h-12 w-12 items-center justify-center rounded-full bg-accent">
                <Lock className="h-6 w-6 text-primary" />
            </div>
            <div>
                <p className="text-sm font-medium text-foreground">Upgrade to Unlock</p>
                <p className="mt-1 text-xs text-muted-foreground leading-snug">{description}</p>
            </div>
            {billing ? (
                <Button size="sm" onClick={() => router.push("/settings/billing")}>
                    Upgrade Plan
                </Button>
            ) : null}
        </div>
    );
};

// Card for real API actions (CRM actions)
export const ApiActionCard: FC<{
    action: Action;
    onClick: () => void;
    dataTour?: string;
    disabled?: boolean;
    disabledReason?: string;
    favorite?: ReactNode;
}> = ({ action, onClick, dataTour, disabled, disabledReason, favorite }) => {
    const titleId = useId();
    const v3 = useV3();
    const billing = useBillingEnabled();
    const { richApiRequired } = useCapabilities();
    const { moneyLine } = useMoney();
    const credits = action.pricingConfig?.credits?.per_record ?? action.pricingConfig?.credits?.basic ?? 0;
    const unit = action.pricingConfig?.credits?.per_record != null ? "record" : "row";
    // A CRM or another tool with its own account is not covered by the hosted "no key needed" line.
    const hostedMoney = billing && actionRunsOnTexauCredits(action, richApiRequired) ? moneyLine : null;
    const badge: CreditBadge = credits === 0 ? { type: "free" } : { type: "paid", amount: credits, unit };
    const v3Badge = actionBadge(action, billing, richApiRequired);
    const richApiRate = richApiPublishedRateLabel(action.actionKey, richApiRequired);
    const workspaceId = useSelector(selectActiveWorkspaceId);
    const rateSkip = !v3 || !workspaceId;
    const { data: rates } = useFillRatesQuery(workspaceId ?? "", { skip: rateSkip });
    const fill = rateSkip ? null : fillRatePercent(action.id, rates?.workspace, rates?.global);
    const costBadge = v3 ? v3Badge : badge;
    const costLabel = v3 ? actionCostLabel(true, billedProviderName(action, richApiRequired), credits, unit, hostedMoney) : "";

    return (
        <div
            className={`relative flex w-full flex-col gap-1 rounded-lg border bg-card px-3 py-2.5 text-left transition-all duration-150 ${disabled ? "cursor-not-allowed opacity-50" : "hover:bg-accent hover:border-border/80 has-[button:active]:scale-[0.99]"}`}
        >
            <button
                type="button"
                onClick={onClick}
                disabled={disabled}
                aria-labelledby={titleId}
                title={disabled ? disabledReason : action.displayName}
                data-tour={dataTour}
                data-action-id={action.id}
                className="absolute inset-0 rounded-[inherit] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed"
            />
            <div className="flex items-start gap-2">
                <span className="grid size-5 shrink-0 place-items-center">
                    <AssetIcon
                        src={action.iconUrl}
                        alt=""
                        className="size-5 rounded object-contain"
                        fallback={<Database className="size-4 text-muted-foreground" />}
                    />
                </span>
                <span id={titleId} className="line-clamp-2 min-w-0 flex-1 break-words text-sm font-medium leading-5">{action.displayName}</span>
                {(favorite || costBadge) && (
                    <div className="mt-4 flex shrink-0 items-center gap-1 self-end">
                        {favorite}
                        {costBadge && <CreditBadgeDisplay badge={costBadge} title={v3 && action.pricingConfig?.credits?.success_only ? "Charged only on a match" : undefined} />}
                    </div>
                )}
            </div>
            <div className="flex min-w-0 flex-col gap-0.5">
                <span className="line-clamp-2 text-xs leading-snug text-muted-foreground">{catalogDescription(action.description, richApiRequired)}</span>
                {costLabel && <span className="text-xs text-muted-foreground/80 leading-snug">{costLabel}</span>}
                {richApiRate && <span className="text-xs text-muted-foreground/80 leading-snug">{richApiRate}</span>}
                {fill !== null && <span className="text-xs text-muted-foreground/80 leading-snug">{fill}% found</span>}
            </div>
        </div>
    );
};

// Detail view for real API actions (CRM)
export const ApiActionDetailView: FC<{
    action: Action;
    existingColumns: TableColumn[];
    onSave?: (config: ActionSaveConfig) => void | Promise<void>;
    isSaving?: boolean;
    saveError?: ActionSaveError | null;
    /** Called after an inline "create new column" succeeds, so the parent can refresh table metadata */
    onColumnCreated?: () => void;
    /** When set, the view is in edit mode: form fields are pre-filled from this column's existing config and the save button reads "Save changes". */
    existingColumn?: TableColumn | null;
    /** Flag-on enrichment panel: saves the column the same way, then runs it on a few rows. */
    onTry?: (config: ActionSaveConfig) => void | Promise<void>;
    tryLabel?: string;
}> = ({ action, existingColumns, onSave, isSaving, saveError, onColumnCreated, existingColumn, onTry, tryLabel }) => {
    const v3 = useV3();
    const [autoTrigger, setAutoTrigger] = useState(false);
    const [runConditions, setRunConditions] = useState<RunConditions | null>(null);
    const [isOutputPanelOpen, setIsOutputPanelOpen] = useState(false);
    const [isInputPanelOpen, setIsInputPanelOpen] = useState(false);
    const [activeOptionalInputs, setActiveOptionalInputs] = useState<Set<string>>(new Set());
    const [inputMapping, setInputMapping] = useState<Record<string, string>>({});
    const [selectParamValues, setSelectParamValues] = useState<Record<string, string>>({});
    const [localExtraColumns, setLocalExtraColumns] = useState<TableColumn[]>([]);
    const [createColumnInput, setCreateColumnInput] = useState<ActionInputParameter | null>(null);
    const [newColumnName, setNewColumnName] = useState("");
    const [isCreatingColumn, setIsCreatingColumn] = useState(false);
    const [createColumnError, setCreateColumnError] = useState<string | null>(null);

    const params = useParams();
    const workbookId = params?.workbookId as string | undefined;
    const currentTableId = params?.tableId as string | undefined;
    const { activeWorkspace } = useUserComputed();
    const { createTable } = useTablesApi();
    const { getConnectionsByPackageId } = useIntegrationsApi();
    const { getActionChoices, createColumn } = useWorkspaceTablesApi();

    const allColumns = [
        ...existingColumns,
        ...localExtraColumns.filter(col => !existingColumns.some(existing => existing.id === col.id)),
    ];

    // Plain (static) and formula (derived) columns can be mapped as inputs; the engine waits on
    // input-mapped columns via depends_on, so a formula's output is ready before the action runs.
    const mappableColumns = allColumns.filter(col => col.columnType === "static" || col.columnType === "derived");

    const isCreateColumnDialogOpen = createColumnInput !== null;

    const computedDisplayName = isCreateColumnDialogOpen
        ? generateUniqueDisplayName(newColumnName.trim() || createColumnInput.displayName || "New column", allColumns)
        : newColumnName;

    const handleOpenCreateColumnDialog = useCallback((input: ActionInputParameter) => {
        setCreateColumnInput(input);
        setNewColumnName(input.displayName || "");
        setCreateColumnError(null);
    }, []);

    const handleCreateNewColumn = useCallback(async () => {
        if (!createColumnInput || !currentTableId) return;
        const displayName = generateUniqueDisplayName(newColumnName.trim() || createColumnInput.displayName || "New column", allColumns);
        setIsCreatingColumn(true);
        setCreateColumnError(null);
        try {
            const response = await createColumn(currentTableId, {
                displayName,
                columnType: "static",
                dataType: mapSchemaTypeToDataType(createColumnInput.type || "string"),
                columnOrder: allColumns.length + 1,
            });
            setLocalExtraColumns(prev => [...prev, response.data]);
            setInputMapping(prev => ({ ...prev, [createColumnInput.name]: response.data.id }));
            onColumnCreated?.();
            setCreateColumnInput(null);
        } catch {
            setCreateColumnError("Failed to create column");
        } finally {
            setIsCreatingColumn(false);
        }
    // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [createColumnInput, currentTableId, newColumnName, allColumns, createColumn, onColumnCreated]);

    const { richApiRequired: richApiRequiredForAccount } = useCapabilities();
    const requiresCrmAccount = actionRequiresCrmAccount(action, richApiRequiredForAccount);
    const [connectedAccount, setConnectedAccount] = useState<IntegrationConnection | null>(null);
    const [isLoadingAccount, setIsLoadingAccount] = useState(false);

    const fetchConnection = useCallback(async () => {
        if (!requiresCrmAccount) return;
        setIsLoadingAccount(true);
        try {
            const res = await getConnectionsByPackageId(action.packageId);
            setConnectedAccount(res.data?.[0] ?? null);
        } catch {
            setConnectedAccount(null);
        } finally {
            setIsLoadingAccount(false);
        }
    // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [requiresCrmAccount, action.packageId]);

    useEffect(() => {
        setConnectedAccount(null);
        void fetchConnection();
    // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [action.id]);

    const packageName = (action.package as unknown as { displayName?: string } | undefined)?.displayName || "Provider";

    // A datasource-backed column (e.g. Lead Search) populates its own table directly — it has no
    // separate "target table" concept even if the underlying action is flagged multi-output
    // (that flag describes processor-type enrichments writing multiple rows to another table).
    // ApiActionDetailView itself only ever *creates* processor columns (see saveActionColumn
    // below), so this only matters in edit mode, when existingColumn.columnType is "datasource".
    const isMultiOutput = isProcessorMultiOutputAction(action) && existingColumn?.columnType !== "datasource";

    // Read once, up front: if editing an existing column, the target table it was previously
    // configured to write multi-row output to. Seeding useWorkbookTargetTable with this means the
    // selector is already correct on first render, rather than depending on effect-ordering luck
    // against the hook's own async table fetch (which previously could clobber it back to null).
    const existingTargetTableId = useMemo(() => {
        if (!existingColumn) return null;
        const existingConfig = getActionColumnConfig(existingColumn);
        const existingOutputMapping = existingConfig?.output_mapping as
            | Record<string, boolean | { tableInstanceId: string; columnId: string }>
            | undefined;
        if (!existingOutputMapping) return null;
        const multiOutputEntry = Object.values(existingOutputMapping).find(
            (v) => v && typeof v === "object" && "tableInstanceId" in v
        ) as { tableInstanceId: string } | undefined;
        return multiOutputEntry?.tableInstanceId ?? null;
    // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [existingColumn?.id]);

    const {
        workbookTables,
        refresh: refreshTargetTables,
        isLoadingTables,
        selectedTargetTableId,
        setSelectedTargetTableId,
    } = useWorkbookTargetTable({
        workbookId,
        currentTableId: currentTableId || "",
        enabled: isMultiOutput,
        initialTargetTableId: existingTargetTableId,
    });

    const [isCreatingTargetTable, setIsCreatingTargetTable] = useState(false);
    const createdTargetId = useRef<string | null>(null);

    // Name the deferred table will get on creation. Matches the workbook's "+ New Table" convention
    // (layout.tsx): the next free "Table N". `workbookTables` excludes the current table, so add 1
    // for it when counting. Computed up front so the selector can show the exact name.
    const nextTableName = useMemo(() => {
        const existingNames = new Set(workbookTables.map(t => t.name.trim().toLowerCase()));
        let n = workbookTables.length + 2;
        while (existingNames.has(`table ${n}`.toLowerCase())) n += 1;
        return `Table ${n}`;
    }, [workbookTables]);

    // Clicking "Create New Table" only marks intent — we defer the actual createTable call to Save
    // (see createTargetTable) so cancelling the panel doesn't strand an unused table.
    const handleSelectNewTable = useCallback(() => {
        setSelectedTargetTableId(PENDING_NEW_TABLE_ID);
    }, [setSelectedTargetTableId]);

    // Actually create the deferred table and return it, or null on failure (error already toasted).
    const createTargetTable = useCallback(async (): Promise<WorkspaceTableItem | null> => {
        if (!workbookId || !activeWorkspace?.id) return null;
        try {
            const resp = await createTable({
                workspaceId: activeWorkspace.id,
                workbookId,
                name: nextTableName,
            }, { createDefaults: false });
            const newTable = resp.data;
            createdTargetId.current = newTable.id;
            window.dispatchEvent(new CustomEvent("texau:table-created", { detail: { workbookId, table: newTable } }));
            void refreshTargetTables();
            return newTable;
        } catch {
            // The API client already shows the server error. Refresh in case
            // another tab created the last available table.
            void refreshTargetTables();
            return null;
        }
    }, [workbookId, activeWorkspace?.id, createTable, nextTableName, refreshTargetTables]);

    const inputs = parseActionSchema(action.inputParameterSchema) as ActionInputParameter[];
    const outputNames = new Set<string>();
    const outputs = (parseActionSchema(action.outputParameterSchema) as ActionOutputParameter[]).filter(output => {
        if (!output.name || output.disabled || outputNames.has(output.name)) return false;
        outputNames.add(output.name);
        return true;
    });

    const [selectedOutputs, setSelectedOutputs] = useState<Set<string>>(
        new Set(outputs.filter(o => !o.optional).map(o => o.name))
    );

    const isChoiceInput = (input: ActionInputParameter) =>
        input.type === "select" || input.type === "multi_select" || input.type === "dynamic_select";
    // Datasource-backed columns (e.g. Lead Search, created via the Guided Setup / Sources tab
    // DataSourceDetail form) take literal values for their non-choice inputs: DataSourceDetail's
    // InputParameterField renders a plain text box for anything that isn't select/dynamic_select/
    // filter, and the backend resolves the saved input_mapping the same way. Only processor-backed
    // columns (row-level enrichments, which this view itself always creates) reference another
    // column's value per row, so only those should default to a column-mapping select.
    const isDatasourceColumn = existingColumn ? isDataSourceColumn(existingColumn) : false;
    // Params whose value is a literal typed/selected by the user (stored in selectParamValues),
    // as opposed to a column reference (stored in inputMapping). Params marked input_type "direct"
    // count too, except filters, which keep their own handling.
    const isDirectValueInput = (input: ActionInputParameter) =>
        isChoiceInput(input) || input.type === "input" || (input.input_type === "direct" && input.type !== "filter") || (isDatasourceColumn && input.type !== "filter");

    // Saved display labels for dynamic_select params (e.g. "Software Engineer" for a stored id),
    // same shape DataSourceColumnForm reads via `input_mapping_labels`. Without this, editing a
    // dynamic_select field shows its raw stored value/id until the freshly-fetched option list
    // happens to contain a matching label.
    const existingInputMappingLabels = useMemo(() => {
        if (!existingColumn) return {} as Record<string, string>;
        const existingConfig = getActionColumnConfig(existingColumn);
        return (existingConfig?.input_mapping_labels || {}) as Record<string, string>;
    // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [existingColumn?.id]);

    // Edit mode: pre-fill form state from the existing column's config once, on mount.
    useEffect(() => {
        if (!existingColumn) return;
        const existingConfig = getActionColumnConfig(existingColumn);
        if (!existingConfig) return;

        const existingInputMapping = (existingConfig.input_mapping || {}) as Record<string, string>;
        const nextInputMapping: Record<string, string> = {};
        const nextSelectParamValues: Record<string, string> = {};
        const nextActiveOptional = new Set<string>();

        for (const input of inputs) {
            const value = existingInputMapping[input.name];
            if (value === undefined || value === null || value === "") continue;
            if (isDirectValueInput(input)) {
                nextSelectParamValues[input.name] = String(value);
            } else {
                nextInputMapping[input.name] = String(value);
            }
            if (input.optional) nextActiveOptional.add(input.name);
        }

        setInputMapping(nextInputMapping);
        setSelectParamValues(nextSelectParamValues);
        setActiveOptionalInputs(nextActiveOptional);
        setAutoTrigger(Boolean(existingConfig.run_settings?.auto_trigger));
        setRunConditions(parseRunConditions(existingConfig.run_settings?.run_conditions));

        const existingOutputMapping = existingConfig.output_mapping as
            | Record<string, boolean | { tableInstanceId: string; columnId: string }>
            | undefined;
        if (existingOutputMapping && Object.keys(existingOutputMapping).length > 0) {
            setSelectedOutputs(new Set(Object.keys(existingOutputMapping)));
            // Target table id is seeded directly into useWorkbookTargetTable via
            // existingTargetTableId, so it doesn't need to be (re-)set here.
        }
    // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [existingColumn?.id, action.id]);

    // E5: pre-fill column inputs by name for a new column; never overwrite what the user set.
    const [autoMapped, setAutoMapped] = useState<Record<string, "exact" | "suspect">>({});
    useEffect(() => {
        if (existingColumn) return;
        const used = new Set<string>(Object.values(inputMapping).filter(Boolean));
        const picked: Record<string, string> = {};
        const marks: Record<string, "exact" | "suspect"> = {};
        for (const input of inputs) {
            if (input.optional || isDirectValueInput(input)) continue;
            if (inputMapping[input.name]) continue;
            const m = matchColumn(input.displayName || input.name, mappableColumns, used);
            if (!m) continue;
            used.add(m.id);
            picked[input.name] = m.id;
            marks[input.name] = m.exact ? "exact" : "suspect";
        }
        setAutoMapped(marks);
        if (Object.keys(picked).length === 0) return;
        setInputMapping(prev => {
            const next = { ...prev };
            for (const k of Object.keys(picked)) if (!next[k]) next[k] = picked[k];
            return next;
        });
    // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [action.id]);

    const requiredInputs = inputs.filter(i => !i.optional);
    const requiredCount = requiredInputs.length;
    const missingInputs = new Set(requiredInputs
        .filter(input => !(isDirectValueInput(input) ? selectParamValues[input.name]?.trim() : inputMapping[input.name]))
        .map(input => input.name));
    const hasAllRequiredInputsMapped = missingInputs.size === 0;
    const fieldError = saveError?.actionId === action.id ? saveError : null;

    // Slack message action: "Fields to include" is always shown, Blocks sits under Advanced.
    const [advancedOpen, setAdvancedOpen] = useState(false);
    const isSlackMessage = action.actionKey === SLACK_MESSAGE_ACTION_KEY;
    const previewRow = useActionPreviewRow();
    const slackFieldsInput = isSlackMessage ? inputs.find(i => i.name === "fields") : undefined;
    const slackBlocksInput = isSlackMessage ? inputs.find(i => i.name === "blocks") : undefined;
    const optionalInputs = inputs.filter(i => i.optional && i !== slackFieldsInput && i !== slackBlocksInput);
    const shownOptionalInputs = optionalInputs.filter(i => activeOptionalInputs.has(i.name));
    const hiddenOptionalInputs = optionalInputs.filter(i => !activeOptionalInputs.has(i.name));

    const removeOptionalInput = (name: string) => {
        setActiveOptionalInputs(prev => { const next = new Set(prev); next.delete(name); return next; });
        setInputMapping(prev => { const next = { ...prev }; delete next[name]; return next; });
        setSelectParamValues(prev => { const next = { ...prev }; delete next[name]; return next; });
    };

    // Duplicate-mapping check: the same existing column can't feed two different inputs
    const columnUsage = new Map<string, string[]>();
    for (const input of inputs) {
        const columnId = inputMapping[input.name];
        if (!columnId) continue;
        const fieldLabel = input.displayName || input.name;
        columnUsage.set(columnId, [...(columnUsage.get(columnId) ?? []), fieldLabel]);
    }
    const duplicateMappingError = (() => {
        for (const [columnId, fieldLabels] of columnUsage) {
            if (fieldLabels.length > 1) {
                const column = allColumns.find(c => c.id === columnId);
                const columnLabel = column?.displayName || column?.name || "the same column";
                return `${fieldLabels.map(f => `'${f}'`).join(" and ")} both reference ${columnLabel}; map each field to a different column.`;
            }
        }
        return null;
    })();

    const missingTargetTable = isMultiOutput && selectedTargetTableId !== null &&
        selectedTargetTableId !== PENDING_NEW_TABLE_ID && !isLoadingTables &&
        !workbookTables.some(table => table.id === selectedTargetTableId);
    const pendingAtLimit = selectedTargetTableId === PENDING_NEW_TABLE_ID && workbookTables.length + 1 >= MAX_WORKBOOK_TABLES;
    const needsTargetTable = isMultiOutput && (!selectedTargetTableId || missingTargetTable || pendingAtLimit);
    const needsCrmAccount = requiresCrmAccount && !connectedAccount;

    // A table may only have one data source column. This create-mode view (used by the All /
    // Tools / Enrichments search tabs) must not add a second one: block source actions — and
    // any action that matches the table's existing data source — once one already exists. The
    // Sources tab enforces the same rule on its side (SourcesTab's isSourceItemDisabled); this
    // closes the hole where an unscoped Actions search (e.g. "list contact") could add another.
    // Edit mode (existingColumn set) never applies — it re-saves the same column.
    const existingDataSourceColumn = existingColumns.find(isDataSourceColumn);
    const existingDataSourceActionId =
        existingDataSourceColumn?.actionId ?? existingDataSourceColumn?.datasourceConfig?.action_id;
    const wouldCreateSecondDataSource =
        !existingColumn &&
        !!existingDataSourceColumn &&
        (isSourceAction(action) ||
            (!!existingDataSourceActionId && existingDataSourceActionId === action.id));
    const repeatedAction = Boolean(action.id) && !existingColumn && !wouldCreateSecondDataSource && existingColumns.some(
        column => (column.actionId || getActionColumnConfig(column)?.action_id) === action.id
    );
    const selectedList = outputs.filter(o => selectedOutputs.has(o.name));
    const unselectedList = outputs.filter(o => !selectedOutputs.has(o.name));
    const billing = useBillingEnabled();
    const maxColumns = useSelector(selectSubscription)?.entitlements?.maxColumnsPerTable ?? 0;
    const target = workbookTables.find(table => table.id === selectedTargetTableId);
    const targetColumnCount = target?.id === createdTargetId.current ? 0 : (target?.columnCount ?? target?.columns?.length ?? 0);
    const usedColumns = isMultiOutput ? targetColumnCount : allColumns.length + (existingColumn ? 0 : 1);
    const maxNewOutputs = billing && maxColumns > 0 ? Math.max(0, maxColumns - usedColumns) : Infinity;
    const savedMapping = existingColumn ? getActionColumnConfig(existingColumn)?.output_mapping : undefined;
    const needsOutputColumn = (output: ActionOutputParameter) => {
        const saved = savedMapping?.[output.name];
        return isMultiOutput
            ? !saved || typeof saved !== "object" || !("tableInstanceId" in saved) || saved.tableInstanceId !== selectedTargetTableId
            : typeof saved !== "string";
    };
    const newOutputsSelected = selectedList.filter(needsOutputColumn).length;
    const outputSlots = maxNewOutputs - newOutputsSelected;
    const atOutputLimit = outputSlots <= 0;
    const overOutputLimit = outputSlots < 0;
    const selectAllOutputs = () => {
        const next = new Set(selectedList.map(output => output.name));
        let slots = outputSlots;
        for (const output of unselectedList) {
            if (needsOutputColumn(output)) {
                if (slots <= 0) continue;
                slots--;
            }
            next.add(output.name);
        }
        setSelectedOutputs(next);
    };

    const credits = action.pricingConfig?.credits?.per_record ?? action.pricingConfig?.credits?.basic ?? 0;
    const creditUnit = action.pricingConfig?.credits?.per_record != null ? "record" : "row";
    const { richApiRequired } = useCapabilities();
    const v3DetailBadge = actionBadge(action, billing, richApiRequired);
    const richApiRate = richApiPublishedRateLabel(action.actionKey, richApiRequired);

    const submitPending = useRef(false);
    const draftId = useId();
    const handleSaveClick = useCallback(async (submit?: typeof onSave) => {
        const send = submit ?? onSave;
        if (!send || submitPending.current || overOutputLimit) return;
        if (wouldCreateSecondDataSource) {
            toast.error("This table already has a data source. Delete the existing one before adding another.");
            return;
        }

        submitPending.current = true;
        try {
            let targetTableId = isMultiOutput ? (selectedTargetTableId ?? undefined) : undefined;

            // "Create New Table" was chosen but deferred — actually create it now, on Save, so the
            // panel can be cancelled without leaving an orphan table behind.
            if (isMultiOutput && selectedTargetTableId === PENDING_NEW_TABLE_ID) {
                setIsCreatingTargetTable(true);
                const created = await createTargetTable();
                setIsCreatingTargetTable(false);
                if (!created) return; // creation failed (already toasted); abort save
                setSelectedTargetTableId(created.id);
                targetTableId = created.id;
            }

            await send({
                draftId,
                inputMapping: { ...inputMapping, ...Object.fromEntries(Object.entries(selectParamValues).map(([k, v]) => [k, typeof v === "string" ? v.trim() : v])) },
                selectedOutputs: selectedList.map(output => output.name),
                autoTrigger,
                targetTableId,
                accountId: requiresCrmAccount ? (connectedAccount?.id ?? undefined) : undefined,
                runConditions,
            });
        } finally {
            submitPending.current = false;
        }
    }, [
        onSave, draftId, isMultiOutput, selectedTargetTableId, createTargetTable, setSelectedTargetTableId,
        inputMapping, selectParamValues, selectedList, autoTrigger, requiresCrmAccount, overOutputLimit,
        connectedAccount?.id, runConditions, wouldCreateSecondDataSource,
    ]);

    return (
        <div className="flex flex-col animate-in fade-in-0 slide-in-from-right-4 duration-200">
            <div className="flex flex-col gap-3 p-4">
                {repeatedAction && (
                    <div role="alert" className="flex items-start gap-2 rounded-lg border border-warning/24 bg-warning/10 p-3 text-sm">
                        <AlertCircle aria-hidden="true" className="mt-0.5 size-4 shrink-0 text-warning" />
                        <p>This table already uses {action.displayName}. Adding it again creates a separate column with its own inputs.</p>
                    </div>
                )}
                {wouldCreateSecondDataSource && (
                    <div className="flex items-start gap-2.5 rounded-lg border border-warning/24 bg-warning/10 p-3">
                        <Database className="mt-0.5 h-4 w-4 shrink-0 text-warning" />
                        <div className="min-w-0">
                            <span className="text-sm font-medium text-warning">Table already has a data source</span>
                            <p className="mt-0.5 text-xs text-warning leading-snug">
                                A table can only have one data source. Delete the existing data source column before adding another.
                            </p>
                        </div>
                    </div>
                )}
                {v3 && v3DetailBadge && <div className="flex items-center gap-2"><CreditBadgeDisplay badge={v3DetailBadge} title={action.pricingConfig?.credits?.success_only ? "Charged only on a match" : undefined} /></div>}
                {richApiRate && <p className="text-xs text-muted-foreground">{richApiRate}</p>}
                {!v3 && <div className={`flex items-start gap-2.5 rounded-lg border p-3 ${!v3 && credits === 0 ? "border-success/24 bg-success/10" : "border-warning/24 bg-warning/10"}`}>
                    <Coins className={`mt-0.5 h-4 w-4 shrink-0 ${!v3 && credits === 0 ? "text-success" : "text-warning"}`} />
                    <div className="min-w-0">
                        <span className={`text-sm font-medium ${!v3 && credits === 0 ? "text-success" : "text-warning"}`}>
                            {actionCostLabel(v3, billedProviderName(action, richApiRequired), credits, creditUnit)}
                        </span>
                        <p className="mt-0.5 text-xs text-muted-foreground leading-snug">{catalogDescription(action.description, richApiRequired)}</p>
                    </div>
                </div>}

                {requiresCrmAccount && (
                    isLoadingAccount ? (
                        <div className="flex items-center gap-2 rounded-lg border p-3">
                            <Loader2 className="h-4 w-4 shrink-0 animate-spin text-muted-foreground" />
                            <span className="text-sm text-muted-foreground">Loading account…</span>
                        </div>
                    ) : connectedAccount ? (
                        <div className="flex items-center gap-2 rounded-lg border border-success/24 bg-success/10 p-3">
                            <div className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-success">
                                <Check className="h-3 w-3 text-white" />
                            </div>
                            <div className="min-w-0 flex-1">
                                <span className="text-sm font-medium text-foreground">
                                    {connectedAccount.providerName} · {connectedAccount.keyName}
                                </span>
                                <span className="ml-1.5 text-xs text-muted-foreground">
                                    via {connectedAccount.authType === "oauth2" ? "OAuth" : connectedAccount.authType}
                                </span>
                            </div>
                        </div>
                    ) : (
                        <div className="rounded-lg border border-destructive/24 bg-destructive/10 p-3">
                            <div className="mb-2 flex items-center gap-2">
                                <AlertCircle className="h-4 w-4 shrink-0 text-destructive" />
                                <span className="text-sm font-medium text-destructive">Account required</span>
                            </div>
                            <p className="mb-2.5 text-xs text-destructive">
                                This action requires a connected {packageName} account.
                            </p>
                            <div className="flex gap-2">
                                <Button
                                    variant="destructive-outline"
                                    size="sm"
                                    onClick={() => void fetchConnection()}
                                    disabled={isLoadingAccount}
                                    className="h-7 flex-1 text-xs disabled:opacity-50"
                                >
                                    <RefreshCw className="mr-1.5 h-3 w-3" />
                                    Reload
                                </Button>
                                <Button
                                    variant="destructive-outline"
                                    size="sm"
                                    onClick={() => window.open("/settings/integrations", "_blank")}
                                    className="h-7 flex-1 text-xs"
                                >
                                    Connect Account
                                    <ExternalLink className="ml-1.5 h-3 w-3" />
                                </Button>
                            </div>
                        </div>
                    )
                )}

                {inputs.length > 0 && (() => {
                    const renderInputField = (input: ActionInputParameter, isOptionalRow?: boolean) => (
                        <div key={input.name} className={isOptionalRow ? "flex items-start gap-1.5" : "flex flex-col gap-1.5"}>
                            <div className={isOptionalRow ? "flex-1 min-w-0 flex flex-col gap-1.5" : "contents"}>
                                <span className="text-xs font-medium text-foreground">
                                    {input.displayName || input.name}
                                    {!input.optional && <span className="ml-0.5 text-destructive">*</span>}
                                </span>
                                {input === slackFieldsInput ? (
                                    <SlackFieldsInput
                                        columns={allColumns}
                                        selfColumnId={existingColumn?.id}
                                        value={selectParamValues[input.name] ?? ""}
                                        onChange={(value) => setSelectParamValues(prev => ({ ...prev, [input.name]: value }))}
                                        title={selectParamValues.text ?? ""}
                                        hasBlocks={!!slackBlocksInput && !!inputMapping[slackBlocksInput.name]}
                                        previewRow={previewRow}
                                    />
                                ) : input.type === "multi_select" ? (
                                    <MultiSelect
                                        options={(input.choices ?? []).map(choice => ({
                                            value: choice.value,
                                            label: choice.label ?? choice.value,
                                        }))}
                                        value={parseMultiSelectValue(selectParamValues[input.name])}
                                        onChange={(next) => setSelectParamValues(prev => ({ ...prev, [input.name]: serializeMultiSelectValue(next) }))}
                                        placeholder="Select options…"
                                        className="w-full rounded-md border border-border bg-background px-3 py-1.5"
                                    />
                                ) : input.type === "select" ? (
                                    <Select
                                        value={selectParamValues[input.name] ?? ""}
                                        onValueChange={(value) => setSelectParamValues(prev => ({ ...prev, [input.name]: value }))}
                                    >
                                        <SelectTrigger size="sm" className="w-full" aria-label={`Value for ${input.displayName || input.name}`}>
                                            <SelectValue placeholder="Select an option…" />
                                        </SelectTrigger>
                                        <SelectContent>
                                            {(input.choices ?? []).map(choice => (
                                                <SelectItem key={choice.value} value={choice.value}>
                                                    {choice.label}
                                                </SelectItem>
                                            ))}
                                        </SelectContent>
                                    </Select>
                                ) : input.type === "dynamic_select" ? (
                                    <div className="space-y-1.5">
                                        <DynamicSelect
                                            key={`${action.id}:${connectedAccount?.id ?? ""}:${input.name}`}
                                            ariaLabel={`Value for ${input.displayName || input.name}`}
                                            size="sm"
                                            placeholder="Select an option…"
                                            value={selectParamValues[input.name] ?? ""}
                                            onValueChange={(value) => setSelectParamValues(prev => ({ ...prev, [input.name]: value }))}
                                            fetchOptions={() => getActionChoices(action.id, input.name, connectedAccount?.id)}
                                            displayLabel={existingInputMappingLabels[input.name]}
                                        />
                                    {input.input_type === "direct" && (
                                        <Input
                                            inputClassName="h-8 text-sm"
                                            value={selectParamValues[input.name] ?? ""}
                                            onChange={(e) => setSelectParamValues(prev => ({ ...prev, [input.name]: e.target.value }))}
                                            aria-label={`Type a value for ${input.displayName || input.name}`}
                                            placeholder="Or type an ID"
                                        />
                                    )}
                                    </div>
                                ) : isDirectValueInput(input) && !isDatasourceColumn && !isSourceAction(action) && isTemplateInput(input) ? (
                                    <SlateColumnBadgeEditor
                                        id={`direct-${input.name}`}
                                        ariaLabel={`Value for ${input.displayName || input.name}`}
                                        value={toEditorValue(selectParamValues[input.name] ?? "", mappableColumns)}
                                        onChange={(value) => setSelectParamValues(prev => ({ ...prev, [input.name]: value }))}
                                        columns={mappableColumns}
                                        placeholder="Type a value, or press / to insert a column"
                                        showRequiredToggle
                                    />
                                ) : isDirectValueInput(input) ? (
                                    <Input
                                        inputClassName="h-8 text-sm"
                                        value={selectParamValues[input.name] ?? ""}
                                        onChange={(e) => setSelectParamValues(prev => ({ ...prev, [input.name]: e.target.value }))}
                                        aria-label={`Value for ${input.displayName || input.name}`}
                                        placeholder={`Enter ${input.displayName || input.name}…`}
                                    />
                                ) : (
                                    <div className="flex items-center gap-1.5">
                                        <Select
                                            value={inputMapping[input.name] ?? ""}
                                            onValueChange={(value) => {
                                                setInputMapping(prev => ({ ...prev, [input.name]: value }));
                                                setAutoMapped(prev => { const { [input.name]: _drop, ...rest } = prev; return rest; });
                                            }}
                                        >
                                            <SelectTrigger
                                                size="sm"
                                                className="w-full"
                                                data-tour={!isOptionalRow ? "action-input-select-trigger" : undefined}
                                                aria-label={`Column for ${input.displayName || input.name}`}
                                            >
                                                <SelectValue placeholder="Select column…" />
                                            </SelectTrigger>
                                            <SelectContent>
                                                {mappableColumns.length === 0 ? (
                                                    <SelectItem value="__no_columns__" disabled>No columns available</SelectItem>
                                                ) : (
                                                    mappableColumns.map(column => (
                                                        <SelectItem
                                                            key={column.id}
                                                            value={column.id}
                                                            data-tour={
                                                                (column.displayName || column.name) === "Profile Url"
                                                                    ? "action-input-select-profile-url-option"
                                                                    : undefined
                                                            }
                                                        >
                                                            {column.displayName || column.name}
                                                        </SelectItem>
                                                    ))
                                                )}
                                            </SelectContent>
                                        </Select>
                                        <Button
                                            variant="outline"
                                            size="sm"
                                            onClick={() => handleOpenCreateColumnDialog(input)}
                                            aria-label={`New column for ${input.displayName || input.name}`}
                                            className="h-8 shrink-0 gap-1 px-3 text-xs "
                                        >
                                            <Plus className="h-3 w-3" />
                                            New
                                        </Button>
                                    </div>
                                )}
                                {missingInputs.has(input.name) ? (
                                    <p className="text-xs text-destructive">{input.displayName || input.name} is required.</p>
                                ) : fieldError?.field === `input_mapping.${input.name}` ? (
                                    <p role="alert" className="text-xs text-destructive">{fieldError.message}</p>
                                ) : null}
                                {autoMapped[input.name] === "exact" && (
                                    <p className="text-xs text-muted-foreground">Matched by name</p>
                                )}
                                {autoMapped[input.name] === "suspect" && (
                                    <p className="text-xs text-warning">
                                        Check this: “{allColumns.find(c => c.id === inputMapping[input.name])?.displayName || "column"}” may not be {input.displayName || input.name}.
                                    </p>
                                )}
                            </div>
                            {isOptionalRow && (
                                <button
                                    type="button"
                                    onClick={() => removeOptionalInput(input.name)}
                                    className="mt-5 h-8 w-8 shrink-0 flex items-center justify-center rounded-md border border-border text-muted-foreground hover:text-destructive hover:border-destructive/24 hover:bg-destructive/10 transition-colors"
                                    title="Remove field"
                                    aria-label={`Remove ${input.displayName || input.name}`}
                                >
                                    <Trash2 className="h-3.5 w-3.5" />
                                </button>
                            )}
                        </div>
                    );

                    return (
                        <div className="rounded-lg border">
                            <div className="flex items-center justify-between border-b bg-muted/40 px-3 py-2 rounded-t-lg">
                                <span className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">Input mapping</span>
                                {requiredCount > 0 && (
                                    <span className="text-xs text-muted-foreground">{requiredCount} required</span>
                                )}
                            </div>
                            <div className="flex flex-col gap-3 p-3">
                                {requiredInputs.map(input => renderInputField(input))}

                                {slackFieldsInput && renderInputField(slackFieldsInput)}

                                {slackBlocksInput && (
                                    <Collapsible open={advancedOpen || !!inputMapping[slackBlocksInput.name]} onOpenChange={setAdvancedOpen}>
                                        <CollapsibleTrigger className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                                            <ChevronRight className="h-3 w-3" />
                                            Advanced
                                        </CollapsibleTrigger>
                                        <CollapsibleContent className="mt-2">
                                            {/* The column select has no empty option: show the remove button while a column is mapped. */}
                                            {renderInputField(slackBlocksInput, !!inputMapping[slackBlocksInput.name])}
                                        </CollapsibleContent>
                                    </Collapsible>
                                )}

                                {optionalInputs.length > 0 && (requiredInputs.length > 0 || shownOptionalInputs.length > 0) && (
                                    <hr className="border-t border-dashed border-border" />
                                )}

                                {shownOptionalInputs.map(input => renderInputField(input, true))}

                                {hiddenOptionalInputs.length > 0 && (
                                    <button
                                        type="button"
                                        onClick={() => setIsInputPanelOpen(v => !v)}
                                        className="inline-flex w-fit items-center gap-1 rounded-full border border-dashed border-primary/24 px-3 py-1.5 text-xs text-primary transition-colors hover:bg-accent"
                                    >
                                        {isInputPanelOpen
                                            ? <><Minus className="h-3 w-3" />Hide fields</>
                                            : <><Plus className="h-3 w-3" />Add more input fields ({hiddenOptionalInputs.length})</>
                                        }
                                    </button>
                                )}

                                {isInputPanelOpen && hiddenOptionalInputs.length > 0 && (
                                    <div className="rounded-lg border border-border bg-muted p-3 space-y-2">
                                        <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">Optional fields</p>
                                        <div className="flex flex-wrap gap-1.5">
                                            {hiddenOptionalInputs.map(input => (
                                                <button
                                                    key={input.name}
                                                    type="button"
                                                    onClick={() => {
                                                        setActiveOptionalInputs(prev => new Set([...prev, input.name]));
                                                        if (hiddenOptionalInputs.length === 1) setIsInputPanelOpen(false);
                                                    }}
                                                    className="inline-flex items-center gap-1 rounded-full border border-border bg-card px-2.5 py-1 text-xs text-muted-foreground transition-colors hover:border-primary hover:bg-accent hover:text-primary"
                                                >
                                                    <Plus className="h-3 w-3" />
                                                    {input.displayName || input.name}
                                                </button>
                                            ))}
                                        </div>
                                    </div>
                                )}

                                {duplicateMappingError && (
                                    <p className="rounded-md bg-warning/10 px-2.5 py-2 text-xs text-warning">{duplicateMappingError}</p>
                                )}
                            </div>
                        </div>
                    );
                })()}

                {isMultiOutput && (
                    <WorkbookTargetTableSelector
                        tables={workbookTables}
                        isLoading={isLoadingTables}
                        selectedId={selectedTargetTableId}
                        onSelect={setSelectedTargetTableId}
                        onCreateNewTable={handleSelectNewTable}
                        isCreateSelected={selectedTargetTableId === PENDING_NEW_TABLE_ID}
                        tableLimit={MAX_WORKBOOK_TABLES}
                        newTableName={nextTableName}
                    />
                )}

                {missingTargetTable && <p role="alert" className="text-sm text-destructive">The saved target table is unavailable. Select another table.</p>}

                {outputs.length > 0 && (
                    <div className="overflow-hidden rounded-lg border">
                        <div className="flex items-center justify-between border-b bg-muted/40 px-3 py-2">
                            <span className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">Output columns</span>
                            <div className="flex items-center gap-2">
                                <span className="text-xs text-muted-foreground">{selectedList.length} selected</span>
                                <Button
                                    type="button"
                                    variant="ghost"
                                    size="sm"
                                    className="h-6 px-2 text-xs"
                                    disabled={!unselectedList.some(output => !atOutputLimit || !needsOutputColumn(output))}
                                    onClick={selectAllOutputs}
                                >
                                    Select all
                                </Button>
                            </div>
                        </div>
                        <div className="flex flex-col gap-2.5 p-3">
                            {atOutputLimit && <p className="text-xs text-muted-foreground">Your plan allows {maxColumns} columns per table.</p>}
                            {fieldError?.field.startsWith("output_mapping") && (
                                <p role="alert" className="text-xs text-destructive">{fieldError.message}</p>
                            )}
                            {selectedList.length > 0 && (
                                <div className="flex flex-wrap gap-1.5">
                                    {selectedList.map(output => (
                                        <div key={output.name} className="flex items-center gap-1 rounded-md border bg-background px-2 py-1">
                                            <span className="text-xs text-foreground">{output.displayName || output.name}</span>
                                            <Button
                                                variant="ghost"
                                                size="icon"
                                                onClick={() => setSelectedOutputs(prev => { const next = new Set(prev); next.delete(output.name); return next; })}
                                                aria-label={`Remove ${output.displayName || output.name}`}
                                                className="ml-0.5 h-3.5 w-3.5"
                                            >
                                                <X className="h-2.5 w-2.5" />
                                            </Button>
                                        </div>
                                    ))}
                                </div>
                            )}

                            {unselectedList.length > 0 && (
                                <Button
                                    variant="outline"
                                    size="sm"
                                    onClick={() => setIsOutputPanelOpen(v => !v)}
                                    className="h-7 w-fit gap-1.5 rounded-md border-dashed px-2.5 text-xs"
                                >
                                    {isOutputPanelOpen
                                        ? <><Minus className="h-3 w-3" />Hide fields</>
                                        : <><Plus className="h-3 w-3" />Add output fields</>
                                    }
                                </Button>
                            )}

                            {isOutputPanelOpen && unselectedList.length > 0 && (
                                <div className="animate-in fade-in-0 slide-in-from-top-1 duration-150 rounded-lg border bg-muted/40 p-3 space-y-2">
                                    <p className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">Available</p>
                                    <div className="flex flex-wrap gap-1.5">
                                        {unselectedList.map(output => (
                                            <Button
                                                key={output.name}
                                                variant="outline"
                                                size="sm"
                                                disabled={atOutputLimit && needsOutputColumn(output)}
                                                onClick={() => {
                                                    setSelectedOutputs(prev => new Set([...prev, output.name]));
                                                    if (unselectedList.length === 1) setIsOutputPanelOpen(false);
                                                }}
                                                className="h-7 gap-1 px-2 text-xs"
                                            >
                                                <Plus className="h-2.5 w-2.5" />
                                                {output.displayName || output.name}
                                            </Button>
                                        ))}
                                    </div>
                                </div>
                            )}
                        </div>
                    </div>
                )}

                <div className="flex items-start justify-between gap-4 rounded-lg border p-3">
                    <div className="space-y-0.5">
                        <Label htmlFor="api-auto-trigger" className="cursor-pointer text-sm font-medium text-foreground">
                            Auto trigger
                        </Label>
                        <p className="text-xs text-muted-foreground leading-snug">
                            Run automatically whenever the input column receives new data.
                        </p>
                    </div>
                    <Switch
                        id="api-auto-trigger"
                        checked={autoTrigger}
                        onCheckedChange={setAutoTrigger}
                        className="mt-0.5 shrink-0"
                    />
                </div>

                {currentTableId && (
                    <RunConditionSection
                        tableId={currentTableId}
                        tableColumns={allColumns}
                        currentColumnOrder={allColumns.length + 1}
                        initialRunConditions={runConditions}
                        onChange={setRunConditions}
                    />
                )}
            </div>

            <div className="sticky bottom-0 z-10 flex items-center justify-between gap-3 border-t bg-background px-4 py-3">
                {onTry && (
                    <Button
                        size="sm"
                        variant="outline"
                        className="ml-auto h-8 px-3 text-sm"
                        disabled={isSaving || isCreatingTargetTable || !hasAllRequiredInputsMapped || overOutputLimit || needsTargetTable || needsCrmAccount || !!duplicateMappingError || wouldCreateSecondDataSource}
                        onClick={() => handleSaveClick(onTry)}
                    >
                        {tryLabel ?? "Try on 5 rows"}
                    </Button>
                )}
                <Button
                    size="sm"
                    className={`${onTry ? "" : "ml-auto "}h-8 gap-1 px-4 text-sm`}
                    data-tour="action-save-btn"
                    disabled={!onSave || isSaving || isCreatingTargetTable || !hasAllRequiredInputsMapped || overOutputLimit || needsTargetTable || needsCrmAccount || !!duplicateMappingError || wouldCreateSecondDataSource}
                    onClick={() => handleSaveClick()}
                >
                    {isSaving || isCreatingTargetTable ? "Saving…" : v3 ? (existingColumn ? "Save" : "Add column") : existingColumn ? "Save changes" : "Save"}
                    {!isSaving && !isCreatingTargetTable && <ChevronRight className="h-3.5 w-3.5" />}
                </Button>
            </div>

            <CreateColumnDialog
                isOpen={isCreateColumnDialogOpen}
                onClose={() => setCreateColumnInput(null)}
                createColumnInput={createColumnInput}
                computedDisplayName={computedDisplayName}
                newColumnName={newColumnName}
                onNameChange={setNewColumnName}
                isCreatingColumn={isCreatingColumn}
                error={createColumnError}
                onConfirm={handleCreateNewColumn}
            />
        </div>
    );
};

/**
 * Side-panel content for editing an existing action-backed column (processor or
 * datasource). Fetches the action definition, then renders ApiActionDetailView
 * in edit mode, saving via updateActionColumn instead of createColumn.
 */
export const EditActionColumnPanelContent: FC<{
    tableId: string;
    column: TableColumn;
    tableColumns: TableColumn[];
    onClose: () => void;
    onSuccess?: () => void;
    /** Starts row polling after a datasource column's save kicks off a run */
    onPollTableRows?: (pollInterval: number, targetType: string, targetIds: string[], jobId?: string | string[]) => void;
    /** Flag-on enrichment panel: saves the edits, then tries the column on a few rows. */
    onTry?: (columnId: string) => void;
    tryLabel?: string;
}> = ({ tableId, column, tableColumns, onClose, onSuccess, onPollTableRows, onTry, tryLabel }) => {
    const { getAction, runTable, isAuthReady } = useWorkspaceTablesApi();
    const { user } = useUser();
    const activeWorkspace = useActiveWorkspace();
    const { updateActionColumn, isSaving, saveError } = useSaveActionColumn(tableId);
    const [action, setAction] = useState<Action | null>(null);
    const [isLoading, setIsLoading] = useState(true);
    const [loadError, setLoadError] = useState<string | null>(null);

    const actionId = column.actionId || getActionColumnConfig(column)?.action_id;

    useEffect(() => {
        if (!isAuthReady) return;

        // Nothing to fetch without an action id (e.g. a column that isn't action-backed).
        // Stop loading and surface a message instead of spinning forever.
        if (!actionId) {
            setIsLoading(false);
            setLoadError("This column can't be edited here.");
            return;
        }

        let cancelled = false;
        setIsLoading(true);
        setLoadError(null);
        getAction(actionId, tableId)
            .then((res) => {
                if (cancelled) return;
                const resAny = res as unknown as { data?: Action };
                setAction(resAny?.data !== undefined ? resAny.data : (res as Action));
            })
            .catch(() => { if (!cancelled) setLoadError("Failed to load this column's configuration."); })
            .finally(() => { if (!cancelled) setIsLoading(false); });

        return () => { cancelled = true; };
    }, [actionId, tableId, isAuthReady, getAction]);

    const handleTry = async (config: ActionSaveConfig) => {
        if (!action || !onTry) return;
        try {
            await updateActionColumn(column, action, config);
            onSuccess?.();
            onTry(column.id);
        } catch {
            /* apiClient already surfaces an error toast */
        }
    };

    const handleSave = async (config: ActionSaveConfig) => {
        if (!action) return;
        try {
            await updateActionColumn(column, action, config);

            // Datasource columns (e.g. Lead Search) need a run kicked off after their
            // config changes, same as EditColumnModal.handleSave does for the deep-link
            // "Edit Column" path.
            if (
                column.columnType === "datasource" &&
                onPollTableRows &&
                activeWorkspace?.orgId &&
                user?.id
            ) {
                try {
                    const runData = {
                        organizationId: activeWorkspace.orgId,
                        userId: user.id,
                        targetType: "column",
                        columnIds: [column.id],
                        jobType: "table_execution",
                    };
                    const runResponse = await runTable(tableId, runData);
                    // A run over many rows is one job per batch; the column runs until all end.
                    const jobIds = runJobIds(runResponse);
                    if (jobIds.length > 0) {
                        onPollTableRows(2000, "jobColumn", [column.id], jobIds);
                        toast.success(`Running column: ${column.displayName || column.name}...`);
                    }
                } catch (runError: unknown) {
                    console.error("Failed to run column:", runError);
                    toast.error("Failed to run column. Column was updated.");
                }
            }

            onSuccess?.();
            onClose();
        } catch {
            /* apiClient already surfaces an error toast */
        }
    };

    if (isLoading) {
        return (
            <div className="flex flex-1 items-center justify-center py-12">
                <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
            </div>
        );
    }

    if (loadError || !action) {
        return (
            <div className="flex flex-1 flex-col items-center justify-center gap-3 px-6 py-12 text-center">
                <p className="text-sm text-muted-foreground">{loadError ?? "Failed to load this column's configuration."}</p>
                <Button size="sm" variant="outline" onClick={onClose}>Close</Button>
            </div>
        );
    }

    return (
        <ApiActionDetailView
            action={action}
            existingColumn={column}
            existingColumns={tableColumns}
            onSave={handleSave}
            isSaving={isSaving}
            saveError={saveError}
            onColumnCreated={onSuccess}
            onTry={onTry && column.columnType !== "datasource" ? handleTry : undefined}
            tryLabel={tryLabel}
        />
    );
};

"use client";

import { Button } from "@repo/design-system/components/ui/button";
import { Input } from "@repo/design-system/components/ui/input";
import { Separator } from "@repo/design-system/components/ui/separator";
import { ToggleGroup, ToggleGroupItem } from "@repo/design-system/components/ui/toggle-group";
import { ChevronLeft, X } from "lucide-react";
import { useState, useRef, useEffect, type FC } from "react";
import { useIntegrationsApi } from "@/services/integrationsApi";
import type { ImportCreateRequest, ImportUploadResponse, TableColumn } from "@/services/types";
import type { IntegrationProvider } from "@/services/integrationsApi";
import { useActiveWorkspace } from "@/hooks/useActiveWorkspace";
import { useBilling } from "@/store/hooks/useBilling";
import { useBillingEnabled } from "@/providers/CapabilitiesProvider";
import { type ChipCategory, type SubViewHeaderState, ALL_CHIPS, CHIP_LABELS, UpgradeLockView } from "./shared";
import { EditColumnForm } from "./EditColumnForm";
import { WebhookEditPanelContent } from "../../../MenuModalBody/WebhooksModal/WebhookEditPanelContent";
import { HttpColumnForm } from "../../../MenuModalBody/HttpColumnModal/HttpColumnForm";
import { AiColumnPanelContent } from "../../../MenuModalBody/AIColumnModal/AiColumnPanelContent";
import { CreateFormulaColumnModal } from "../../../MenuModalBody/CreateFormulaColumnModal";
import { SourcesTab } from "./SourcesTab";
import { EnrichmentsTab } from "./EnrichmentsTab";
import { ToolsTab } from "./ToolsTab";
import { ExportTab } from "./ExportTab";
import { AllTab } from "./AllTab";
import { ActionPreviewRowContext, type PreviewRow } from "./SlackFieldsInput";

export interface ActionsPanelProps {
    tableId: string;
    existingColumns: TableColumn[];
    onFileUpload: (file: File) => Promise<ImportUploadResponse>;
    onImportComplete: (req: Omit<ImportCreateRequest, "workspaceId">) => Promise<void>;
    onClose: () => void;
    onExportCsv: () => void;
    onActionColumnSaved: () => void;
    onEnrichmentAdded: () => void;
    /** Starts row polling after a datasource column (e.g. Lead Search) kicks off a run */
    onPollTableRows?: (pollInterval: number, targetType: string, targetIds: string[], jobId?: string | string[]) => void;
    /** Increments each time the panel should jump straight to the Enrichments tab (e.g. column-menu "add enrichment") */
    enrichmentRequestId?: number;
    enrichmentRequestDataSemanticType?: string;
    enrichmentRequestColumnOrder?: number;
    /** Deep link: jump to Sources tab and auto-select this provider/action */
    /** Bump to jump to the Sources chip (no provider preselected). */
    sourcesRequestId?: number;
    sourceRequestPackageId?: string;
    sourceRequestActionId?: string;
    /** Deep link: jump to Sources tab and open this sub-view directly (e.g. Guided Setup) */
    sourceRequestSubView?: "csv-import" | "webhook-incoming";
    /** Called once the deep-linked Sources sub-view has been applied, so the parent can clear the
     *  one-shot request and it doesn't re-fire when the Sources tab is later re-activated */
    onSourceSubViewHandled?: () => void;
    /** Opens the "Edit Column" view for a column (used by the Sources tab's existing data source). */
    onOpenEditColumn?: (column: TableColumn) => void;
    /** Opens the "Edit Webhook" view for a webhook config (used by the Sources tab's existing data source). */
    onOpenEditWebhook?: (webhookConfigId: string) => void;
    /** Deep link: when set, bypass the tabs/search UI entirely and show the "Edit Column" view for this column */
    editColumnRequest?: TableColumn | null;
    /** Deep link: when set, bypass the tabs/search UI entirely and show the "Edit Webhook" view for this config id */
    editWebhookConfigId?: string | null;
    /** Deep link: when set, bypass the tabs/search UI entirely and show the "Edit HTTP Column" view for this column */
    editHttpColumnRequest?: TableColumn | null;
    /** Deep link: when set, bypass the tabs/search UI entirely and show "AI Column" creation */
    aiColumnRequest?: { sampleRowData?: Record<string, unknown>; sampleRowId?: string } | null;
    /** Deep link: when set, bypass the tabs/search UI entirely and show "HTTP Column" creation at this position */
    httpColumnCreateRequest?: { columnOrder: number } | null;
    /** Deep link: when set, bypass the tabs/search UI entirely and show "Create Formula" at this position */
    createFormulaRequest?: { referenceColumnId?: string | null; columnOrder: number } | null;
    /** First table row with data; the Slack message preview reads values from it. */
    previewRow?: PreviewRow;
}

const ActionsPanelComponent: FC<ActionsPanelProps> = ({
    tableId,
    existingColumns,
    onFileUpload,
    onImportComplete,
    onClose,
    onExportCsv,
    onActionColumnSaved,
    onEnrichmentAdded,
    onPollTableRows,
    enrichmentRequestId,
    enrichmentRequestDataSemanticType,
    enrichmentRequestColumnOrder,
    sourcesRequestId,
    sourceRequestPackageId,
    sourceRequestActionId,
    sourceRequestSubView,
    onSourceSubViewHandled,
    editColumnRequest,
    editWebhookConfigId,
    editHttpColumnRequest,
    aiColumnRequest,
    httpColumnCreateRequest,
    createFormulaRequest,
    onOpenEditColumn,
    onOpenEditWebhook,
}) => {
    const { getProviders, isAuthReady: isIntegrationsAuthReady } = useIntegrationsApi();
    const activeWorkspace = useActiveWorkspace();
    const workspaceId = activeWorkspace?.id;
    const { subscription } = useBilling();
    const billing = useBillingEnabled();

    // Same gate as the column header's "+" insert menu (useAgColumnDefs.tsx) — only
    // creation is locked; existing HTTP columns stay editable after a downgrade.
    const isHttpColumnLocked = billing && !subscription?.entitlements?.httpApiEnabled;

    const [search, setSearch] = useState('');
    const [activeChip, setActiveChip] = useState<ChipCategory>('all');
    const [subViewHeader, setSubViewHeader] = useState<SubViewHeaderState>(null);
    const searchInputRef = useRef<HTMLInputElement | null>(null);

    // Providers (shared by SourcesTab + ExportTab)
    const [providers, setProviders] = useState<IntegrationProvider[]>([]);
    const [isProvidersLoading, setIsProvidersLoading] = useState(false);
    const providersPreloadedRef = useRef(false);

    // Preload providers on mount — no API pagination, single fetch
    useEffect(() => {
        if (!isIntegrationsAuthReady || providersPreloadedRef.current) return;
        providersPreloadedRef.current = true;

        setIsProvidersLoading(true);
        getProviders()
            .then(res => {
                const all = res.data ?? [];
                setProviders(all.filter(provider => provider.categories?.includes("crm")));
            })
            .catch(() => { setProviders([]); })
            .finally(() => { setIsProvidersLoading(false); });
    }, [isIntegrationsAuthReady, getProviders]);

    // Jump straight to Enrichments when the column-menu "add enrichment" trigger fires
    useEffect(() => {
        if (!enrichmentRequestId) return;
        setActiveChip('enrichments');
        setSubViewHeader(null);
    }, [enrichmentRequestId]);

    useEffect(() => {
        if (!sourcesRequestId) return;
        setActiveChip('source');
        setSubViewHeader(null);
    }, [sourcesRequestId]);

    // Jump straight to Sources when a data-source deep link fires
    useEffect(() => {
        if (!sourceRequestPackageId && !sourceRequestActionId && !sourceRequestSubView) return;
        setActiveChip('source');
        setSubViewHeader(null);
    }, [sourceRequestPackageId, sourceRequestActionId, sourceRequestSubView]);

    const isInAnySubView = subViewHeader !== null;
    const isInDeepLinkView = Boolean(
        editColumnRequest ||
        editWebhookConfigId ||
        editHttpColumnRequest ||
        aiColumnRequest ||
        httpColumnCreateRequest ||
        createFormulaRequest
    );

    // Auto-focus the search input when Actions / Add Enrichment opens (or returns from a sub-view)
    useEffect(() => {
        if (isInDeepLinkView || isInAnySubView) return;
        const frame = requestAnimationFrame(() => {
            searchInputRef.current?.focus({ preventScroll: true });
        });
        return () => cancelAnimationFrame(frame);
    }, [isInDeepLinkView, isInAnySubView, enrichmentRequestId, sourcesRequestId]);

    const handleClose = () => {
        setSearch('');
        setActiveChip('all');
        setSubViewHeader(null);
        onClose();
    };

    const handleChipChange = (chip: ChipCategory) => {
        setActiveChip(chip);
        setSearch('');
        setSubViewHeader(null);
    };

    // Deep-link edit mode: replaces the tabs/search UI entirely with the edit
    // form for the requested column. Entered directly from a column's own
    // "Edit Column" menu item, not from browsing, so there's nothing to go
    // "back" to — the close button just closes the whole panel.
    if (editColumnRequest) {
        return (
            <div className="flex h-full shrink-0 flex-col overflow-hidden border-l bg-background">
                <div className="flex shrink-0 items-center justify-between border-b px-4 py-3">
                    <span className="truncate text-sm font-semibold">
                        Edit column: {editColumnRequest.displayName || editColumnRequest.name}
                    </span>
                    <Button size="icon-sm" variant="ghost" onClick={handleClose} aria-label="Close" className="size-6 shrink-0">
                        <X className="h-4 w-4" />
                    </Button>
                </div>
                <div className="min-h-0 flex-1 overflow-y-auto">
                    <EditColumnForm
                        tableId={tableId}
                        column={editColumnRequest}
                        tableColumns={existingColumns}
                        onClose={handleClose}
                        onSuccess={onActionColumnSaved}
                        onPollTableRows={onPollTableRows}
                    />
                </div>
            </div>
        );
    }

    // Deep-link edit mode: same reasoning as editColumnRequest above. The header
    // title (Incoming vs Outgoing) depends on the fetched config, so it's owned
    // by WebhookEditPanelContent itself rather than duplicated here.
    if (editWebhookConfigId) {
        return (
            <div className="relative flex h-full shrink-0 flex-col overflow-hidden border-l bg-background">
                <div className="absolute top-2.5 right-3 z-10">
                    <Button size="icon-sm" variant="ghost" onClick={handleClose} aria-label="Close">
                        <X className="h-4 w-4" />
                    </Button>
                </div>
                <div className="flex-1 overflow-y-auto overflow-x-hidden">
                    {workspaceId ? (
                        <WebhookEditPanelContent
                            webhookConfigId={editWebhookConfigId}
                            tableId={tableId}
                            workspaceId={workspaceId}
                            onClose={handleClose}
                            onWebhookUpdated={onActionColumnSaved}
                        />
                    ) : (
                        <div className="flex h-full items-center justify-center text-sm text-muted-foreground">
                            Loading workspace...
                        </div>
                    )}
                </div>
            </div>
        );
    }

    // Deep-link edit mode: same reasoning as editColumnRequest above.
    if (editHttpColumnRequest) {
        return (
            <div className="flex h-full shrink-0 flex-col overflow-hidden border-l bg-background">
                <div className="flex shrink-0 items-center justify-between border-b px-4 py-3">
                    <span className="truncate text-sm font-semibold">
                        Edit HTTP column: {editHttpColumnRequest.displayName || editHttpColumnRequest.name}
                    </span>
                    <Button size="icon-sm" variant="ghost" onClick={handleClose} aria-label="Close" className="size-6 shrink-0">
                        <X className="h-4 w-4" />
                    </Button>
                </div>
                <div className="min-h-0 flex-1 overflow-y-auto">
                    <HttpColumnForm
                        tableId={tableId}
                        column={editHttpColumnRequest}
                        tableColumns={existingColumns}
                        columnOrder={editHttpColumnRequest.columnOrder}
                        onSuccess={() => { onActionColumnSaved(); handleClose(); }}
                    />
                </div>
            </div>
        );
    }

    // Deep-link create mode: opened from a column's "insert column" menu (AI Column),
    // which carries a sample row for live prompt preview.
    if (aiColumnRequest) {
        return (
            <div className="flex h-full shrink-0 flex-col overflow-hidden border-l bg-background">
                <AiColumnPanelContent
                    onClose={handleClose}
                    onSuccess={() => { onActionColumnSaved(); handleClose(); }}
                    tableId={tableId}
                    tableColumns={existingColumns}
                    sampleRowData={aiColumnRequest.sampleRowData}
                    sampleRowId={aiColumnRequest.sampleRowId}
                />
            </div>
        );
    }

    // Deep-link create mode: opened from a column's "insert column" menu (HTTP Column),
    // which carries the target insertion position.
    if (httpColumnCreateRequest) {
        return (
            <div className="flex h-full shrink-0 flex-col overflow-hidden border-l bg-background">
                <div className="flex shrink-0 items-center justify-between border-b px-4 py-3">
                    <span className="truncate text-sm font-semibold">HTTP column</span>
                    <Button size="icon-sm" variant="ghost" onClick={handleClose} aria-label="Close" className="size-6 shrink-0">
                        <X className="h-4 w-4" />
                    </Button>
                </div>
                <div className="min-h-0 flex-1 overflow-y-auto">
                    {isHttpColumnLocked ? (
                        <UpgradeLockView description="HTTP columns are not available on your current plan." />
                    ) : (
                        <HttpColumnForm
                            tableId={tableId}
                            tableColumns={existingColumns}
                            columnOrder={httpColumnCreateRequest.columnOrder}
                            onSuccess={() => { onActionColumnSaved(); handleClose(); }}
                        />
                    )}
                </div>
            </div>
        );
    }

    // Deep-link create mode: opened from a column's "insert column" menu (Formula),
    // which carries the reference column and target insertion position.
    if (createFormulaRequest) {
        return (
            <div className="relative flex h-full shrink-0 flex-col overflow-hidden border-l bg-background">
                <Button
                    type="button"
                    size="icon-sm"
                    variant="ghost"
                    onClick={handleClose}
                    aria-label="Close"
                    className="absolute top-2.5 right-3 z-10"
                >
                    <X className="h-4 w-4" />
                </Button>
                <CreateFormulaColumnModal
                    isOpen
                    onClose={handleClose}
                    tableId={tableId}
                    referenceColumnId={createFormulaRequest.referenceColumnId}
                    columnOrder={createFormulaRequest.columnOrder}
                    onSuccess={() => { onActionColumnSaved(); handleClose(); }}
                />
            </div>
        );
    }

    return (
        <div className="flex h-full shrink-0 flex-col overflow-hidden border-l bg-background">
            {/* Sticky header */}
            <div className="flex shrink-0 flex-col bg-background">
                <div className="flex items-center justify-between px-4 py-3">
                    {isInAnySubView ? (
                        <div className="flex items-center gap-2 min-w-0">
                            <Button
                                variant="ghost"
                                size="icon-sm"
                                onClick={subViewHeader!.onBack}
                                aria-label="Back"
                                className="size-6 shrink-0"
                                data-tour="actions-panel-back-btn"
                            >
                                <ChevronLeft className="h-4 w-4" />
                            </Button>
                            {subViewHeader!.icon && (
                                <span className="shrink-0 text-muted-foreground">{subViewHeader!.icon}</span>
                            )}
                            <span className="truncate text-sm font-semibold">{subViewHeader!.title}</span>
                        </div>
                    ) : (
                        <span className="text-sm font-semibold">Actions</span>
                    )}
                    <Button size="icon-sm" variant="ghost" onClick={handleClose} aria-label="Close" className="size-6 shrink-0" data-tour="actions-panel-close-btn">
                        <X className="h-4 w-4" />
                    </Button>
                </div>

                {!isInAnySubView && (
                    <>
                        <div className="px-4 pb-3">
                            <div className="relative">
                                <Input
                                    ref={searchInputRef}
                                    icon="Search"
                                    placeholder="Search by name, category, or keyword…"
                                    value={search}
                                    onChange={(e) => setSearch(e.target.value)}
                                    inputClassName={`text-xs placeholder:text-xs ${search ? 'pr-8' : ''}`}
                                    aria-label="Search actions"
                                    data-tour="actions-search-input"
                                />
                                {search && (
                                    <Button
                                        type="button"
                                        variant="ghost"
                                        size="icon-sm"
                                        onClick={() => setSearch('')}
                                        aria-label="Clear search"
                                        className="absolute right-0.5 top-1/2 -translate-y-1/2"
                                    >
                                        <X className="h-3.5 w-3.5" />
                                    </Button>
                                )}
                            </div>
                        </div>
                        <div className="overflow-x-auto px-4 pb-3 [scrollbar-width:none]">
                            <ToggleGroup
                                type="single"
                                variant="outline"
                                size="sm"
                                aria-label="Action category"
                                value={activeChip}
                                onValueChange={(value) => {
                                    if (value) handleChipChange(value as ChipCategory);
                                }}
                            >
                                {ALL_CHIPS.map((chip) => (
                                    <ToggleGroupItem key={chip} value={chip} className="w-auto flex-none shrink-0 whitespace-nowrap px-3 text-xs">
                                        {CHIP_LABELS[chip]}
                                    </ToggleGroupItem>
                                ))}
                            </ToggleGroup>
                        </div>
                    </>
                )}

                <Separator />
            </div>

            {/* Scrollable content area */}
            <div className="flex-1 min-h-0 overflow-y-auto">
            {/* Tab bodies — always mounted so preloading works */}
            <SourcesTab
                isActive={activeChip === 'source'}
                providers={providers}
                isProvidersLoading={isProvidersLoading}
                workspaceId={workspaceId}
                tableId={tableId}
                existingColumns={existingColumns}
                search={search}
                onFileUpload={onFileUpload}
                onImportComplete={onImportComplete}
                onHeaderChange={setSubViewHeader}
                onActionColumnSaved={onActionColumnSaved}
                onPollTableRows={onPollTableRows}
                requestPackageId={sourceRequestPackageId}
                requestActionId={sourceRequestActionId}
                requestSubView={sourceRequestSubView}
                onSubViewRequestHandled={onSourceSubViewHandled}
                onEditColumn={onOpenEditColumn}
                onEditWebhook={onOpenEditWebhook}
            />
            <EnrichmentsTab
                isActive={activeChip === 'enrichments'}
                allActions={Boolean(enrichmentRequestId)}
                tableId={tableId}
                existingColumns={existingColumns}
                search={search}
                onHeaderChange={setSubViewHeader}
                onActionColumnSaved={onActionColumnSaved}
                onClose={handleClose}
                onEnrichmentAdded={onEnrichmentAdded}
                openRequestId={enrichmentRequestId}
                openRequestDataSemanticType={enrichmentRequestDataSemanticType}
                openRequestColumnOrder={enrichmentRequestColumnOrder}
            />
            <ToolsTab
                isActive={activeChip === 'tools'}
                tableId={tableId}
                existingColumns={existingColumns}
                search={search}
                onHeaderChange={setSubViewHeader}
                onFirstPageLoaded={() => { }}
                onActionColumnSaved={onActionColumnSaved}
                onClose={handleClose}
            />
            <ExportTab
                isActive={activeChip === 'export'}
                providers={providers}
                isProvidersLoading={isProvidersLoading}
                workspaceId={workspaceId}
                tableId={tableId}
                existingColumns={existingColumns}
                search={search}
                onExportCsv={onExportCsv}
                onClose={handleClose}
                onHeaderChange={setSubViewHeader}
                onActionColumnSaved={onActionColumnSaved}
            />
            <AllTab
                isActive={activeChip === 'all'}
                tableId={tableId}
                existingColumns={existingColumns}
                search={search}
                onHeaderChange={setSubViewHeader}
                onActionColumnSaved={onActionColumnSaved}
                onEnrichmentAdded={onEnrichmentAdded}
                onClose={handleClose}
            />
            </div>
        </div>
    );
};

export const ActionsPanel: FC<ActionsPanelProps> = ({ previewRow, ...props }) => (
    <ActionPreviewRowContext.Provider value={previewRow}>
        <ActionsPanelComponent {...props} />
    </ActionPreviewRowContext.Provider>
);

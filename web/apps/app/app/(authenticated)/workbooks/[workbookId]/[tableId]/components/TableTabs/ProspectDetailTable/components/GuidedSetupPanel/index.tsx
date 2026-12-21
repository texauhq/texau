'use client';

import {
  ChevronLeft,
  ChevronRight,
  Database,
  FilePlus2,
  FileSpreadsheet,
  Loader2,
  type LucideIcon,
  Sparkles,
  TableProperties,
  UserSearch,
  Webhook,
  X,
} from 'lucide-react';
import { useState } from 'react';
import { Button } from '@repo/design-system/components/ui/button';
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetTitle,
} from '@repo/design-system/components/ui/sheet';
import type { ImportCreateRequest, ImportUploadResponse, TableColumn, WorkspaceTable } from '@/services/types';
import { CsvImportPanelView } from '../CsvImportPanelView';
import { GuidedCrmFlow, type CrmHeaderState } from './GuidedCrmFlow';
import { CopyFromTablePanelView } from './CopyFromTablePanelView';
import { GuidedWebhookFlow } from './GuidedWebhookFlow';

export type GuidedOption = 'csv' | 'crm' | 'lead-search' | 'webhook' | 'copy' | 'empty';

type SubView = 'main' | 'csv-import' | 'crm' | 'copy' | 'webhook';

type Props = {
  open: boolean;
  /** Name the table will be given when the user picks an option. */
  tableName: string;
  /** Show the "Get data from existing table" option (only when siblings exist). */
  showCopyFromTable: boolean;
  /** True while the table is still being prepared in the background (webhook/empty options). */
  isCreating: boolean;
  onSelect: (option: GuidedOption) => void;
  /** Dismiss the panel without creating a table. Behavior depends on entry mode (see layout). */
  onCancel: () => void;

  // CSV — embedded in-panel (mirrors ActionsPanel/SourcesTab's csv-import subview).
  onFileUpload: (file: File) => Promise<ImportUploadResponse>;
  onCsvImportComplete: (req: Omit<ImportCreateRequest, 'workspaceId'>) => Promise<void>;

  // CRM / Lead Search — embedded in-panel (GuidedCrmFlow: browse real providers/actions, then
  // DataSourceDetail to configure + save).
  resolveTableId: () => Promise<string | null>;
  /**
   * Webhook — deferred table creation that keeps the backend defaults (a starter row), unlike
   * `resolveTableId` (createDefaults=false). A 0-row incoming-webhook table triggers a non-stop
   * row-refetch loop in the live table view, so the webhook flow must not create an empty table.
   */
  resolveWebhookTableId: () => Promise<string | null>;
  onDataSourceSuccess: (
    tableId?: string,
    runInfo?: { columnId: string; jobId: string },
    webhookConfigId?: string,
  ) => void;
  /** Set when the panel opened into the "Lead Search" shortcut, to preselect that action. */
  leadSearchActionId?: string;
  /** Pre-populate the Lead Search form's input fields (e.g. tour mode prefills keyword/limit). */
  leadSearchInitialFormValues?: Record<string, string>;
  /** Tour mode: the optional field chips are shown for demonstration but can't be picked. */
  disableOptionalFieldSelection?: boolean;

  // Get data from existing table — embedded in-panel (CopyFromTablePanelView).
  workbookId: string;
  onCopyComplete: (newTable: WorkspaceTable) => void;
};

type OptionCardProps = {
  icon: LucideIcon;
  title: string;
  description: string;
  onClick: () => void;
  disabled: boolean;
  loading: boolean;
  isNew?: boolean;
  accent?: 'blue' | 'purple';
  dataTour?: string;
};

function OptionCard({
  icon: Icon,
  title,
  description,
  onClick,
  disabled,
  loading,
  isNew,
  accent = 'blue',
  dataTour,
}: OptionCardProps) {
  const accentClasses =
    accent === 'purple'
      ? 'hover:border-primary/24 hover:bg-accent/60 [&_.gs-icon]:text-primary [&_.gs-icon-wrap]:bg-accent'
      : 'hover:border-primary/24 hover:bg-accent/60 [&_.gs-icon]:text-primary [&_.gs-icon-wrap]:bg-accent';

  return (
    <button
      type="button"
      onClick={onClick}
      disabled={disabled}
      data-tour={dataTour}
      className={[
        'group flex w-full items-center gap-3 rounded-xl border border-border bg-card px-3.5 py-3 text-left transition-colors disabled:cursor-not-allowed disabled:opacity-60',
        accentClasses,
      ].join(' ')}
    >
      <span className="gs-icon-wrap flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-muted transition-colors">
        {loading ? (
          <Loader2 className="gs-icon h-[18px] w-[18px] animate-spin text-muted-foreground" />
        ) : (
          <Icon className="gs-icon h-[18px] w-[18px] text-muted-foreground transition-colors" />
        )}
      </span>
      <span className="min-w-0 flex-1">
        <span className="flex items-center gap-1.5">
          <span className="font-semibold text-sm text-foreground">{title}</span>
          {isNew ? (
            <span className="rounded bg-accent px-1.5 py-0.5 font-bold text-xs text-primary uppercase tracking-wide">
              New
            </span>
          ) : null}
        </span>
        <span className="mt-0.5 block text-xs text-muted-foreground leading-snug">{description}</span>
      </span>
      <ChevronRight className="h-4 w-4 shrink-0 text-muted-foreground transition-colors group-hover:text-muted-foreground/80" />
    </button>
  );
}

/**
 * Guided Setup — a docked panel that lets the user choose where a new table's data comes from.
 * Nothing is created until a choice is made. CSV, CRM/Lead Search, Webhook, and
 * Get-data-from-existing-table all drill into an embedded sub-view in place (mirroring the Actions
 * Panel's Sources tab) and defer table creation to their own save step; only Create-empty-table
 * hands off to `onSelect` (it creates the table eagerly and navigates away).
 */
export function GuidedSourcesPanel({
  open,
  tableName,
  showCopyFromTable,
  isCreating,
  onSelect,
  onCancel,
  onFileUpload,
  onCsvImportComplete,
  resolveTableId,
  resolveWebhookTableId,
  onDataSourceSuccess,
  leadSearchActionId,
  leadSearchInitialFormValues,
  disableOptionalFieldSelection,
  workbookId,
  onCopyComplete,
}: Props) {
  const [pendingOption, setPendingOption] = useState<GuidedOption | null>(null);
  const [subView, setSubView] = useState<SubView>('main');
  const [isLeadSearch, setIsLeadSearch] = useState(false);
  const [crmHeader, setCrmHeader] = useState<CrmHeaderState>(null);

  if (!open) {
    return null;
  }

  const handleSelect = (option: GuidedOption) => {
    if (isCreating) {
      return;
    }
    if (option === 'csv') {
      setSubView('csv-import');
      return;
    }
    if (option === 'crm' || option === 'lead-search') {
      setIsLeadSearch(option === 'lead-search');
      setSubView('crm');
      return;
    }
    if (option === 'copy') {
      setSubView('copy');
      return;
    }
    if (option === 'webhook') {
      setSubView('webhook');
      return;
    }
    setPendingOption(option);
    onSelect(option);
  };

  const backToMain = () => {
    setSubView('main');
    setIsLeadSearch(false);
    setCrmHeader(null);
  };

  const loadingFor = (option: GuidedOption) => isCreating && pendingOption === option;

  const activeHeader =
    subView === 'csv-import'
      ? { title: 'Import from CSV', icon: FileSpreadsheet, onBack: backToMain }
      : subView === 'copy'
        ? { title: 'Get data from existing table', icon: TableProperties, onBack: backToMain }
        : subView === 'webhook'
          ? { title: 'Import from Webhook', icon: Webhook, onBack: backToMain }
          : subView === 'crm'
            ? crmHeader
            : null;

  // Matches ActionsPanel's width so Guided Setup feels like the same docked panel, not a
  // narrower standalone widget. Non-modal so the grid stays clickable; outside click and
  // Escape stay blocked: Cancel is the only way out.
  return (
    <Sheet open={open} modal={false}>
      <SheetContent
        side="right"
        aria-label="Guided setup"
        onInteractOutside={(event) => event.preventDefault()}
        onEscapeKeyDown={(event) => event.preventDefault()}
        className="w-[420px] max-w-[90vw] gap-0 border-border bg-background sm:max-w-[420px] [&>button]:hidden"
      >
        {/* Header */}
        <div className="flex items-start gap-2 border-muted border-b px-4 py-3.5">
          {activeHeader ? (
            <>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label="Back"
                onClick={activeHeader.onBack}
                disabled={activeHeader.backDisabled}
                className="-ml-1 h-7 w-7 shrink-0 rounded-lg"
                data-tour="guided-sources-back-btn"
              >
                <ChevronLeft className="h-4 w-4" />
              </Button>
              <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-accent">
                <activeHeader.icon className="h-4 w-4 text-primary" />
              </span>
              <div className="min-w-0 flex-1">
                <SheetTitle className="font-bold text-sm text-foreground">{activeHeader.title}</SheetTitle>
                <SheetDescription className="text-xs text-muted-foreground">Set up "{tableName}"</SheetDescription>
              </div>
            </>
          ) : (
            <>
              <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-accent">
                <Sparkles className="h-4 w-4 text-primary" />
              </span>
              <div className="min-w-0 flex-1">
                <SheetTitle className="font-bold text-sm text-foreground">Set up "{tableName}"</SheetTitle>
                <SheetDescription className="text-xs text-muted-foreground">Choose how you want to fill it</SheetDescription>
              </div>
            </>
          )}
          {/* Explicit close — the panel is intentionally not dismissable by scrim-click or Esc, so
              this button is the only way out and needs to stand out. */}
          <Button
            type="button"
            variant="outline"
            size="icon"
            aria-label="Cancel setup"
            title="Close"
            onClick={onCancel}
            disabled={isCreating}
            className="-mr-1 shrink-0"
          >
            <X className="h-5 w-5" strokeWidth={2.25} />
          </Button>
        </div>

        {subView === 'csv-import' ? (
          <CsvImportPanelView
            onFileUpload={onFileUpload}
            onImportComplete={onCsvImportComplete}
            existingColumns={[] as TableColumn[]}
            tableId=""
            onBack={() => undefined}
          />
        ) : subView === 'crm' ? (
          <GuidedCrmFlow
            mode={isLeadSearch ? 'lead-search' : 'crm'}
            leadSearchActionId={leadSearchActionId}
            leadSearchInitialFormValues={isLeadSearch ? leadSearchInitialFormValues : undefined}
            disableOptionalFieldSelection={disableOptionalFieldSelection}
            resolveTableId={resolveTableId}
            onSuccess={onDataSourceSuccess}
            onHeaderChange={setCrmHeader}
            onExit={backToMain}
          />
        ) : subView === 'copy' ? (
          <CopyFromTablePanelView
            workbookId={workbookId}
            newTableName={tableName}
            onComplete={onCopyComplete}
            onBack={backToMain}
          />
        ) : subView === 'webhook' ? (
          <GuidedWebhookFlow
            tableName={tableName}
            resolveTableId={resolveWebhookTableId}
            onSuccess={onDataSourceSuccess}
            onBack={backToMain}
          />
        ) : (
          <>
            {/* Options */}
            <div className="flex-1 space-y-2.5 overflow-y-auto px-4 py-4">
              <OptionCard
                icon={FileSpreadsheet}
                title="Import from CSV"
                description="Upload a CSV file and map its columns."
                onClick={() => handleSelect('csv')}
                disabled={isCreating}
                loading={loadingFor('csv')}
              />
              <OptionCard
                icon={Database}
                title="Import from CRM"
                description="Pull records from a connected data source."
                onClick={() => handleSelect('crm')}
                disabled={isCreating}
                loading={loadingFor('crm')}
              />
              <OptionCard
                icon={UserSearch}
                title="Lead search"
                description="Find and pull leads directly from a data source."
                onClick={() => handleSelect('lead-search')}
                disabled={isCreating}
                loading={loadingFor('lead-search')}
                dataTour="lead-search-btn"
              />
              <OptionCard
                icon={Webhook}
                title="Import from Webhook"
                description="Receive rows live as events arrive."
                onClick={() => handleSelect('webhook')}
                disabled={isCreating}
                loading={loadingFor('webhook')}
              />
              {showCopyFromTable ? (
                <OptionCard
                  icon={TableProperties}
                  title="Get data from existing table"
                  description="Copy chosen columns from another table in this workbook."
                  onClick={() => handleSelect('copy')}
                  disabled={isCreating}
                  loading={loadingFor('copy')}
                  isNew
                  accent="purple"
                />
              ) : null}
            </div>

            {/* Footer — explicit "Create empty table" */}
            <div className="border-muted border-t p-4">
              <button
                type="button"
                onClick={() => handleSelect('empty')}
                disabled={isCreating}
                className="flex w-full items-center justify-center gap-2 rounded-xl border border-border border-dashed px-4 py-2.5 font-medium text-sm text-muted-foreground transition-colors hover:border-input hover:bg-muted hover:text-foreground disabled:cursor-not-allowed disabled:opacity-60"
              >
                {loadingFor('empty') ? (
                  <Loader2 className="h-4 w-4 animate-spin" />
                ) : (
                  <FilePlus2 className="h-4 w-4" />
                )}
                Create empty table
              </button>
              <p className="mt-2 text-center text-xs text-muted-foreground">Pick an option above to continue.</p>
            </div>
          </>
        )}
      </SheetContent>
    </Sheet>
  );
}

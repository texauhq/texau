'use client';

import { useMoney } from '@/hooks/useMoney';
import { useRole } from '@/hooks/useRole';
import { cellView, providerLabels, texauService, type TexauService } from '@/lib/cells';
import { isRichApiPackage } from '@/lib/richapi';
import { runsOnTexauCredits } from '@/lib/texauServices';
import {
  moneyLine as buildMoneyLine,
  type SpendCheck,
  spendCheck,
  spendToast,
} from '@/billing/money';
import { type Pricing } from '@/lib/money';
import { useConnectRichApi } from '@/components/v3/ConnectRichApiContext';
import { useBillingEnabled, useCapabilities } from '@/providers/CapabilitiesProvider';
import { newIdempotencyKey } from '@/lib/idempotency';
import { plural, runJobIds, runStartFailure } from '@/lib/runPlan';
import type { Action, CellData, RowSelection, TableColumn, TableRowData } from '@/services/types';
import { useRunTableMutation } from '@/store/api/runApi';
import { useUser } from '@/store/hooks/useUser';
import { useActiveWorkspace } from '@/hooks/useActiveWorkspace';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { toast } from '@repo/design-system/components/ui/sonner';
import { Tabs, TabsList, TabsTrigger } from '@repo/design-system/components/ui/tabs';
import { ChevronLeft, Star, X } from 'lucide-react';
import dynamic from 'next/dynamic';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { type ReactNode, type Ref, useEffect, useState } from 'react';
import type { CreditBadge, SubViewHeaderState } from '../ActionsPanel/shared';
import { usePanelSlot } from './panelSlot';

function focusSearch(input: HTMLInputElement | null) {
  if (!input) return;
  // Wait for the panel to dock and the Add column menu to restore focus.
  const frame = requestAnimationFrame(() => input.focus({ preventScroll: true }));
  return () => cancelAnimationFrame(frame);
}

function PanelLoading() {
  return <p className="px-4 py-3 text-muted-foreground text-sm">Loading…</p>;
}

// The flag-off forms load on demand: they are heavy and only this panel's open state needs them.
const EditColumnForm = dynamic(
  () =>
    import('../ActionsPanel/EditColumnForm').then((mod) => mod.EditColumnForm),
  { ssr: false, loading: () => <PanelLoading /> }
);
const EnrichmentsTab = dynamic(
  () =>
    import('../ActionsPanel/EnrichmentsTab').then((mod) => mod.EnrichmentsTab),
  { ssr: false, loading: () => <PanelLoading /> }
);

/** Plain (static) columns have no provider, so their edit panel shows no billing lines. */
export function columnHasProvider(column?: { columnType?: string }): boolean {
  return column !== undefined && column.columnType !== 'static';
}


/** Rows a Try covers (columns.js first5). */
export const TRY_ROWS = 5;

/** One provider line: the provider id and the key it bills, e.g. "your RichAPI key". */
export type EnrichmentProvider = { id: string; key: string };

export type TryResult = { rowId: string; label: string };

const count = new Intl.NumberFormat('en-US');

export function providerBillLine(name: string): string {
  return `Bills your ${name} key.`;
}

/** columns.js:205 keyNote: what TexAu charges and which key the provider bills. */
export function providerLine(key: string, hosted: boolean): string {
  if (key === 'TexAu credits') {
    return 'Runs on TexAu credits.';
  }
  return hosted
    ? `Up to 1 TexAu credit on a match. Bills ${key}.`
    : `Bills ${key}.`;
}

/** Name in "Bills your X key.": RichAPI for TexAu-provided packages, else the package's provider, else the "(Provider)" suffix of the action name. Null (no line) when none is known or the action is a free utility. Never falls back to the action's own name. */
export function billedProviderName(
  action: {
    displayName?: string;
    package?: { displayName?: string; isTexauProvided?: boolean; packageKey?: string };
  },
  richApiRequired = true,
): string | null {
  if (runsOnTexauCredits(action.package?.packageKey, richApiRequired)) return null;
  // Hosted bills TexAu credits, so the RichAPI name is hidden.
  if (action.package?.isTexauProvided === true && (!richApiRequired || isRichApiPackage(action.package))) {
    return richApiRequired ? 'RichAPI' : null;
  }
  // "(Waterfall)" names the strategy, not a provider; every waterfall action runs on RichAPI.
  if (/\(waterfall\)\s*$/i.test(action.displayName ?? '')) return richApiRequired ? 'RichAPI' : null;
  const name =
    action.package?.displayName ||
    action.displayName?.match(/\(([^()]+)\)\s*$/)?.[1]?.trim() ||
    null;
  return name && name.toLowerCase() !== 'utility' ? name : null;
}

/** What GTM users reach for first: email, phone, person and company enrichment, verification. Lower comes first; utilities go last. */
const GTM_RANK: [RegExp, number][] = [
  [/\(utility\)|^(normalize|format|count|extract|identify|clean|remove)\b/i, 9],
  [/linkedin url by/i, 4],
  [/email.*(find|finder)|find.*email/i, 0],
  [/phone|mobile/i, 1],
  [/enrich/i, 2],
  [/verif|validat/i, 3],
  [/linkedin/i, 4],
];
export function gtmRank(name: string | undefined): number {
  return GTM_RANK.find(([re]) => re.test(name ?? ""))?.[1] ?? 5;
}

const FAVORITES_KEY = 'texau.enrichment.favorites';

export type EnrichmentPickerAction = {
  actionKey?: string;
  id?: string;
  displayName?: string;
  description?: string | null;
};

type PickerTab = 'all' | 'suggested' | 'favorites';

function readFavoriteKeys(): string[] {
  if (typeof window === 'undefined') {
    return [];
  }
  try {
    const raw = window.localStorage.getItem(FAVORITES_KEY);
    const parsed: unknown = raw ? JSON.parse(raw) : [];
    if (!Array.isArray(parsed)) {
      return [];
    }
    return parsed.filter((key): key is string => typeof key === 'string');
  } catch {
    return [];
  }
}

function writeFavoriteKeys(keys: string[]) {
  try {
    window.localStorage.setItem(FAVORITES_KEY, JSON.stringify(keys));
  } catch {
    // Storage can be full or blocked. The list in state still updates.
  }
}

function actionMatchesSearch(action: EnrichmentPickerAction, search: string): boolean {
  const query = search.trim().toLowerCase();
  if (!query) {
    return true;
  }
  return [action.displayName, action.description, action.actionKey]
    .filter((part): part is string => Boolean(part))
    .join(' ')
    .toLowerCase()
    .includes(query);
}

/**
 * All / Suggested / Favorites above the enrichment list.
 * Suggested is the GTM rank table, lowest rank first. Favorites are this browser's starred action keys.
 */
export function EnrichmentPicker<T extends EnrichmentPickerAction>({
  actions,
  search,
  onPick,
  renderAction,
  leading = null,
  empty = null,
}: {
  actions: T[];
  search: string;
  onPick?: (action: T) => void;
  renderAction?: (action: T) => ReactNode;
  /** Fixed rows (AI, HTTP, formula). Shown on All only, already filtered by the caller. */
  leading?: ReactNode;
  /** Shown when the active tab has no action rows. */
  empty?: ReactNode;
}) {
  const [tab, setTab] = useState<PickerTab>('all');
  const [favoriteKeys, setFavoriteKeys] = useState<string[]>([]);

  function selectTab(value: string) {
    if (value === 'all' || value === 'suggested' || value === 'favorites') {
      setTab(value);
    }
  }

  useEffect(() => {
    setFavoriteKeys(readFavoriteKeys());
  }, []);

  function toggleFavorite(actionKey: string) {
    toast.success(favoriteKeys.includes(actionKey) ? 'Removed from favorites' : 'Added to favorites');
    setFavoriteKeys((current) => {
      const next = current.includes(actionKey)
        ? current.filter((key) => key !== actionKey)
        : [...current, actionKey];
      writeFavoriteKeys(next);
      return next;
    });
  }

  const matched = actions.filter((action) => actionMatchesSearch(action, search));
  const visible =
    tab === 'suggested'
      ? matched
          .filter((action) => gtmRank(action.displayName) < 5)
          .sort((a, b) => gtmRank(a.displayName) - gtmRank(b.displayName))
      : tab === 'favorites'
        ? favoriteKeys.flatMap((key) => {
            const action = matched.find((item) => item.actionKey === key || item.id === key);
            return action ? [action] : [];
          })
        : matched;
  const emptyFavorites = tab === 'favorites' && favoriteKeys.length === 0;

  return (
    <div className="flex flex-col gap-3">
      <Tabs value={tab} onValueChange={selectTab}>
        <TabsList variant="pill" className="w-full">
          <TabsTrigger value="all">
            All
          </TabsTrigger>
          <TabsTrigger value="suggested">
            Suggested
          </TabsTrigger>
          <TabsTrigger value="favorites">
            Favorites
          </TabsTrigger>
        </TabsList>
      </Tabs>
      {tab === 'all' ? leading : null}
      {emptyFavorites ? (
        <p className="py-8 text-center text-muted-foreground text-sm">
          Star an enrichment to keep it here.
        </p>
      ) : (
        <>
          {visible.map((action) => {
            const actionKey = action.actionKey || action.id;
            const favoriteKey = favoriteKeys.find((key) => key === actionKey || key === action.id);
            const favorited = favoriteKey !== undefined;
            return (
              <div
                key={actionKey}
                className="relative [&>button:first-child]:pr-10"
                data-action-key={actionKey}
              >
                {renderAction ? (
                  renderAction(action)
                ) : (
                  <button
                    type="button"
                    className="w-full text-left text-sm"
                    onClick={() => onPick?.(action)}
                  >
                    {action.displayName}
                  </button>
                )}
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  className="absolute right-2 top-2"
                  aria-pressed={favorited}
                  aria-label={favorited ? 'Remove from favorites' : 'Add to favorites'}
                  disabled={!actionKey}
                  onClick={() => {
                    if (actionKey) toggleFavorite(favoriteKey ?? actionKey);
                  }}
                >
                  <Star
                    aria-hidden="true"
                    className={
                      favorited
                        ? 'h-4 w-4 fill-warning text-warning'
                        : 'h-4 w-4 text-muted-foreground'
                    }
                  />
                </Button>
              </div>
            );
          })}
          {visible.length === 0 ? empty : null}
        </>
      )}
    </div>
  );
}
export const GOALS = ['Waterfalls','People','Company','Email','Phone','Web','AI','CRM','Export','Utilities'] as const;
export type Goal = (typeof GOALS)[number];
const GOAL_RULES: [RegExp, Goal][] = [
  [/\(waterfall\)/i, 'Waterfalls'],
  [/hubspot|salesforce|pipedrive|crm/i, 'CRM'],
  [/export|push|sync to/i, 'Export'],
  [/email/i, 'Email'],
  [/phone|mobile/i, 'Phone'],
  [/company|domain|firmo/i, 'Company'],
  [/person|people|profile|linkedin/i, 'People'],
  [/website|scrape|url|http/i, 'Web'],
  [/\bai\b|gpt|claude|llm/i, 'AI'],
  [/\(utility\)/i, 'Utilities'],
];
/** Picker section for an action: first matching rule on name, package, categories and tags. */
export function actionGoal(
  a: Pick<Action, 'displayName' | 'categories' | 'actionLabels' | 'package'>
): Goal {
  const text = [a.displayName, a.package?.displayName, ...(a.categories ?? []), ...(a.actionLabels?.tags ?? [])].join(' ');
  const name = a.displayName ?? '';
  // "(Utility)" in the name wins over keyword hits such as "URL" in the same name.
  if (/\(utility\)/i.test(name)) return 'Utilities';
  const nameAndPackage = `${name} ${a.package?.displayName ?? ''}`;
  return GOAL_RULES.find(([re]) => re.test(re.source.includes('waterfall') ? name : re.source.includes('crm') ? nameAndPackage : text))?.[1] ?? 'People';
}

/** Groups actions by goal in GOALS order, each group sorted by gtmRank. Empty groups are dropped. */
export function groupByGoal<T extends Pick<Action, 'displayName' | 'categories' | 'actionLabels' | 'package'>>(
  actions: T[]
): [Goal, T[]][] {
  return GOALS.map((g): [Goal, T[]] => [
    g,
    actions.filter((a) => actionGoal(a) === g).sort((x, y) => gtmRank(x.displayName) - gtmRank(y.displayName)),
  ]).filter(([, l]) => l.length > 0);
}

/** Picker badge: "Your key" for BYO actions, else the stored catalogue credits (hosted only). Never an estimate. */
export function actionBadge(
  action: Pick<Action, 'pricingConfig' | 'actionLabels' | 'package'>,
  billing: boolean,
  richApiRequired = true
): CreditBadge | null {
  const texauKey =
    runsOnTexauCredits(action.package?.packageKey, richApiRequired) ||
    (action.package?.isTexauProvided === true && (!richApiRequired || isRichApiPackage(action.package)));
  if (action.actionLabels?.requiresApiKey && !texauKey) {
    return { type: 'key' };
  }
  if (!billing) return null;
  const c = action.pricingConfig?.credits;
  const credits = c?.per_record ?? c?.basic ?? null;
  if (credits === null) return null;
  if (credits === 0) return { type: 'free' };
  return { type: 'paid', amount: credits, unit: c?.per_record != null ? 'record' : 'row' };
}

export function actionCostLabel(
  v3: boolean,
  name: string | null,
  credits: number,
  unit: string,
  hostedMoney: string | null = null
): string {
  if (v3) {
    return hostedMoney ?? '';
  }
  if (credits === 0) {
    return 'Free';
  }
  const noun = credits === 1 ? 'credit' : 'credits';
  return `${credits} ${noun} / ${unit}`;
}

/** hostedMoney: moneyLine() on hosted, null elsewhere. */
export function consumptionLabel(
  v3: boolean,
  credits: number,
  hostedMoney: string | null = null
): string {
  if (v3) {
    return hostedMoney ?? 'Each provider bills its own key.';
  }
  return `${credits} credits per successful enrichment`;
}

/** columns.js tryLabel: the credit ceiling shows on hosted and on legacy plans. */
export function tryLabel(
  pricing: Pricing,
  credits: number | null,
  hosted: boolean
): string {
  if (
    credits === null ||
    credits <= 0 ||
    !(hosted || pricing.model === 'legacy')
  ) {
    return `Try on ${TRY_ROWS} rows`;
  }
  return `Try on ${TRY_ROWS} rows, up to ${plural(credits, 'credit')}`;
}

/** What one tried row shows in the panel. */
export function tryResultLabel(
  cell: CellData | undefined,
  ctx: { provider: string; key: string; billing?: boolean; richApiRequired?: boolean; service?: TexauService | null }
): string {
  const view = cellView(cell, ctx);
  if (view.state === 'found') {
    const value = cell?.value;
    return typeof value === 'string' ? value : JSON.stringify(value);
  }
  if (view.state === 'running') {
    return 'Running';
  }
  if (view.state === 'empty') {
    return 'Waiting to run';
  }
  return view.message ?? 'No result';
}

/** Enrichment spends credits on every pricing model. Actions pay for push, webhooks, schedules and API calls. */
export function balanceLine(left: number | null): string | null {
  if (left === null) {
    return null;
  }
  return left === 1 ? '1 credit left.' : `${count.format(left)} credits left.`;
}

export function confirmDiscard(dirty: boolean): boolean {
  if (!dirty) {
    return true;
  }
  return window.confirm(
    'Discard unsaved changes? The editor has unsaved changes. Opening this closes it and drops them.'
  );
}

export type EnrichmentSlot = {
  columnId?: string;
  draft: boolean;
};

export function enrichmentOpenAction(
  current: EnrichmentSlot | null,
  next: EnrichmentSlot
): 'keep' | 'replace' {
  const sameSaved =
    current !== null &&
    current.draft === false &&
    next.draft === false &&
    current.columnId !== undefined &&
    current.columnId === next.columnId;
  return sameSaved ? 'keep' : 'replace';
}

type EnrichmentPanelViewProps = {
  tableId: string;
  columnId?: string;
  draft?: boolean;
  title: string;
  pricing: Pricing;
  left: number | null;
  moneyLine: string | null;
  hosted: boolean;
  providers: EnrichmentProvider[];
  /** A failed spend check hides Try and shows why. */
  tryBlock?: SpendCheck;
  /** Add mode only: columns.js "Run on N rows after adding" and its cost line. */
  runAfter?: {
    checked: boolean;
    rows: number;
    cost: string;
    onChange: (checked: boolean) => void;
  };
  results?: TryResult[];
  /** Steps back inside the form; without it Back leaves the panel. */
  onBack?: () => void;
  onDelete: (tableId: string, columnId: string) => void;
  onClose: () => void;
  closeButtonRef?: Ref<HTMLButtonElement>;
  canClose?: () => boolean;
  slotOpen?: boolean;
  children?: ReactNode;
};

export function EnrichmentPanelView({
  tableId,
  columnId,
  draft = false,
  title,
  pricing,
  left,
  moneyLine,
  hosted,
  providers,
  tryBlock,
  runAfter,
  results = [],
  onBack,
  onDelete,
  onClose,
  closeButtonRef,
  canClose,
  slotOpen = true,
  children,
}: EnrichmentPanelViewProps) {
  const balance = balanceLine(left);

  function close() {
    if (canClose && !canClose()) return;
    if (draft && columnId) {
      onDelete(tableId, columnId);
    }
    onClose();
  }

  return (
    <div
      {...(slotOpen ? { 'data-panel': 'open' as const } : {})}
      className="flex h-full flex-col border-border border-l bg-background"
    >
      <div className="flex items-start justify-between gap-2 border-border border-b px-4 py-3">
        <div className="flex min-w-0 items-start gap-2">
          {onBack ? (
            <Button
              type="button"
              size="icon-sm"
              variant="ghost"
              onClick={onBack}
              aria-label="Back"
              className="shrink-0"
            >
              <ChevronLeft className="h-4 w-4" />
            </Button>
          ) : null}
          <h2 title={title} className="line-clamp-2 break-words font-semibold text-sm leading-5">{title}</h2>
        </div>
        <Button
          ref={closeButtonRef}
          type="button"
          size="icon-sm"
          variant="ghost"
          onClick={close}
          aria-label="Close"
          className="shrink-0"
        >
          <X className="h-4 w-4" />
        </Button>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto">
        <div className="flex flex-col gap-1 px-4 pt-3 text-sm tabular-nums">
          {moneyLine ? <p>{moneyLine}</p> : null}
          {balance ? <p className="text-muted-foreground">{balance}</p> : null}
          {providers.map((provider) => (
            <p key={provider.id} className="text-muted-foreground text-xs">
              {providerLine(provider.key, hosted)}
            </p>
          ))}
          {tryBlock && !tryBlock.ok ? (
            <p role="alert">
              {tryBlock.message}{' '}
              {tryBlock.action ? (
                <Link className="underline" href={tryBlock.action.href}>
                  {tryBlock.action.label}
                </Link>
              ) : null}
            </p>
          ) : null}
        </div>
        {children}
        {results.length > 0 ? (
          <section
            aria-label="Try results"
            className="border-border border-t px-4 py-3 text-sm"
          >
            <h3 className="mb-2 font-medium">Results</h3>
            <ol className="flex flex-col gap-1">
              {results.map((result, index) => (
                <li key={result.rowId} className="flex gap-2">
                  <span className="text-muted-foreground">Row {index + 1}</span>
                  <span className="truncate">{result.label}</span>
                </li>
              ))}
            </ol>
          </section>
        ) : null}
      </div>
      {runAfter ? (
        <div className="flex flex-col gap-1 border-border border-t px-4 py-3 text-sm">
          <label className="flex items-center gap-2">
            <input
              type="checkbox"
              checked={runAfter.checked}
              disabled={runAfter.rows === 0}
              onChange={(event) => runAfter.onChange(event.target.checked)}
            />
            Run on {count.format(runAfter.rows)} rows after adding
          </label>
          <p className="tabular-nums text-muted-foreground">{runAfter.cost}</p>
        </div>
      ) : null}
    </div>
  );
}

type EnrichmentPanelProps = {
  tableId: string;
  columnId?: string;
  draft?: boolean;
  columns: TableColumn[];
  /** Rows in view order. Try takes the first five. */
  rows: TableRowData[];
  rowCount: number;
  viewSelection?: RowSelection | null;
  dataSemanticType?: string;
  columnOrder?: number;
  onSaved: () => void;
  onRan?: (
    columnIds: string[],
    jobId: string | string[] | undefined,
    willRun: number
  ) => void;
  onPollTableRows?: (
    pollInterval: number,
    targetType: string,
    targetIds: string[],
    jobId?: string | string[]
  ) => void;
  onClose: () => void;
  onDelete: (tableId: string, columnId: string) => void;
  onDirtyChange?: (dirty: boolean) => void;
  closeButtonRef?: Ref<HTMLButtonElement>;
  canClose?: () => boolean;
  /** Called with the new column id after Add column succeeds, so the grid can scroll to it. */
  onColumnAdded?: (columnId: string) => void;
  onEnrichmentAdded?: () => void;
};

/**
 * Flag-on Add and Edit column (columns.js enrichEditor). The form is the
 * flag-off one, so a column saves one way. Try saves the column first, then
 * runs it on the first five rows and lists what came back.
 */
export function EnrichmentPanel({
  tableId,
  columnId,
  draft = false,
  columns,
  rows,
  rowCount,
  viewSelection,
  dataSemanticType,
  columnOrder,
  onSaved,
  onRan,
  onPollTableRows,
  onClose,
  onDelete,
  onDirtyChange,
  closeButtonRef,
  canClose,
  onColumnAdded,
  onEnrichmentAdded,
}: EnrichmentPanelProps) {
  const slotOpen = usePanelSlot('enrichment');
  const money = useMoney();
  const { pricing, left } = money;
  const billing = useBillingEnabled();
  const { richApiRequired } = useCapabilities();
  const { can, deny } = useRole();
  const { user } = useUser();
  const activeWorkspace = useActiveWorkspace();
  const router = useRouter();
  const { openConnectRichApi } = useConnectRichApi();
  const [runTable] = useRunTableMutation();
  const [search, setSearch] = useState('');
  const [header, setHeader] = useState<SubViewHeaderState>(null);
  const [draftId, setDraftId] = useState<string | null>(null);
  const [triedIds, setTriedIds] = useState<string[]>([]);
  const [runAfter, setRunAfter] = useState(false);

  const editId = columnId ?? draftId ?? undefined;
  const column = editId
    ? columns.find((item) => item.id === editId)
    : undefined;
  const hasProvider = columnHasProvider(column);
  const labels = column ? providerLabels(column.action, richApiRequired) : null;
  // The hosted line says that no key is needed. That is not true for a CRM or another tool with its own account.
  const showMoney = editId
    ? !(column && !hasProvider) &&
      (!billing ||
        (column !== undefined &&
          texauService(column, columns, richApiRequired) !== null))
    : !billing || header?.onTexauCredits === true;
  const firstRows = rows.slice(0, TRY_ROWS);
  // 1 credit per successful lookup, so five rows cap at five credits.
  // The estimate endpoint would count rows with inputs filled; add it when the cap misleads.
  const tryCredits = firstRows.length;
  const tryBlock = money.spendCheck(tryCredits);
  const label = tryLabel(pricing, tryCredits, billing);

  function toastBlock(check: Exclude<SpendCheck, { ok: true }>) {
    toast.error(check.message, spendToast(check.action, router.push));
  }

  function start(
    id: string,
    rowIds: string[] | undefined,
    credits: number,
    after?: () => void,
    idempotencyKey = newIdempotencyKey()
  ) {
    if (!can('member')) {
      deny('member');
      return;
    }
    const gate = money.spendCheck(credits);
    if (!gate.ok) {
      toastBlock(gate);
      return;
    }
    const orgId = activeWorkspace?.orgId;
    const userId = user?.id;
    if (!orgId || !userId) {
      return;
    }
    const body: Record<string, unknown> = {
      organizationId: orgId,
      userId,
      targetType: 'column',
      columnIds: [id],
      jobType: 'table_execution',
      onlyEmpty: true,
    };
    if (rowIds) {
      body.rowIds = rowIds;
    } else if (viewSelection) {
      body.selection = viewSelection;
    }
    runTable({ tableId, body, idempotencyKey })
      .unwrap()
      .then((response) => {
        after?.();
        onRan?.([id], runJobIds(response), rowIds?.length ?? rowCount);
      })
      .catch((error: unknown) => {
        const failure = runStartFailure(error, richApiRequired);
        if (failure.kind === 'balance') {
          const balance = spendCheck(1, 0, pricing, true, money.creditsExit);
          if (!balance.ok) {
            toastBlock(balance);
          }
          return;
        }
        if (failure.kind === 'richapi') {
          toast.error(failure.message);
          openConnectRichApi(() =>
            start(id, rowIds, credits, after, idempotencyKey)
          );
          return;
        }
        toast.error(failure.message);
      });
  }

  function tryColumn(id: string) {
    if (!columnId && draftId === null) {
      setDraftId(id);
      onDirtyChange?.(true);
    }
    const rowIds = firstRows.map((row) => row.id);
    start(id, rowIds, rowIds.length, () => setTriedIds(rowIds));
  }

  function added(id: string) {
    onColumnAdded?.(id);
    if (runAfter && rowCount > 0) {
      start(id, undefined, rowCount);
    }
    onClose();
  }

  const tryProps = tryBlock.ok ? { onTry: tryColumn, tryLabel: label } : {};
  const results = column
    ? triedIds.map((rowId) => ({
        rowId,
        label: tryResultLabel(
          rows.find((row) => row.id === rowId)?.[column.id],
          {
            provider: labels?.provider ?? 'The provider',
            key: labels?.key ?? 'your provider key',
            billing,
            richApiRequired,
            service: column ? texauService(column, columns, richApiRequired) : null,
          }
        ),
      }))
    : [];

  let title = header?.title ?? 'Add column';
  let body: ReactNode;
  if (editId) {
    title =
      column && !draftId
        ? `Edit ${column.displayName || column.name}`
        : 'Add column';
    body = column ? (
      <EditColumnForm
        tableId={tableId}
        column={column}
        tableColumns={columns}
        onClose={onClose}
        onSuccess={onSaved}
        onPollTableRows={onPollTableRows}
        {...tryProps}
      />
    ) : (
      <p className="px-4 py-3 text-muted-foreground text-sm">
        Loading the column.
      </p>
    );
  } else {
    body = (
      <>
        {header ? null : (
          <div className="px-4 pt-3">
            <Input
              ref={focusSearch}
              aria-label="Search actions"
              placeholder="Search actions"
              value={search}
              onChange={(event) => setSearch(event.target.value)}
            />
          </div>
        )}
        <EnrichmentsTab
          allActions
          isActive
          tableId={tableId}
          existingColumns={columns}
          search={search}
          onHeaderChange={(next) => {
            setHeader(next);
            onDirtyChange?.(next !== null);
          }}
          onActionColumnSaved={onSaved}
          onClose={onClose}
          openRequestId={
            dataSemanticType || columnOrder !== undefined ? 1 : undefined
          }
          openRequestDataSemanticType={dataSemanticType}
          openRequestColumnOrder={columnOrder}
          onColumnAdded={added}
          onEnrichmentAdded={onEnrichmentAdded}
          onTryColumn={tryBlock.ok ? tryColumn : undefined}
          tryLabel={label}
        />
      </>
    );
  }

  const addCost = runAfter
    ? [
        `${plural(rowCount, 'row')}.`,
        ...money.costLines({ credits: rowCount, lookups: [], aiUsd: 0 }),
      ].join(' ')
    : `${billing ? '0 credits now.' : 'Nothing runs now.'} Run it later from the column menu.`;

  return (
    <EnrichmentPanelView
      tableId={tableId}
      columnId={editId}
      draft={draft || draftId !== null}
      title={title}
      pricing={pricing}
      left={editId && column && !hasProvider ? null : left}
      moneyLine={showMoney ? buildMoneyLine(pricing, !richApiRequired) : null}
      hosted={billing}
      providers={
        hasProvider && column && labels ? [{ id: column.id, key: labels.key }] : []
      }
      tryBlock={tryBlock}
      runAfter={
        editId
          ? undefined
          : {
              checked: runAfter,
              rows: rowCount,
              cost: addCost,
              onChange: setRunAfter,
            }
      }
      results={results}
      onBack={editId ? undefined : header?.onBack}
      onDelete={onDelete}
      onClose={onClose}
      closeButtonRef={closeButtonRef}
      canClose={canClose}
      slotOpen={slotOpen}
    >
      {body}
    </EnrichmentPanelView>
  );
}

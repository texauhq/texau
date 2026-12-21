import { buildWorkflowGraph } from '@/lib/workflowMap/graph';
import { flowOrder } from '@/lib/workflowMap/view';
import { arrayMove } from '@dnd-kit/sortable';
import { NO_VALUE_OPERATORS, type FilterCondition } from '@/components/FilterBuilder';
import type { AdvancedFilter, AdvancedFilterCondition, TableColumn } from '@/services/types';
import { waterfallDataSemanticTypes } from '../constants';

export type QuickView = {
  id: 'has-email' | 'no-email' | 'has-phone' | 'no-phone' | 'errored' | 'enriched';
  label: string;
  conditions: FilterCondition[];
  operator: 'and' | 'or';
};

const EMAIL_TYPES = ['email', 'workEmail', 'personalEmail'];
const PHONE_TYPES = waterfallDataSemanticTypes.filter(t => /phone/i.test(t));

const columnName = (c: TableColumn) => c.displayName ?? c.columnName ?? c.name ?? '';

/** Semantic type wins; the name is only checked when the type is not a match. Email beats phone. */
const kindOf = (c: TableColumn): 'email' | 'phone' | null => {
  // An enrichment parent holds a JSON blob on every row it ran, so it always looks "not empty". Use its output children.
  if (c.columnType === 'processor') return null;
  const t = c.dataSemanticType ?? '';
  if (EMAIL_TYPES.includes(t)) return 'email';
  if (PHONE_TYPES.includes(t)) return 'phone';
  const n = columnName(c);
  if (/e-?mail/i.test(n)) return 'email';
  if (/phone|mobile/i.test(n)) return 'phone';
  return null;
};

export function quickViews(columns: TableColumn[]): QuickView[] {
  const views: QuickView[] = [];
  for (const kind of ['email', 'phone'] as const) {
    const cols = columns.filter(c => kindOf(c) === kind);
    if (!cols.length) continue;
    const make = (pre: 'has' | 'no'): QuickView => ({
      id: `${pre}-${kind}`,
      label: `${pre === 'has' ? 'Has' : 'No'} ${kind}`,
      operator: 'and',
      conditions: cols.map(c => ({
        id: `qv-${pre}-${kind}-${c.id}`,
        columnId: c.id,
        operator: pre === 'has' ? 'is_not_empty' : 'is_empty',
        ...(pre === 'has' && cols.length > 1 ? { orGroup: true } : {}),
      })),
    });
    views.push(make('has'), make('no'));
  }
  const enrich = columns.filter(
    c => (c.processorConfig || c.waterfallGroupId || c.waterfallGroup) && !(c.parentColumnId && (c.waterfallGroupId ?? c.waterfallGroup?.id)),
  ); // waterfall providers are skipped: the parent already reflects the first success
  if (enrich.length) {
    views.push(
      {
        id: 'errored',
        label: 'Errored rows',
        operator: 'and',
        conditions: enrich.map(c => ({ id: `qv-errored-${c.id}`, columnId: c.id, operator: 'failed', ...(enrich.length > 1 ? { orGroup: true } : {}) })),
      },
      {
        id: 'enriched',
        label: 'Fully enriched rows',
        operator: 'and',
        conditions: enrich.map(c => ({ id: `qv-enriched-${c.id}`, columnId: c.id, operator: 'is_not_empty' })),
      },
    );
  }
  return views;
}

export function isConditionComplete(c: FilterCondition): boolean {
  if (!c.columnId) return false;
  if (NO_VALUE_OPERATORS.has(c.operator)) return true;
  if (c.operator === 'is_any_of' || c.operator === 'is_none_of') {
    return !!(c.values?.length || c.value?.trim());
  }
  return !!c.value?.trim();
}

/**
 * Total rows with no filter. The data endpoint's count wins; table metadata is only a fallback
 * (a saved view can load filtered first), and its 0 means unknown because GET /tables/:id never fills rowCount.
 */
export const unfilteredRowTotal = (fromData?: number, fromMeta?: number): number | undefined =>
  fromData ?? (fromMeta || undefined);

export function rowCountLabel(shown: number, total?: number): string {
  const n = (x: number) => x.toLocaleString('en-US');
  if (total !== undefined && total !== shown) return `${n(shown)} of ${n(total)} rows`;
  return `${n(shown)} ${shown === 1 ? 'row' : 'rows'}`;
}

/** Returns only the columns whose order changes after moving `activeId` to the slot of `overId`. */
export function reorderColumns(
  columns: TableColumn[],
  activeId: string,
  overId: string,
): { id: string; columnOrder: number }[] {
  const sorted = [...columns].sort((a, b) => (a.columnOrder ?? 0) - (b.columnOrder ?? 0));
  const from = sorted.findIndex(c => c.id === activeId);
  const to = sorted.findIndex(c => c.id === overId);
  if (from < 0 || to < 0 || from === to) return [];
  return arrayMove(sorted, from, to)
    .map((c, i) => ({ id: c.id, columnOrder: i, prev: c.columnOrder }))
    .filter(x => x.columnOrder !== x.prev)
    .map(({ id, columnOrder }) => ({ id, columnOrder }));
}

function runConditionColumnIds(rc: unknown, out = new Set<string>()): Set<string> {
  if (typeof rc === 'string') {
    try { rc = JSON.parse(rc); } catch { return out; }
  }
  if (!rc || typeof rc !== 'object') return out;
  const f = rc as { conditions?: unknown; groups?: unknown };
  // Saved configs are not schema-checked: ignore anything that is not a list.
  if (Array.isArray(f.conditions)) {
    f.conditions.forEach(c => typeof c?.columnId === 'string' && out.add(c.columnId));
  }
  if (Array.isArray(f.groups)) f.groups.forEach(g => runConditionColumnIds(g, out));
  return out;
}

/**
 * The backend only allows a run condition to use an earlier column, and it checks that on config
 * saves, not on reorder. Returns the name of a column whose new order would break that rule, or null.
 */
export function runConditionConflict(
  columns: TableColumn[],
  changes: { id: string; columnOrder: number }[],
): string | null {
  const order = new Map(columns.map(c => [c.id, c.columnOrder ?? 0]));
  changes.forEach(c => order.set(c.id, c.columnOrder));
  for (const col of columns) {
    // The backend validates run_conditions in all four config blocks.
    const deps = new Set<string>();
    for (const cfg of [col.processorConfig, col.derivedConfig, col.datasourceConfig, col.outConfig]) {
      runConditionColumnIds(cfg?.run_settings?.run_conditions, deps);
    }
    for (const dep of deps) {
      if (order.has(dep) && order.get(dep)! >= order.get(col.id)!) {
        const other = columns.find(c => c.id === dep)!;
        return columnName(other) || dep;
      }
    }
  }
  return null;
}

/** Wraps a filter action so the active saved view is cleared first: any filter edit leaves the view. */
export const resetViewThen = <A extends unknown[], R>(clear: () => void, fn: (...a: A) => R) =>
  (...a: A): R => { clear(); return fn(...a); };


const toApiCondition = (c: FilterCondition): AdvancedFilterCondition => ({
  columnId: c.columnId,
  operator: c.operator as AdvancedFilterCondition['operator'],
  // Multi-value operators carry `values`; the rest carry `value`.
  ...(c.operator === 'is_any_of' || c.operator === 'is_none_of'
    ? { values: c.values ?? c.value?.split(',').map((part) => part.trim()).filter(Boolean) ?? [] }
    : { value: c.value || '' }),
});

/** Flat rules plus an optional OR group (the backend accepts nested `groups`) to the API filter. */
export function toAdvancedFilter(conditions: FilterCondition[], operator: 'and' | 'or'): AdvancedFilter {
  const grouped = conditions.filter(c => c.orGroup);
  if (grouped.length === 0) return { operator, conditions: conditions.map(toApiCondition) };
  return {
    operator: 'and',
    conditions: conditions.filter(c => !c.orGroup).map(toApiCondition),
    groups: [{ operator: 'or', conditions: grouped.map(toApiCondition) }],
  };
}

/** Inverse of toAdvancedFilter. A saved top-level OR becomes a flagged group, so rules added later narrow it. */
export function fromAdvancedFilter(filter: AdvancedFilter): { conditions: FilterCondition[]; operator: 'and' | 'or' } {
  const make = (c: AdvancedFilterCondition, orGroup: boolean): FilterCondition => ({
    id: crypto.randomUUID(),
    columnId: c.columnId,
    operator: c.operator as FilterCondition['operator'],
    value: typeof c.value === 'string' ? c.value : undefined,
    values: c.values as string[] | undefined,
    ...(orGroup ? { orGroup: true } : {}),
  });
  const own = filter.conditions ?? [];
  const group = filter.groups?.length === 1 && filter.groups[0].operator === 'or' && !filter.groups[0].groups?.length ? filter.groups[0] : null;
  if (group && (filter.operator ?? 'and') === 'and') {
    return { operator: 'and', conditions: [...own.map(c => make(c, false)), ...group.conditions.map(c => make(c, true))] };
  }
  if (filter.operator === 'or' && own.length >= 1 && !filter.groups?.length) {
    return { operator: 'and', conditions: own.map(c => make(c, true)) };
  }
  return { operator: filter.operator ?? 'and', conditions: own.map(c => make(c, false)) };
}

export type RightPanel = 'columns' | 'filters' | 'actions';

/** Only one right-sidebar panel is open at a time: opening one closes the others. */
export function panelsAfterOpen(target: RightPanel): Record<RightPanel, boolean> {
  return { columns: target === 'columns', filters: target === 'filters', actions: target === 'actions' };
}

/** Filter button state. Closing the panel keeps rules applied, so the count and active style stay. */
export function filterButtonState(panelOpen: boolean, ruleCount: number) {
  return {
    pressed: panelOpen,
    active: panelOpen || ruleCount > 0,
    label: ruleCount > 0 && !panelOpen ? `Filter · ${ruleCount}` : 'Filter',
  };
}

export type ToolbarMode = 'full' | 'tight' | 'compact';

/** How much of the toolbar fits in `width` px: full, a tighter one with More, or phone-style. */
export function toolbarMode(width: number): ToolbarMode {
  if (width < 800) return 'compact';
  if (width < 1060) return 'tight';
  return 'full';
}

export const columnsLabel = (visible: number, total: number) => `${visible}/${total}`;

// Build the graph from the selection alone. An unselected dependent must still block deletion.
export function columnDeletionOrder(selected: TableColumn[], tableId: string): TableColumn[] {
  const { nodes, mappings, groups } = buildWorkflowGraph(selected, tableId);
  const edges = mappings.map(({ sourceId, targetId }) => ({ source: sourceId, target: targetId }));
  for (const { parentId, memberIds } of groups) {
    for (const target of memberIds) edges.push({ source: parentId, target });
  }
  const byId = new Map(selected.map(column => [column.id, column]));
  return flowOrder(nodes, edges).reverse().map(node => byId.get(node.id)!);
}

'use client';

import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react';
import { ArrowLeft, Crosshair, Search, Waypoints } from 'lucide-react';
import { getHeaderIconInfoForColumn } from '@/app/(authenticated)/workbooks/[workbookId]/[tableId]/components/TableTabs/components/headerIcons';
import { buildWorkflowGraph, type Group, type WorkflowNode } from '@/lib/workflowMap/graph';
import { projectGraph, searchGraph, trace } from '@/lib/workflowMap/view';
import type { TableColumn } from '@/services/types';
import { WorkflowCanvas, type StepDisplay } from './WorkflowCanvas';
import { WorkflowDetails } from './WorkflowDetails';

export type WorkflowMapProps = {
  open: boolean;
  columns: readonly TableColumn[];
  tableId: string;
  onClose: () => void;
  onShowColumn: (id: string) => void;
  isColumnVisible: (id: string) => boolean;
  initialColumnId?: string;
  onOpenSettings?: (id: string) => void;
  canOpenSettings?: (id: string) => boolean;
};

const buttonClass = 'inline-flex min-h-8 shrink-0 items-center justify-center gap-1.5 rounded-md px-2.5 text-xs font-medium hover:bg-muted focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-40';
const typeLabels: Record<string, string> = {
  static: 'Input', processor: 'Processor', datasource: 'Data source', derived: 'Derived', out: 'Output',
};
const typeTints: Record<string, string> = {
  static: 'var(--soft-yellow)', processor: 'var(--soft-blue)', datasource: 'var(--soft-pink)', derived: 'var(--soft-mint)', out: 'var(--soft-lavender)',
};

type Selection = { kind: 'node' | 'edge'; id: string };

function stepDisplay(column: TableColumn, node: WorkflowNode): StepDisplay {
  const waterfallGroup = Boolean(column.waterfallGroupId || column.waterfallGroup?.id);
  const waterfall = waterfallGroup && node.type === 'derived' && !column.parentColumnId;
  const provider = waterfallGroup && (node.type === 'processor' || node.type === 'datasource');
  const tone = node.type === 'processor' && column.promptId
    ? 'var(--soft-lavender)'
    : waterfall ? 'var(--soft-blue)' : typeTints[node.type] ?? 'var(--muted)';
  return {
    icon: getHeaderIconInfoForColumn(column).icon,
    tint: `color-mix(in srgb, ${tone} 55%, var(--card))`,
    tone,
    type: column.webhookConfigId ? 'Webhook' : waterfall ? 'Waterfall' : provider ? 'Waterfall provider' : typeLabels[node.type] ?? node.type,
  };
}

function expandedAncestors(previous: ReadonlySet<string>, parents: ReadonlyMap<string, string>, id: string) {
  const expanded = new Set(previous);
  const seen = new Set([id]);
  let parent = parents.get(id);
  while (parent && !seen.has(parent)) {
    expanded.add(parent);
    seen.add(parent);
    parent = parents.get(parent);
  }
  return expanded;
}

function WorkflowMapSession({
  open, columns, tableId, onClose, onShowColumn, isColumnVisible, initialColumnId,
  onOpenSettings, canOpenSettings,
}: WorkflowMapProps) {
  // A closed map has no graph work. The session keeps interaction state.
  const graph = useMemo(() => open ? buildWorkflowGraph(columns, tableId) : null, [columns, open, tableId]);
  const nodesById = useMemo(() => new Map(graph?.nodes.map(node => [node.id, node])), [graph]);
  const groupsById = useMemo(() => {
    const groups = new Map<string, Group[]>();
    const parents = new Map<string, string>();
    const owners = new Map<string, Group>();
    for (const group of graph?.groups ?? []) {
      const current = groups.get(group.parentId) ?? [];
      current.push(group);
      groups.set(group.parentId, current);
      for (const member of group.memberIds) {
        parents.set(member, group.parentId);
        owners.set(member, group);
      }
    }
    return { groups, parents, owners };
  }, [graph]);
  const [selection, setSelection] = useState<Selection | null>(null);
  const [expanded, setExpanded] = useState<ReadonlySet<string>>(() => new Set());
  const [focused, setFocused] = useState(false);
  const [query, setQuery] = useState('');
  const rootRef = useRef<HTMLElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const backRef = useRef<HTMLButtonElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  const pendingFocus = useRef<Selection | null>(null);
  const initialTrace = useRef<string>(undefined);

  const view = useMemo(() => graph ? projectGraph(graph, expanded) : null, [expanded, graph]);
  const displays = useMemo(() => {
    const values = new Map<string, StepDisplay>();
    if (!graph || !view) return values;
    const diagnosticCounts = new Map<string, number>();
    for (const diagnostic of graph.diagnostics) {
      const target = view.visibleById.get(diagnostic.targetId);
      if (target) diagnosticCounts.set(target, (diagnosticCounts.get(target) ?? 0) + 1);
    }
    for (const column of columns) {
      const node = nodesById.get(column.id);
      if (!node) continue;
      const base = stepDisplay(column, node);
      const nodeGroups = groupsById.groups.get(node.id) ?? [];
      let groupLabel: string | undefined;
      if (nodeGroups.length > 0 && !expanded.has(node.id)) {
        const waterfallGroup = nodeGroups.find(group => group.kind === 'waterfall');
        const targetGroup = waterfallGroup ?? nodeGroups[0];
        const count = targetGroup.memberIds.length;
        const unit = targetGroup.kind === 'waterfall'
          ? (count === 1 ? 'provider' : 'providers')
          : (count === 1 ? 'output' : 'outputs');
        groupLabel = `${count} ${unit}`;
      }
      values.set(column.id, {
        ...base,
        diagnosticCount: diagnosticCounts.get(node.id) ?? 0,
        groupLabel,
      });
    }
    return values;
  }, [columns, expanded, graph, groupsById.groups, nodesById, view]);
  const selectedNode = selection?.kind === 'node' ? nodesById.get(selection.id) : undefined;
  const selectedEdge = selection?.kind === 'edge' ? view?.edges.find(edge => edge.id === selection.id) : undefined;
  const branch = useMemo(() => {
    if (!view || !graph) return null;
    if (selectedNode) return trace(view, selectedNode.id, graph.groups);
    if (selectedEdge) return new Set([
      ...trace(view, selectedEdge.source, graph.groups),
      ...trace(view, selectedEdge.target, graph.groups),
    ]);
    return null;
  }, [graph, selectedEdge, selectedNode, view]);

  useEffect(() => {
    if (!open || !initialColumnId || !nodesById.has(initialColumnId)) {
      initialTrace.current = undefined;
      return;
    }
    if (initialTrace.current === initialColumnId) return;
    initialTrace.current = initialColumnId;
    setExpanded(previous => expandedAncestors(previous, groupsById.parents, initialColumnId));
    setSelection({ kind: 'node', id: initialColumnId });
    setFocused(true);
    setQuery('');
  }, [groupsById.parents, initialColumnId, nodesById, open]);

  useEffect(() => {
    if (open && (selectedNode || selectedEdge)) closeRef.current?.focus({ preventScroll: true });
  // Metadata refreshes can replace selected nodes. Keep focus on the active control.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, selection]);

  useEffect(() => {
    if (open && selection && !selectedNode && !selectedEdge) {
      setSelection(null);
      setFocused(false);
    }
  }, [open, selectedEdge, selectedNode, selection]);

  useLayoutEffect(() => {
    const restored = pendingFocus.current;
    if (!open || selection || !restored) return;
    pendingFocus.current = null;
    const attribute = restored.kind === 'edge' ? 'data-workflow-edge' : 'data-workflow-step';
    const target = Array.from(rootRef.current?.querySelectorAll<HTMLElement>(`[${attribute}]`) ?? [])
      .find(element => element.getAttribute(attribute) === restored.id);
    (target ?? searchRef.current ?? backRef.current)?.focus({ preventScroll: true });
  }, [open, selection]);

  const selectNode = useCallback((id: string) => setSelection({ kind: 'node', id }), []);
  const selectEdge = useCallback((id: string) => setSelection({ kind: 'edge', id }), []);

  if (!open || !graph || !view) return null;

  function reveal(id: string) {
    setExpanded(previous => expandedAncestors(previous, groupsById.parents, id));
    selectNode(id);
    setQuery('');
  }

  function toggleGroup(id: string) {
    const next = new Set(expanded);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    setExpanded(next);
  }

  function closeDetails() {
    pendingFocus.current = selection;
    setFocused(false);
    setSelection(null);
  }

  function handleEscape(event: KeyboardEvent) {
    if (event.key !== 'Escape' || event.defaultPrevented) return;
    event.preventDefault();
    event.stopPropagation();
    if (query) {
      setQuery('');
      searchRef.current?.focus();
    } else if (selectedNode || selectedEdge) closeDetails();
    else onClose();
  }

  const showResults = Boolean(query.trim());
  const matches = showResults ? searchGraph(graph, query).flatMap(id => nodesById.get(id) ?? []) : [];

  return (
    <section ref={rootRef} aria-label="Workflow" onKeyDown={handleEscape} className="relative flex h-full min-h-0 min-w-0 flex-col overflow-hidden bg-background">
      <header className="relative z-40 flex shrink-0 flex-wrap items-center gap-x-3 gap-y-2 border-b bg-card px-3 py-2 sm:px-4">
        <button ref={backRef} type="button" className={`${buttonClass} -ml-1`} onClick={onClose}><ArrowLeft size={15} aria-hidden="true" />Back to table</button>
        <span className="hidden h-5 w-px bg-border sm:block" />
        <h1 className="hidden items-center gap-1.5 text-sm font-semibold sm:flex"><Waypoints size={15} className="text-primary" aria-hidden="true" />Workflow</h1>
        {view.nodes.length > 0 && (
          <div className="hidden items-center gap-1.5 text-xs md:flex">
            <span className="rounded-full bg-muted px-2 py-0.5 font-medium text-muted-foreground tabular-nums">
              {view.nodes.length} {view.nodes.length === 1 ? 'step' : 'steps'}
            </span>
            {graph.diagnostics.length > 0 && (
              <span className="rounded-full bg-destructive-soft px-2 py-0.5 font-medium text-destructive tabular-nums">
                {graph.diagnostics.length} {graph.diagnostics.length === 1 ? 'warning' : 'warnings'}
              </span>
            )}
          </div>
        )}
        <div className="relative order-last w-full sm:order-none sm:ml-auto sm:w-[min(100%,240px)]">
          <Search size={14} className="pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
          <input ref={searchRef} type="search" aria-label="Search columns or fields" placeholder="Search columns or fields…" value={query} onChange={event => setQuery(event.target.value)} onKeyDown={event => {
            if (event.key === 'Enter' && matches.length > 0) {
              event.preventDefault();
              reveal(matches[0].id);
            }
          }} className="h-8 w-full rounded-md border bg-background pr-2 pl-8 text-xs focus-visible:outline-2 focus-visible:outline-ring" />
          {showResults && <div className="absolute inset-x-0 top-full z-50 mt-1.5 max-h-72 overflow-y-auto rounded-lg border bg-popover p-1 text-popover-foreground shadow-md">
            {matches.length ? <ul aria-label="Search results">
              {matches.map(node => {
                const parent = groupsById.parents.get(node.id);
                return <li key={node.id}><button type="button" onClick={() => reveal(node.id)} className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring">
                  <span className="shrink-0 text-muted-foreground" aria-hidden="true">{displays.get(node.id)?.icon}</span>
                  <span className="min-w-0 flex-1 truncate font-medium">{node.label}</span>
                  {parent && <span className="max-w-[45%] truncate text-muted-foreground">{nodesById.get(parent)?.label}</span>}
                </button></li>;
              })}
            </ul> : <p role="status" className="p-2 text-xs text-muted-foreground">No matching columns or fields.</p>}
          </div>}
        </div>
        <button
          type="button"
          disabled={!branch}
          className={`${buttonClass} ml-auto border sm:ml-0 ${focused ? 'border-primary bg-running-soft text-running hover:bg-running-soft/80' : ''}`}
          onClick={() => setFocused(value => !value)}
        >
          <Crosshair size={13} aria-hidden="true" />{focused ? 'Show all' : 'Focus'}
        </button>
      </header>
      {!view.nodes.length ? (
        <div className="grid min-h-0 flex-1 place-content-center justify-items-center gap-2 bg-muted/25 p-6 text-center">
          <Waypoints size={22} className="text-muted-foreground" aria-hidden="true" />
          <h2 className="text-sm font-semibold">No workflow steps</h2>
          <p className="text-xs text-muted-foreground">This table has no columns to map.</p>
        </div>
      ) : (
        <>
          <div className="relative flex min-h-0 flex-1 flex-col md:flex-row">
            <WorkflowCanvas view={view} displays={displays} branch={branch} focused={focused && Boolean(branch)}
              selectedNode={selectedNode?.id} selectedEdge={selectedEdge?.id} onSelectNode={selectNode} onSelectEdge={selectEdge} />
            {(selectedNode || selectedEdge) && <WorkflowDetails
              closeRef={closeRef} node={selectedNode} edge={selectedEdge} diagnostics={graph.diagnostics} view={view} nodesById={nodesById}
              groups={selectedNode ? groupsById.groups.get(selectedNode.id) ?? [] : []}
              owner={selectedNode ? groupsById.owners.get(selectedNode.id) : undefined}
              display={selectedNode ? displays.get(selectedNode.id) : undefined}
              expanded={Boolean(selectedNode && expanded.has(selectedNode.id))}
              onToggleGroup={() => selectedNode && toggleGroup(selectedNode.id)}
              onShowColumn={onShowColumn} isColumnVisible={isColumnVisible}
              onOpenSettings={selectedNode && canOpenSettings?.(selectedNode.id) ? onOpenSettings : undefined}
              onFollow={reveal} onClose={closeDetails}
            />}
          </div>
        </>
      )}
    </section>
  );
}

export function WorkflowMap(props: WorkflowMapProps) {
  return <WorkflowMapSession key={props.tableId} {...props} />;
}

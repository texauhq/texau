import { ArrowDown, ArrowRight, CircleAlert, CornerUpRight, Settings2, X } from 'lucide-react';
import type { Ref } from 'react';
import type { Diagnostic, Group, Mapping, WorkflowNode } from '@/lib/workflowMap/graph';
import type { ProjectedEdge, ProjectedGraph } from '@/lib/workflowMap/view';
import type { StepDisplay } from './WorkflowCanvas';

const reasonLabel: Record<Mapping['reason'], string> = {
  input: 'Input', formula: 'Formula', prompt: 'Prompt', http: 'HTTP', write: 'Write to table',
  condition: 'Condition', dependency: 'Dependency',
};
const diagnosticLabel = {
  missing: 'Missing source column',
  external: 'Source in another table',
  unavailable: 'Source details unavailable',
};
const actionClass = 'inline-flex min-h-8 items-center justify-center gap-1.5 rounded-md border px-2.5 text-xs font-medium hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-50';

type WorkflowDetailsProps = {
  node?: WorkflowNode;
  edge?: ProjectedEdge;
  diagnostics: readonly Diagnostic[];
  view: ProjectedGraph;
  nodesById: ReadonlyMap<string, WorkflowNode>;
  groups: readonly Group[];
  owner?: Group;
  display?: StepDisplay;
  expanded: boolean;
  onToggleGroup: () => void;
  isColumnVisible: (id: string) => boolean;
  onShowColumn: (id: string) => void;
  onOpenSettings?: (id: string) => void;
  onFollow: (id: string) => void;
  onClose: () => void;
  closeRef: Ref<HTMLButtonElement>;
};

export function WorkflowDetails({
  node, edge, diagnostics, view, nodesById, groups, owner, display, expanded, onToggleGroup, isColumnVisible,
  onShowColumn, onOpenSettings, onFollow, onClose, closeRef,
}: WorkflowDetailsProps) {
  const title = node?.label ?? (edge && `${nodesById.get(edge.source)?.label} → ${nodesById.get(edge.target)?.label}`);
  const visible = node ? isColumnVisible(node.id) : true;
  const inputs = node ? view.edges.filter(link => link.target === node.id).flatMap(link => link.mappings) : [];
  const outputs = node ? view.edges.filter(link => link.source === node.id).flatMap(link => link.mappings) : [];
  const internal = node ? view.internalMappings.get(node.id) ?? [] : [];
  const stepDiagnostics = node ? diagnostics.filter(diagnostic => view.visibleById.get(diagnostic.targetId) === node.id) : [];
  const inputMappings = inputs.filter(mapping => mapping.reason !== 'condition' && mapping.reason !== 'dependency');
  const conditions = inputs.filter(mapping => mapping.reason === 'condition');
  const dependencies = inputs.filter(mapping => mapping.reason === 'dependency');

  function endpoint(id: string) {
    return (
      <button type="button" onClick={() => onFollow(id)} data-workflow-follow={id} className="min-w-0 break-words rounded text-left font-medium hover:underline focus-visible:outline-2 focus-visible:outline-ring">
        {nodesById.get(id)?.label}
      </button>
    );
  }

  function mappings(items: readonly Mapping[]) {
    return <ul className="space-y-2">
      {items.map(({ sourceId, sourcePath, targetId, key, label, reason }) => (
        <li key={JSON.stringify([sourceId, sourcePath, targetId, reason, key])} className="space-y-1.5 rounded-lg border bg-background px-3 py-2.5 text-xs">
          <div className="flex items-start gap-1.5">
            <div className="min-w-0">
              {endpoint(sourceId)}
              {sourcePath && <code className="block break-all text-xs text-muted-foreground">{sourcePath}</code>}
            </div>
            <ArrowRight size={13} className="mt-0.5 shrink-0 text-muted-foreground" aria-hidden="true" />
            <div className="min-w-0">{endpoint(targetId)}</div>
          </div>
          <div className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
            <span className="rounded bg-muted px-1.5 py-0.5 font-medium text-muted-foreground">{reasonLabel[reason]}</span>
            {reason !== 'condition' && reason !== 'dependency' && <>
              {label !== key && <span className="break-all">{label}</span>}
              <code className="break-all text-xs text-muted-foreground">{key}</code>
            </>}
          </div>
        </li>
      ))}
    </ul>;
  }

  function section(heading: string, items: readonly Mapping[], empty?: string) {
    if (!items.length && !empty) return null;
    return (
      <section className="space-y-2">
        <h3 className="text-xs font-semibold">{heading}{items.length > 0 && <span className="ml-1.5 font-normal text-muted-foreground" aria-hidden="true">{items.length}</span>}</h3>
        {items.length > 0 ? mappings(items) : <p className="text-xs text-muted-foreground">{empty}</p>}
      </section>
    );
  }

  return (
    <aside aria-label="Workflow details" className="relative z-30 flex max-h-[58%] min-h-0 shrink-0 flex-col overflow-hidden rounded-t-2xl border-t bg-card shadow-[0_-8px_24px_#0001] md:max-h-none md:w-[320px] md:rounded-none md:border-t-0 md:border-l md:shadow-none xl:w-[360px]">
      <div className="flex shrink-0 items-start gap-3 border-b p-4">
        {display && <span aria-hidden="true" className="flex size-9 shrink-0 items-center justify-center rounded-lg border border-border/50" style={{ background: display.tint }}>{display.icon}</span>}
        <div className="min-w-0 flex-1">
          <p className="text-xs leading-4 text-muted-foreground">{edge ? 'Connection' : display?.type ?? node?.type}</p>
          <h2 className="mt-0.5 break-words text-sm leading-5 font-semibold">{title}</h2>
        </div>
        <button ref={closeRef} type="button" onClick={onClose} aria-label="Close details" className="inline-flex size-7 shrink-0 items-center justify-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring"><X size={15} /></button>
      </div>
      {node && (
        <div className="shrink-0 space-y-2 border-b px-4 py-3">
          <div className="flex flex-wrap gap-2">
            <button type="button" className={actionClass} onClick={() => onShowColumn(node.id)} disabled={!visible}><CornerUpRight size={13} aria-hidden="true" />Show in table</button>
            {onOpenSettings && <button type="button" className="inline-flex min-h-8 items-center justify-center gap-1.5 rounded-md bg-primary px-2.5 text-xs font-medium text-primary-foreground hover:bg-primary/90 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring" onClick={() => onOpenSettings(node.id)}><Settings2 size={13} aria-hidden="true" />Open settings</button>}
          </div>
          {!visible && <p className="text-xs leading-relaxed text-muted-foreground">This column is hidden. To show it in the grid, use <strong className="text-foreground">Columns</strong> in the table toolbar.</p>}
        </div>
      )}
      <div className="min-h-0 space-y-5 overflow-y-auto p-4">
        {edge && section('Mappings', edge.mappings)}
        {node && <>
          {owner && (
            <section className="space-y-2">
              <h3 className="text-xs font-semibold">{owner.kind === 'waterfall' ? 'Provider for' : 'Output of'}</h3>
              <div className="rounded-lg border px-3 py-2.5 text-xs">{endpoint(owner.parentId)}</div>
            </section>
          )}
          {groups.length > 0 && (
            <section className="space-y-2">
              <div className="flex items-center justify-between gap-2">
                <h3 className="text-xs font-semibold">Grouped fields</h3>
                <button type="button" className={actionClass} onClick={onToggleGroup} aria-expanded={expanded}>
                  <ArrowDown size={12} aria-hidden="true" />{expanded ? 'Collapse group' : 'Expand group'}
                </button>
              </div>
              {groups.map(group => <div key={group.kind} className="rounded-lg border px-3 py-2.5 text-xs">
                <p className="mb-1.5 font-medium text-muted-foreground">{group.kind === 'waterfall' ? 'Waterfall providers' : 'Outputs'}</p>
                <ul className="space-y-1.5">{group.memberIds.map(id => <li key={id}>{endpoint(id)}</li>)}</ul>
              </div>)}
            </section>
          )}
          {section('Inputs', inputMappings, 'No mapped inputs.')}
          {section('Used by', outputs, 'No dependent steps.')}
          {section('Run conditions', conditions, 'No mapped run conditions.')}
          {section('Run order', dependencies)}
          {section('Mappings within this step', internal)}
          {stepDiagnostics.length > 0 && (
            <section className="space-y-2">
              <h3 className="text-xs font-semibold">Diagnostics</h3>
              <ul className="space-y-2">{stepDiagnostics.map(({ targetId, kind, key }) => (
                <li key={JSON.stringify([targetId, kind, key])} className="flex items-start gap-2 rounded-lg border border-destructive/20 bg-destructive-soft/60 px-3 py-2.5 text-xs text-destructive">
                  <CircleAlert className="mt-0.5 shrink-0" size={14} aria-hidden="true" />
                  <div>
                    {targetId !== node.id && endpoint(targetId)}
                    <p className="font-medium">{diagnosticLabel[kind]}</p>
                    <code className="break-all text-xs opacity-80">{key}</code>
                  </div>
                </li>
              ))}</ul>
            </section>
          )}
        </>}
      </div>
    </aside>
  );
}

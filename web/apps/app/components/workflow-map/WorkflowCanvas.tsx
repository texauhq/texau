import {
  computeDagLayout,
  NODE_HEIGHT,
  NODE_WIDTH,
} from '@/lib/workflowMap/layout';
import type { ProjectedEdge, ProjectedGraph } from '@/lib/workflowMap/view';
import { CircleAlert, Maximize2, Minus, Plus } from 'lucide-react';
import {
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type PointerEvent,
  type ReactNode,
} from 'react';

export type StepDisplay = {
  icon: ReactNode;
  tint: string;
  tone: string;
  type: string;
  diagnosticCount?: number;
  groupLabel?: string;
};

const MIN_ZOOM = 0.55;
const MAX_ZOOM = 1.4;
const ZOOM_STEP = 0.15;

// Labels an edge only when every mapping on it has the same reason.
function edgeTag(edge: ProjectedEdge) {
  if (edge.mappings.every((mapping) => mapping.reason === 'condition')) {
    return 'Condition';
  }
  if (edge.mappings.every((mapping) => mapping.reason === 'dependency')) {
    return 'Dependency';
  }
  return undefined;
}

export function WorkflowCanvas({
  view,
  displays,
  branch,
  focused,
  selectedNode,
  selectedEdge,
  onSelectNode,
  onSelectEdge,
}: {
  view: ProjectedGraph;
  displays: ReadonlyMap<string, StepDisplay>;
  branch: ReadonlySet<string> | null;
  focused: boolean;
  selectedNode?: string;
  selectedEdge?: string;
  onSelectNode: (id: string) => void;
  onSelectEdge: (id: string) => void;
}) {
  const markerId = useId().replace(/:/g, '');
  const viewportRef = useRef<HTMLDivElement>(null);
  const [zoom, setZoom] = useState(1);
  const [panning, setPanning] = useState(false);
  const panOrigin = useRef<{
    pointerId: number;
    x: number;
    y: number;
    scrollLeft: number;
    scrollTop: number;
  } | null>(null);

  const visibleEdges = useMemo(
    () =>
      view.edges.filter(
        (edge) => !focused || (branch?.has(edge.source) && branch.has(edge.target))
      ),
    [branch, focused, view.edges]
  );

  const visibleNodes = useMemo(
    () => view.nodes.filter((node) => !focused || branch?.has(node.id)),
    [branch, focused, view.nodes]
  );

  const layout = useMemo(
    () => computeDagLayout(visibleNodes, visibleEdges),
    [visibleEdges, visibleNodes]
  );

  const labels = useMemo(
    () => new Map(view.nodes.map((node) => [node.id, node.label])),
    [view.nodes]
  );

  const counts = useMemo(() => {
    const incoming = new Map<string, number>();
    const outgoing = new Map<string, number>();
    for (const edge of visibleEdges) {
      incoming.set(edge.target, (incoming.get(edge.target) ?? 0) + 1);
      outgoing.set(edge.source, (outgoing.get(edge.source) ?? 0) + 1);
    }
    return { incoming, outgoing };
  }, [visibleEdges]);

  // Search, reveal and the opening step select items the reader may not see yet.
  useEffect(() => {
    const pressed = Array.from(
      viewportRef.current?.querySelectorAll<HTMLElement>(
        '[data-workflow-step],[data-workflow-edge]'
      ) ?? []
    ).find((element) => element.getAttribute('aria-pressed') === 'true');
    // jsdom has no scrollIntoView, so the call is optional.
    pressed?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' });
  }, [selectedNode, selectedEdge]);

  const clampZoom = (next: number) =>
    Math.round(Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, next)) * 100) / 100;

  function fitToView() {
    const el = viewportRef.current;
    if (!el || layout.width === 0 || layout.height === 0) {
      setZoom(1);
      return;
    }
    const availableW = Math.max(el.clientWidth - 24, 320);
    const availableH = Math.max(el.clientHeight - 24, 240);
    const scale = Math.min(1, availableW / layout.width, availableH / layout.height);
    setZoom(clampZoom(scale));
    el.scrollTo?.({ top: 0, left: 0, behavior: 'smooth' });
  }

  function handlePointerDown(event: PointerEvent<HTMLDivElement>) {
    if (event.button !== 0) return;
    // The content fills the viewport, so a press on the viewport itself is on its scrollbar.
    if (event.target === event.currentTarget) return;
    if ((event.target as HTMLElement).closest('button')) return;
    const el = viewportRef.current;
    if (!el) return;
    panOrigin.current = {
      pointerId: event.pointerId,
      x: event.clientX,
      y: event.clientY,
      scrollLeft: el.scrollLeft,
      scrollTop: el.scrollTop,
    };
    setPanning(true);
    el.setPointerCapture?.(event.pointerId);
  }

  function handlePointerMove(event: PointerEvent<HTMLDivElement>) {
    const origin = panOrigin.current;
    const el = viewportRef.current;
    if (!origin || !el || origin.pointerId !== event.pointerId) return;
    // A release the viewport never saw must not leave the canvas following the pointer.
    if (event.buttons === 0) return handlePointerEnd(event);
    el.scrollLeft = origin.scrollLeft - (event.clientX - origin.x);
    el.scrollTop = origin.scrollTop - (event.clientY - origin.y);
  }

  function handlePointerEnd(event: PointerEvent<HTMLDivElement>) {
    if (panOrigin.current?.pointerId !== event.pointerId) return;
    panOrigin.current = null;
    setPanning(false);
    viewportRef.current?.releasePointerCapture?.(event.pointerId);
  }

  const hasSelection = Boolean(selectedNode || selectedEdge);
  const scaledWidth = Math.max(layout.width * zoom, 320);
  const scaledHeight = Math.max(layout.height * zoom, 280);

  return (
    <div
      className="relative flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--primary) 6%, var(--background))',
      }}
    >
      <div
        ref={viewportRef}
        onPointerDown={handlePointerDown}
        onPointerMove={handlePointerMove}
        onPointerUp={handlePointerEnd}
        onPointerCancel={handlePointerEnd}
        className={`relative min-h-0 min-w-0 flex-1 overflow-auto ${panning ? 'cursor-grabbing select-none' : 'cursor-grab'}`}
        style={{
          backgroundImage:
            'radial-gradient(color-mix(in srgb, var(--primary) 16%, transparent) 1.25px, transparent 1.25px)',
          backgroundSize: '20px 20px',
        }}
      >
        <div
          className="relative"
          style={{
            width: `${scaledWidth}px`,
            height: `${scaledHeight}px`,
            minWidth: '100%',
            minHeight: '100%',
          }}
        >
          <div
            className="relative origin-top-left"
            style={{
              width: `${layout.width}px`,
              height: `${layout.height}px`,
              transform: zoom === 1 ? undefined : `scale(${zoom})`,
            }}
          >
            {/* Curved Bezier SVG Connectors */}
            <svg
              aria-hidden="true"
              width={layout.width}
              height={layout.height}
              className="pointer-events-none absolute inset-0 overflow-visible"
            >
              <defs>
                <marker
                  id={`${markerId}-arrow`}
                  viewBox="0 0 10 10"
                  refX="8"
                  refY="5"
                  markerWidth="6"
                  markerHeight="6"
                  orient="auto-start-reverse"
                >
                  <path d="M 0 1.5 L 8 5 L 0 8.5 z" fill="var(--rule-strong)" />
                </marker>
                <marker
                  id={`${markerId}-arrow-active`}
                  viewBox="0 0 10 10"
                  refX="8"
                  refY="5"
                  markerWidth="6"
                  markerHeight="6"
                  orient="auto-start-reverse"
                >
                  <path d="M 0 1.5 L 8 5 L 0 8.5 z" fill="var(--primary)" />
                </marker>
              </defs>

              {layout.edges.map(({ edge, path }) => {
                const tag = edgeTag(edge);
                const isSelected = selectedEdge === edge.id;
                const inBranch =
                  isSelected ||
                  Boolean(
                    branch &&
                      branch.has(edge.source) &&
                      branch.has(edge.target)
                  );
                const dimmed = hasSelection && !inBranch;
                return (
                  <path
                    key={edge.id}
                    d={path}
                    fill="none"
                    stroke={inBranch ? 'var(--primary)' : 'var(--rule-strong)'}
                    strokeWidth={inBranch ? 2.25 : 1.75}
                    strokeDasharray={tag === 'Condition' ? '5 4' : undefined}
                    opacity={dimmed ? 0.2 : 1}
                    markerEnd={`url(#${markerId}-${inBranch ? 'arrow-active' : 'arrow'})`}
                    className="transition-[stroke,opacity] duration-150"
                  />
                );
              })}
            </svg>

            {/* Clickable Edge Mapping Pills */}
            {layout.edges.map(({ edge, midX, midY }) => {
              const tag = edgeTag(edge);
              const isSelected = selectedEdge === edge.id;
              const inBranch =
                isSelected ||
                Boolean(
                  branch &&
                    branch.has(edge.source) &&
                    branch.has(edge.target)
                );
              const dimmed = hasSelection && !inBranch;
              const count = `${edge.mappings.length} ${edge.mappings.length === 1 ? 'mapping' : 'mappings'}`;
              const shortLabel =
                tag ??
                `${edge.mappings.length} ${edge.mappings.length === 1 ? 'map' : 'maps'}`;

              return (
                <button
                  key={edge.id}
                  type="button"
                  data-workflow-edge={edge.id}
                  aria-label={`${labels.get(edge.source)} to ${labels.get(edge.target)}, ${count}${tag ? `, ${tag}` : ''}`}
                  aria-pressed={isSelected}
                  onClick={() => onSelectEdge(edge.id)}
                  style={{ left: `${midX}px`, top: `${midY}px` }}
                  className={`absolute z-10 -translate-x-1/2 -translate-y-1/2 rounded-full border px-2 py-0.5 text-xs font-semibold shadow-xs transition-all focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring ${
                    isSelected
                      ? 'border-primary bg-primary text-primary-foreground shadow-sm'
                      : inBranch
                        ? 'border-primary bg-running-soft text-running hover:bg-running-soft/80'
                        : 'border-border bg-card text-muted-foreground hover:border-primary/50 hover:text-foreground'
                  } ${dimmed ? 'opacity-25' : ''}`}
                >
                  {shortLabel}
                </button>
              );
            })}

            {/* Positioned DAG Node Cards */}
            <ul aria-label="Workflow steps" className="relative m-0 list-none p-0">
              {layout.nodes.map(({ node, x, y }) => {
                const display = displays.get(node.id);
                const isSelected = selectedNode === node.id;
                const inBranch = !hasSelection || Boolean(branch?.has(node.id));
                const inCount = counts.incoming.get(node.id) ?? 0;
                const outCount = counts.outgoing.get(node.id) ?? 0;
                const diagnosticCount = display?.diagnosticCount ?? 0;
                const footerText =
                  inCount === 0 && outCount === 0
                    ? 'Standalone step'
                    : inCount === 0
                      ? `Input · ${outCount} out`
                      : outCount === 0
                        ? `${inCount} in · Final`
                        : `${inCount} in · ${outCount} out`;

                return (
                  <li
                    key={node.id}
                    className="absolute"
                    style={{
                      left: `${x}px`,
                      top: `${y}px`,
                      width: `${NODE_WIDTH}px`,
                      height: `${NODE_HEIGHT}px`,
                    }}
                  >
                    <button
                      type="button"
                      data-workflow-step={node.id}
                      aria-label={node.label}
                      aria-pressed={isSelected}
                      onClick={() => onSelectNode(node.id)}
                      style={{
                        borderLeftColor: display?.tone ?? 'var(--border)',
                      }}
                      className={`group relative flex h-full w-full flex-col justify-between rounded-xl border border-l-4 bg-card p-3 text-left transition-all focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring ${
                        isSelected
                          ? 'z-20 border-primary shadow-md ring-2 ring-primary/20'
                          : 'z-10 border-border shadow-xs hover:border-rule-strong hover:shadow-md'
                      } ${!inBranch ? 'opacity-35' : ''}`}
                    >
                      {/* Left input port */}
                      {inCount > 0 && (
                        <span
                          aria-hidden="true"
                          className={`pointer-events-none absolute top-1/2 -left-[8px] size-2.5 -translate-y-1/2 rounded-full border-2 bg-card transition-colors ${
                            isSelected || (hasSelection && inBranch)
                              ? 'border-primary'
                              : 'border-rule-strong'
                          }`}
                        />
                      )}

                      {/* Right output port */}
                      {outCount > 0 && (
                        <span
                          aria-hidden="true"
                          className={`pointer-events-none absolute top-1/2 -right-[6px] size-2.5 -translate-y-1/2 rounded-full border-2 bg-card transition-colors ${
                            isSelected || (hasSelection && inBranch)
                              ? 'border-primary'
                              : 'border-rule-strong'
                          }`}
                        />
                      )}

                      {/* Card Header */}
                      <div className="flex items-start gap-2.5">
                        <span
                          aria-hidden="true"
                          className="flex size-8 shrink-0 items-center justify-center rounded-lg border border-border/60"
                          style={{ background: display?.tint }}
                        >
                          {display?.icon}
                        </span>
                        <div className="min-w-0 flex-1">
                          <div className="flex items-center gap-1.5">
                            <span className="min-w-0 flex-1 truncate text-xs font-semibold text-foreground">
                              {node.label}
                            </span>
                            {diagnosticCount > 0 && (
                              <span
                                title={`${diagnosticCount} ${diagnosticCount === 1 ? 'warning' : 'warnings'}`}
                                className="inline-flex shrink-0 items-center gap-0.5 rounded-full bg-destructive-soft px-1.5 py-0.5 text-xs font-semibold text-destructive"
                              >
                                <CircleAlert size={11} aria-hidden="true" />
                                {diagnosticCount}
                              </span>
                            )}
                          </div>
                          <span className="mt-0.5 block truncate text-xs font-medium text-muted-foreground">
                            {display?.type ?? node.type}
                          </span>
                        </div>
                      </div>

                      {/* Card Footer */}
                      <div className="flex items-center justify-between gap-2 border-t border-border/80 pt-1.5 text-xs text-muted-foreground">
                        <span className="truncate tabular-nums">{footerText}</span>
                        {display?.groupLabel && (
                          <span className="shrink-0 rounded-full bg-running-soft px-1.5 py-0.5 text-xs font-medium text-running">
                            {display.groupLabel}
                          </span>
                        )}
                      </div>
                    </button>
                  </li>
                );
              })}
            </ul>
          </div>
        </div>
      </div>

      {/* Bottom-left Floating Zoom Controls & Legend */}
      <div className="pointer-events-none absolute bottom-3 left-3 z-20 flex flex-wrap items-center gap-2">
        <div className="pointer-events-auto flex items-center gap-0.5 rounded-lg border border-border bg-card/95 p-1 text-xs shadow-sm backdrop-blur-xs">
          <button
            type="button"
            aria-label="Zoom out"
            onClick={() => setZoom((z) => clampZoom(z - ZOOM_STEP))}
            disabled={zoom <= MIN_ZOOM}
            className="inline-flex size-6 items-center justify-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring disabled:opacity-40"
          >
            <Minus size={13} aria-hidden="true" />
          </button>
          <button
            type="button"
            aria-label="Reset zoom"
            onClick={() => setZoom(1)}
            className="min-w-10 rounded-md px-1.5 py-0.5 text-center text-xs font-medium tabular-nums text-foreground hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring"
          >
            {Math.round(zoom * 100)}%
          </button>
          <button
            type="button"
            aria-label="Zoom in"
            onClick={() => setZoom((z) => clampZoom(z + ZOOM_STEP))}
            disabled={zoom >= MAX_ZOOM}
            className="inline-flex size-6 items-center justify-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring disabled:opacity-40"
          >
            <Plus size={13} aria-hidden="true" />
          </button>
          <span className="mx-0.5 h-4 w-px bg-border" aria-hidden="true" />
          <button
            type="button"
            aria-label="Fit workflow to view"
            onClick={fitToView}
            className="inline-flex size-6 items-center justify-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring"
          >
            <Maximize2 size={12} aria-hidden="true" />
          </button>
        </div>

        <div className="pointer-events-auto hidden items-center gap-3 rounded-lg border border-border bg-card/95 px-2.5 py-1.5 text-xs text-muted-foreground shadow-sm backdrop-blur-xs sm:flex">
          <span className="inline-flex items-center gap-1.5">
            <span className="inline-block w-4 border-t-2 border-primary" />
            Data
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="inline-block w-4 border-t-2 border-dashed border-muted-foreground" />
            Condition
          </span>
        </div>
      </div>
    </div>
  );
}

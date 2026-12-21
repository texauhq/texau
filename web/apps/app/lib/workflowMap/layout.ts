import type { WorkflowNode } from './graph';
import { flowOrder, type ProjectedEdge } from './view';

export const NODE_WIDTH = 236;
export const NODE_HEIGHT = 96;
export const COL_GAP = 104;
export const ROW_GAP = 28;
export const CANVAS_PADDING = 40;

export type PositionedNode = {
  node: WorkflowNode;
  layer: number;
  x: number;
  y: number;
};

export type PositionedEdge = {
  edge: ProjectedEdge;
  path: string;
  midX: number;
  midY: number;
  sourceX: number;
  sourceY: number;
  targetX: number;
  targetY: number;
};

export type DagLayout = {
  nodes: PositionedNode[];
  edges: PositionedEdge[];
  width: number;
  height: number;
};

/**
 * Computes a deterministic left-to-right layered DAG layout from a projected workflow graph.
 * Uses topological longest-path layering and single-pass barycenter ordering to reduce crossings.
 */
export function computeDagLayout(
  rawNodes: readonly WorkflowNode[],
  rawEdges: readonly ProjectedEdge[],
): DagLayout {
  const ordered = flowOrder(rawNodes, rawEdges);
  if (ordered.length === 0) {
    return { nodes: [], edges: [], width: 0, height: 0 };
  }

  const orderIndex = new Map<string, number>();
  ordered.forEach((node, idx) => orderIndex.set(node.id, idx));

  // Build adjacency for forward edges only (ignoring self-loops and back-edges in cycles).
  const incoming = new Map<string, string[]>();
  const outgoing = new Map<string, string[]>();
  for (const edge of rawEdges) {
    if (edge.source === edge.target) continue;
    const srcIdx = orderIndex.get(edge.source);
    const tgtIdx = orderIndex.get(edge.target);
    if (srcIdx === undefined || tgtIdx === undefined || srcIdx >= tgtIdx) continue;
    incoming.set(edge.target, [...(incoming.get(edge.target) ?? []), edge.source]);
    outgoing.set(edge.source, [...(outgoing.get(edge.source) ?? []), edge.target]);
  }

  // Longest-path layer assignment in topological order.
  const layerOf = new Map<string, number>();
  let maxLayer = 0;
  for (const node of ordered) {
    const parents = incoming.get(node.id) ?? [];
    const layer = parents.length === 0
      ? 0
      : Math.max(...parents.map((p) => (layerOf.get(p) ?? 0) + 1));
    layerOf.set(node.id, layer);
    if (layer > maxLayer) maxLayer = layer;
  }

  // Group nodes by layer.
  const layers: WorkflowNode[][] = Array.from({ length: maxLayer + 1 }, () => []);
  for (const node of ordered) {
    layers[layerOf.get(node.id) ?? 0].push(node);
  }

  // Place disconnected standalone nodes at the bottom of layer 0 so connected chains stay grouped.
  if (layers[0]) {
    layers[0].sort((a, b) => {
      const aConnected = (outgoing.get(a.id)?.length ?? 0) > 0 ? 0 : 1;
      const bConnected = (outgoing.get(b.id)?.length ?? 0) > 0 ? 0 : 1;
      if (aConnected !== bConnected) return aConnected - bConnected;
      return a.order - b.order;
    });
  }

  // Barycenter sort on layers 1..maxLayer to minimize edge crossings.
  const rowIndex = new Map<string, number>();
  layers[0]?.forEach((node, idx) => rowIndex.set(node.id, idx));

  for (let l = 1; l <= maxLayer; l++) {
    const bucket = layers[l];
    const score = new Map<string, number>();
    for (const node of bucket) {
      const parents = incoming.get(node.id) ?? [];
      if (parents.length === 0) {
        score.set(node.id, node.order);
      } else {
        const avg = parents.reduce((sum, p) => sum + (rowIndex.get(p) ?? 0), 0) / parents.length;
        score.set(node.id, avg);
      }
    }
    bucket.sort((a, b) => {
      const diff = (score.get(a.id) ?? 0) - (score.get(b.id) ?? 0);
      return diff !== 0 ? diff : a.order - b.order;
    });
    bucket.forEach((node, idx) => rowIndex.set(node.id, idx));
  }

  // Compute coordinates, vertically centering sparser layers relative to the tallest layer.
  const maxRows = Math.max(...layers.map((bucket) => bucket.length), 1);
  const contentHeight = maxRows * NODE_HEIGHT + (maxRows - 1) * ROW_GAP;
  const positionedById = new Map<string, PositionedNode>();

  for (let l = 0; l <= maxLayer; l++) {
    const bucket = layers[l];
    const layerHeight = bucket.length * NODE_HEIGHT + Math.max(0, bucket.length - 1) * ROW_GAP;
    const offsetY = Math.round((contentHeight - layerHeight) / 2);
    const x = CANVAS_PADDING + l * (NODE_WIDTH + COL_GAP);

    bucket.forEach((node, idx) => {
      const y = CANVAS_PADDING + offsetY + idx * (NODE_HEIGHT + ROW_GAP);
      positionedById.set(node.id, { node, layer: l, x, y });
    });
  }

  // Keep DOM order in topological flowOrder for predictable keyboard traversal.
  const positionedNodes = ordered.map((node) => positionedById.get(node.id)!);

  // Compute smooth cubic Bezier curves and midpoint pill coordinates for each edge.
  const positionedEdges: PositionedEdge[] = [];
  // Control points of each edge, x then y, in step with positionedEdges.
  const curves: [number[], number[]][] = [];
  for (const edge of rawEdges) {
    const src = positionedById.get(edge.source);
    const tgt = positionedById.get(edge.target);
    if (!src || !tgt) continue;

    const sourceX = src.x + NODE_WIDTH;
    const sourceY = src.y + NODE_HEIGHT / 2;
    const targetX = tgt.x;
    const targetY = tgt.y + NODE_HEIGHT / 2;

    const layerSpan = tgt.layer - src.layer;
    let c1x: number;
    let c1y: number;
    let c2x: number;
    let c2y: number;

    if (layerSpan >= 1) {
      const dx = Math.max(48, (targetX - sourceX) * 0.48);
      // The label sits at the curve's midpoint, and cards paint over edges and labels. When the
      // midpoint of an edge that skips a layer lands on a card there, bend the curve into the row
      // gap next to that card. 40 is half the widest label.
      const straightX = (sourceX + targetX) / 2;
      const straightY = (sourceY + targetY) / 2;
      const blocker = layerSpan > 1
        ? positionedNodes.find((item) =>
            item.layer > src.layer && item.layer < tgt.layer
            && straightX > item.x - 40 && straightX < item.x + NODE_WIDTH + 40
            && straightY > item.y - ROW_GAP / 2 && straightY < item.y + NODE_HEIGHT + ROW_GAP / 2)
        : undefined;
      let arcOffset = 0;
      if (blocker) {
        const above = blocker.y - ROW_GAP / 2;
        const below = blocker.y + NODE_HEIGHT + ROW_GAP / 2;
        const lane = straightY - above <= below - straightY ? above : below;
        // Moving both control points by k moves the midpoint by 0.75k.
        arcOffset = Math.round((lane - straightY) / 0.75);
      }
      c1x = sourceX + dx;
      c1y = sourceY + arcOffset;
      c2x = targetX - dx;
      c2y = targetY + arcOffset;
    } else {
      // Back-edge or same-layer edge (cycle fallback): arch cleanly below both cards.
      c1x = sourceX + 56;
      c2x = targetX - 56;
      c1y = c2y = Math.max(sourceY, targetY) + NODE_HEIGHT * 0.85;
    }

    const path = `M ${sourceX} ${sourceY} C ${c1x} ${c1y}, ${c2x} ${c2y}, ${targetX} ${targetY}`;
    curves.push([[sourceX, c1x, c2x, targetX], [sourceY, c1y, c2y, targetY]]);
    positionedEdges.push({ edge, path, midX: 0, midY: 0, sourceX, sourceY, targetX, targetY });
  }

  // A label sits on its curve, at the midpoint when that is free. Crossing edges share a
  // midpoint, so a label that would cover one already placed slides along its own curve.
  // Level edges go first: sliding moves them sideways only.
  const bezier = (t: number, p: number[]) =>
    (1 - t) ** 3 * p[0] + 3 * (1 - t) ** 2 * t * p[1] + 3 * (1 - t) * t ** 2 * p[2] + t ** 3 * p[3];
  const rise = (index: number) => Math.abs(curves[index][1][0] - curves[index][1][3]);
  const taken: { x: number; y: number }[] = [];
  for (const index of curves.map((_, i) => i).sort((a, b) => rise(a) - rise(b))) {
    const [xs, ys] = curves[index];
    const spots = [0.5, 0.3, 0.7].map((t) => ({ x: bezier(t, xs), y: bezier(t, ys) }));
    const spot = spots.find((s) => !taken.some((o) => Math.abs(s.x - o.x) < 72 && Math.abs(s.y - o.y) < 24)) ?? spots[0];
    taken.push(spot);
    positionedEdges[index].midX = spot.x;
    positionedEdges[index].midY = spot.y;
  }

  const width = CANVAS_PADDING * 2 + (maxLayer + 1) * NODE_WIDTH + maxLayer * COL_GAP;
  const height = CANVAS_PADDING * 2 + contentHeight;

  return { nodes: positionedNodes, edges: positionedEdges, width, height };
}

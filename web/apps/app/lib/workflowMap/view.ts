import type { Group, Mapping, WorkflowGraph, WorkflowNode } from './graph';

export type ProjectedEdge = {
  id: string;
  source: string;
  target: string;
  mappings: Mapping[];
};

export type ProjectedGraph = {
  nodes: WorkflowNode[];
  edges: ProjectedEdge[];
  internalMappings: ReadonlyMap<string, Mapping[]>;
  visibleById: ReadonlyMap<string, string>;
  topologyKey: string;
};

// Orders steps so each source comes before its targets. Ties keep column order.
// A cycle cannot be ordered, so the first remaining step is taken to keep the list rendering.
// O(n²) scan, fine for table-sized graphs. Use Kahn's queue past a few thousand columns.
export function flowOrder(
  nodes: readonly WorkflowNode[],
  edges: readonly Pick<ProjectedEdge, 'source' | 'target'>[]
) {
  const sources = new Map<string, string[]>();
  for (const edge of edges) {
    if (edge.source === edge.target) continue;
    sources.set(edge.target, [
      ...(sources.get(edge.target) ?? []),
      edge.source,
    ]);
  }
  const remaining = [...nodes].sort((a, b) => a.order - b.order);
  const done = new Set<string>();
  const ordered: WorkflowNode[] = [];
  while (remaining.length) {
    const ready = remaining.findIndex((node) =>
      (sources.get(node.id) ?? []).every((id) => done.has(id))
    );
    const [node] = remaining.splice(ready === -1 ? 0 : ready, 1);
    ordered.push(node);
    done.add(node.id);
  }
  return ordered;
}

function visibleNodeIds(graph: WorkflowGraph, expanded: ReadonlySet<string>) {
  const nodeIds = new Set(graph.nodes.map(node => node.id));
  const parentByMember = new Map<string, string>();
  for (const { parentId, memberIds } of graph.groups) {
    if (!nodeIds.has(parentId)) continue;
    for (const memberId of memberIds) {
      if (memberId !== parentId && nodeIds.has(memberId)) {
        parentByMember.set(memberId, parentId);
      }
    }
  }

  const visibleById = new Map<string, string>();
  for (const id of [...nodeIds].sort()) {
    const path = new Set<string>();
    let current: string | undefined = id;
    while (current !== undefined && !visibleById.has(current) && !path.has(current)) {
      path.add(current);
      current = parentByMember.get(current);
    }

    // Anchor malformed membership cycles on a visible card.
    if (current !== undefined && path.has(current)) {
      visibleById.set(current, current);
    }

    for (const member of [...path].reverse()) {
      if (visibleById.has(member)) continue;
      const parent = parentByMember.get(member);
      const visibleParent = parent === undefined ? undefined : visibleById.get(parent);
      const collapsed = parent !== undefined && (parent !== visibleParent || !expanded.has(parent));
      visibleById.set(member, collapsed ? (visibleParent ?? member) : member);
    }
  }
  return visibleById;
}

export function projectGraph(graph: WorkflowGraph, expanded: ReadonlySet<string>): ProjectedGraph {
  const visibleById = visibleNodeIds(graph, expanded);
  const nodes = graph.nodes.filter(node => visibleById.get(node.id) === node.id);
  const edgesById = new Map<string, ProjectedEdge>();
  const internalMappings = new Map<string, Mapping[]>();

  for (const mapping of graph.mappings) {
    const source = visibleById.get(mapping.sourceId);
    const target = visibleById.get(mapping.targetId);
    if (source === undefined || target === undefined) continue;
    if (source === target) {
      const mappings = internalMappings.get(source) ?? [];
      mappings.push(mapping);
      internalMappings.set(source, mappings);
      continue;
    }

    const id = JSON.stringify([source, target]);
    const edge = edgesById.get(id) ?? { id, source, target, mappings: [] };
    edge.mappings.push(mapping);
    edgesById.set(id, edge);
  }

  const edgeIds = [...edgesById.keys()].sort();
  const edges = edgeIds.map(id => edgesById.get(id)!);
  const topologyKey = JSON.stringify([nodes.map(node => node.id).sort(), edgeIds]);
  return { nodes, edges, internalMappings, visibleById, topologyKey };
}

function addNeighbor(neighbors: Map<string, string[]>, from: string, to: string) {
  const ids = neighbors.get(from) ?? [];
  ids.push(to);
  neighbors.set(from, ids);
}

function collectReachable(start: string | string[], neighbors: Map<string, string[]>, result: Set<string>) {
  const pending = Array.isArray(start) ? [...start] : [start];
  const visited = new Set(pending);
  while (pending.length > 0) {
    const id = pending.pop()!;
    result.add(id);
    for (const next of neighbors.get(id) ?? []) {
      if (visited.has(next)) continue;
      visited.add(next);
      pending.push(next);
    }
  }
}

export function trace(view: ProjectedGraph, id: string, groups: readonly Group[] = []): Set<string> {
  if (view.visibleById.get(id) !== id) return new Set();

  const upstream = new Map<string, string[]>();
  const downstream = new Map<string, string[]>();
  for (const { source, target } of view.edges) {
    addNeighbor(upstream, target, source);
    addNeighbor(downstream, source, target);
  }

  const children = new Map<string, string[]>();
  const parents = new Map<string, string[]>();
  const providers = new Set<string>();
  for (const { parentId, memberIds, kind } of groups) {
    for (const memberId of memberIds) {
      addNeighbor(children, parentId, memberId);
      addNeighbor(parents, memberId, parentId);
      const parent = view.visibleById.get(parentId);
      const member = view.visibleById.get(memberId);
      if (kind === 'waterfall') providers.add(memberId);
      if (parent && member && parent !== member) {
        // Ownership continues a trace through an expanded card without adding a mapping edge.
        const [source, target] = kind === 'waterfall' ? [member, parent] : [parent, member];
        addNeighbor(upstream, target, source);
        addNeighbor(downstream, source, target);
      }
    }
  }

  const owned = new Set<string>();
  collectReachable(id, children, owned);
  const owners = new Set<string>();
  collectReachable(id, parents, owners);
  const context = new Set<string>();
  for (const owner of owners) collectReachable(owner, children, context);

  // The selected step's own outputs can lead downstream. For group context,
  // keep the owners and the providers' upstream inputs without following their other consumers.
  const visibleIds = (ids: Iterable<string>) => [...ids].flatMap(member => view.visibleById.get(member) ?? []);
  const result = new Set(visibleIds(context));
  const upstreamRoots = new Set([...owned, ...owners]);
  for (const member of context) {
    if (providers.has(member)) upstreamRoots.add(member);
  }
  collectReachable(visibleIds(upstreamRoots), upstream, result);
  collectReachable(visibleIds(owned), downstream, result);
  return result;
}

export function searchGraph(graph: WorkflowGraph, query: string): string[] {
  const term = query.trim().toLowerCase();
  if (!term) return [];

  const matches = new Set<string>();
  for (const { targetId, key } of graph.diagnostics) {
    if (key.toLowerCase().includes(term)) matches.add(targetId);
  }
  for (const { sourceId, sourcePath, targetId, key, label } of graph.mappings) {
    if (key.toLowerCase().includes(term) || label.toLowerCase().includes(term)) {
      matches.add(targetId);
    }
    if (sourcePath?.toLowerCase().includes(term)) {
      matches.add(sourceId);
      matches.add(targetId);
    }
  }
  return graph.nodes
    .filter(node => matches.has(node.id) || node.label.toLowerCase().includes(term))
    .map(node => node.id);
}

import { expect, test } from 'vitest';
import type { WorkflowNode } from './graph';
import { computeDagLayout, NODE_HEIGHT } from './layout';
import type { ProjectedEdge } from './view';

const node = (id: string, order: number): WorkflowNode => ({
  id,
  label: id,
  type: 'processor',
  order,
});

const edge = (source: string, target: string): ProjectedEdge => ({
  id: JSON.stringify([source, target]),
  source,
  target,
  mappings: [{ sourceId: source, targetId: target, key: 'k', label: 'k', reason: 'input' }],
});

test('assigns topological layers left-to-right and computes positive canvas bounds', () => {
  const layout = computeDagLayout(
    [node('a', 0), node('b', 1), node('c', 2), node('d', 3)],
    [edge('a', 'b'), edge('a', 'c'), edge('b', 'd'), edge('c', 'd')],
  );
  const byId = new Map(layout.nodes.map((item) => [item.node.id, item]));
  expect(byId.get('a')?.layer).toBe(0);
  expect(byId.get('b')?.layer).toBe(1);
  expect(byId.get('c')?.layer).toBe(1);
  expect(byId.get('d')?.layer).toBe(2);
  expect(byId.get('a')!.x).toBeLessThan(byId.get('b')!.x);
  expect(byId.get('b')!.x).toBeLessThan(byId.get('d')!.x);
  expect(layout.edges).toHaveLength(4);
  expect(layout.width).toBeGreaterThan(0);
  expect(layout.height).toBeGreaterThan(0);
});

test('keeps the label of an edge that skips a layer off the card in between', () => {
  const layout = computeDagLayout(
    [node('a', 0), node('b', 1), node('c', 2)],
    [edge('a', 'b'), edge('b', 'c'), edge('a', 'c')],
  );
  const between = layout.nodes.find((item) => item.node.id === 'b')!;
  const skip = layout.edges.find((item) => item.edge.id === edge('a', 'c').id)!;
  // The label is about 22px tall and centred on the midpoint.
  const clear = skip.midY + 11 <= between.y || skip.midY - 11 >= between.y + NODE_HEIGHT;
  expect(clear).toBe(true);
});

test('handles cycles and empty graphs without throwing', () => {
  expect(computeDagLayout([], []).nodes).toEqual([]);
  const cyclic = computeDagLayout([node('x', 0), node('y', 1)], [edge('x', 'y'), edge('y', 'x')]);
  expect(cyclic.nodes).toHaveLength(2);
  expect(cyclic.edges).toHaveLength(2);
});

test('keeps the labels of crossing edges apart', () => {
  // Two sources that each feed the same two steps: a -> d and b -> c cross at one point.
  const layout = computeDagLayout(
    [node('a', 0), node('b', 1), node('c', 2), node('d', 3)],
    [edge('a', 'c'), edge('a', 'd'), edge('b', 'c'), edge('b', 'd')],
  );
  const stacked = layout.edges.some((one, index) =>
    layout.edges.slice(index + 1).some((other) =>
      Math.abs(one.midX - other.midX) < 48 && Math.abs(one.midY - other.midY) < 22));
  expect(stacked).toBe(false);
});

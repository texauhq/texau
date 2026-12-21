import { describe, expect, it } from 'vitest';
import type { Mapping, WorkflowGraph } from './graph';
import { projectGraph, searchGraph, trace } from './view';

function mapping(sourceId: string, targetId: string, key: string, overrides: Partial<Mapping> = {}): Mapping {
  return { sourceId, targetId, key, label: key, reason: 'input', ...overrides };
}

function graph(ids: string[], mappings: Mapping[] = [], groups: WorkflowGraph['groups'] = []): WorkflowGraph {
  return {
    nodes: ids.map((id, order) => ({ id, order, label: id, type: 'static' })),
    mappings,
    groups,
    diagnostics: [],
  };
}

describe('projectGraph', () => {
  it('aggregates field mappings for collapsed children and retains mappings within a card', () => {
    const first = mapping('first', 'target', 'first_field');
    const second = mapping('second', 'target', 'second_field');
    const internal = mapping('first', 'second', 'internal_field');
    const workflow = graph(['group', 'first', 'second', 'target'], [first, second, internal], [
      { parentId: 'group', memberIds: ['first', 'second'], kind: 'outputs' },
    ]);

    const collapsed = projectGraph(workflow, new Set());
    expect(collapsed.nodes.map(node => node.id)).toEqual(['group', 'target']);
    expect(collapsed.edges.find(edge => edge.target === 'target')?.mappings).toEqual([first, second]);
    expect(collapsed.internalMappings.get('group')).toEqual([internal]);

    const expanded = projectGraph(workflow, new Set(['group']));
    expect(expanded.edges.map(({ source, target }) => [source, target])).toEqual([
      ['first', 'second'],
      ['first', 'target'],
      ['second', 'target'],
    ]);
    expect(trace(expanded, 'group')).toEqual(new Set(['group']));
    expect(expanded.topologyKey).not.toBe(collapsed.topologyKey);
  });

  it('resolves nested groups and both group kinds owned by a single parent', () => {
    const workflow = graph(['parent', 'provider', 'output', 'provider_field', 'target'], [
      mapping('provider_field', 'target', 'provider_field'),
      mapping('output', 'target', 'output'),
    ], [
      { parentId: 'parent', memberIds: ['provider'], kind: 'waterfall' },
      { parentId: 'parent', memberIds: ['output'], kind: 'outputs' },
      { parentId: 'provider', memberIds: ['provider_field'], kind: 'outputs' },
    ]);
    const collapsed = projectGraph(workflow, new Set(['provider']));
    expect(collapsed.nodes.map(node => node.id)).toEqual(['parent', 'target']);
    expect(collapsed.visibleById.get('provider_field')).toBe('parent');
    expect(collapsed.edges[0]?.mappings).toEqual(workflow.mappings);

    const openedParent = projectGraph(workflow, new Set(['parent']));
    expect(openedParent.nodes.map(node => node.id)).toEqual(['parent', 'provider', 'output', 'target']);
    expect(openedParent.visibleById.get('provider_field')).toBe('provider');
    expect(openedParent.edges.find(edge => edge.source === 'provider')?.mappings).toEqual(workflow.mappings.slice(0, 1));
  });

  it('keeps cyclic group membership projectable', () => {
    const workflow = graph(['a', 'b', 'c'], [mapping('b', 'c', 'field')], [
      { parentId: 'a', memberIds: ['b'], kind: 'outputs' },
      { parentId: 'b', memberIds: ['a'], kind: 'outputs' },
    ]);
    const view = projectGraph(workflow, new Set());

    expect(view.nodes.map(node => node.id)).toEqual(['a', 'c']);
    expect(view.edges.map(edge => [edge.source, edge.target])).toEqual([['a', 'c']]);
  });
});

describe('trace', () => {
  it('visits both directions through cycles and leaves disconnected inputs out', () => {
    const workflow = graph(['email', 'linkedin', 'profile', 'isolated'], [
      mapping('email', 'linkedin', 'email'),
      mapping('linkedin', 'profile', 'profile_linkedin_url'),
      mapping('profile', 'linkedin', 'profile'),
    ]);

    const view = projectGraph(workflow, new Set());
    expect(trace(view, 'email')).toEqual(new Set(['email', 'linkedin', 'profile']));
    expect(trace(view, 'isolated')).toEqual(new Set(['isolated']));
    expect(trace(view, 'deleted')).toEqual(new Set());
  });

  it('keeps sibling branches out of the selected path', () => {
    const workflow = graph(['email', 'linkedin', 'profile', 'verification'], [
      mapping('email', 'linkedin', 'email'),
      mapping('linkedin', 'profile', 'profile'),
      mapping('email', 'verification', 'email'),
    ]);

    expect(trace(projectGraph(workflow, new Set()), 'linkedin')).toEqual(new Set(['email', 'linkedin', 'profile']));
  });
});

describe('searchGraph', () => {
  it('matches labels, destination fields and source paths case-insensitively', () => {
    const workflow = graph(['linkedin', 'profile', 'unused'], [
      mapping('linkedin', 'profile', 'profile_linkedin_url', {
        label: 'Profile link',
        sourcePath: 'person.publicUrl',
      }),
    ]);

    expect(searchGraph(workflow, ' PROFILE_LINKEDIN_URL ')).toEqual(['profile']);
    expect(searchGraph(workflow, 'PrOfIlE LiNk')).toEqual(['profile']);
    expect(searchGraph(workflow, 'PUBLICURL')).toContain('linkedin');
    expect(searchGraph(workflow, 'unused')).toEqual(['unused']);
    expect(searchGraph(workflow, ' ')).toEqual([]);
  });
});

import type { TableColumn } from '@/services/types';
import { readColumnReferences, referenceId } from './references';

export type WorkflowNode = { id: string; label: string; type: string; order: number };

export type Mapping = {
  sourceId: string;
  sourcePath?: string;
  targetId: string;
  key: string;
  label: string;
  reason: 'input' | 'formula' | 'prompt' | 'http' | 'write' | 'condition' | 'dependency';
};

export type Group = { parentId: string; memberIds: string[]; kind: 'outputs' | 'waterfall' };

export type Diagnostic = {
  targetId: string;
  key: string;
  kind: 'missing' | 'external' | 'unavailable';
};

export type WorkflowGraph = {
  nodes: WorkflowNode[];
  mappings: Mapping[];
  groups: Group[];
  diagnostics: Diagnostic[];
};

function waterfallGroupId(column: TableColumn): string | undefined {
  const id: unknown = column.waterfallGroupId || column.waterfallGroup?.id;
  return typeof id === 'string' && id ? id : undefined;
}

export function buildWorkflowGraph(columns: readonly TableColumn[], tableId: string): WorkflowGraph {
  const nodes = columns.map((column, index) => ({
    id: column.id,
    label: column.displayName || column.columnName || column.name,
    type: column.columnType || column.type,
    order: column.columnOrder ?? index,
  }));
  const nodesById = new Map(nodes.map(node => [referenceId(node.id), node]));
  const currentTableId = referenceId(tableId);
  const waterfallParents = new Map<string, string | null>();
  for (const column of columns) {
    const groupId = waterfallGroupId(column);
    if (groupId && !column.parentColumnId && (column.columnType || column.type) === 'derived') {
      waterfallParents.set(groupId, waterfallParents.has(groupId) ? null : column.id);
    }
  }
  const groups = new Map<string, Group>();
  const mappings = new Map<string, Mapping>();
  const diagnostics = new Map<string, Diagnostic>();

  function addDiagnostic(targetId: string, key: string, kind: Diagnostic['kind']) {
    diagnostics.set(JSON.stringify([targetId, key, kind]), { targetId, key, kind });
  }

  for (const column of columns) {
    const targetId = column.id;
    const groupId = waterfallGroupId(column);
    const type = column.columnType || column.type;
    const isProvider = Boolean(groupId) && (type === 'processor' || type === 'datasource');
    // Live-created processor providers use only a shared waterfall group ID.
    const groupParentId = groupId && type === 'processor'
      ? waterfallParents.get(groupId)
      : undefined;
    const parentId = column.parentColumnId || groupParentId;
    const parent = parentId && nodesById.get(referenceId(parentId));
    if (parent && parent.id !== targetId) {
      const kind = isProvider ? 'waterfall' : 'outputs';
      const groupKey = JSON.stringify([parent.id, kind]);
      const group = groups.get(groupKey) ?? { parentId: parent.id, memberIds: [], kind };
      group.memberIds.push(targetId);
      groups.set(groupKey, group);
    }

    const { references, promptUnavailable } = readColumnReferences(column, nodesById, currentTableId);
    if (promptUnavailable) addDiagnostic(targetId, 'user_prompt', 'unavailable');

    // Only keep the dependency fallback for pairs with no field-level evidence.
    const specificSources = new Set(
      references
        .filter(ref => ref.reason !== 'dependency' &&
          (!ref.sourceTableId || referenceId(ref.sourceTableId) === currentTableId))
        .map(ref => referenceId(ref.sourceId)),
    );
    for (const { sourceId, sourceTableId, sourcePath, reason, key, label } of references) {
      const sourceKey = referenceId(sourceId);
      if (reason === 'dependency' && specificSources.has(sourceKey)) continue;
      if (sourceTableId && referenceId(sourceTableId) !== currentTableId) {
        addDiagnostic(targetId, key, 'external');
        continue;
      }

      const source = nodesById.get(sourceKey);
      if (!source) {
        addDiagnostic(targetId, key, 'missing');
        continue;
      }

      mappings.set(JSON.stringify([source.id, targetId, reason, key, sourcePath]), {
        sourceId: source.id,
        ...(sourcePath ? { sourcePath } : {}),
        targetId,
        reason,
        key,
        label,
      });
    }
  }

  return { nodes, mappings: [...mappings.values()], groups: [...groups.values()], diagnostics: [...diagnostics.values()] };
}

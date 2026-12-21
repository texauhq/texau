export type FilterClause = { field: string; operator: string; value: string };
export type FilterJoiner = 'and' | 'or';

export const MAX_FILTER_CLAUSES = 10;

export function isClauseComplete(c: FilterClause): boolean {
  return Boolean(c.field && c.operator && c.value.trim());
}

function isClauseEmpty(c: FilterClause): boolean {
  return !c.field && !c.operator && !c.value.trim();
}

/**
 * True when the multi-filter UI may submit: no partial rows when multiple clauses exist;
 * single row follows optional/required semantics.
 */
export function isFilterModelSatisfied(clauses: FilterClause[], optional: boolean): boolean {
  if (clauses.length === 0) {
    return true;
  }
  const allComplete = clauses.every(isClauseComplete);
  const allEmpty = clauses.every(isClauseEmpty);
  if (clauses.length === 1) {
    if (optional) {
      return allComplete || allEmpty;
    }
    return allComplete;
  }
  return allComplete;
}

function wrapClause(c: FilterClause): string {
  return `(${c.field}:${c.operator}:${c.value})`;
}

/** Serializes complete clauses from the start until the first incomplete clause (prefix semantics). */
export function serializeFilterModel(clauses: FilterClause[], joiners: FilterJoiner[]): string {
  const parts: string[] = [];
  let i = 0;
  while (i < clauses.length && isClauseComplete(clauses[i]!)) {
    parts.push(wrapClause(clauses[i]!));
    i++;
  }
  if (parts.length === 0) {
    return '';
  }
  let s = parts[0]!;
  for (let j = 1; j < parts.length; j++) {
    const jn = joiners[j - 1] ?? 'and';
    s += jn + parts[j]!;
  }
  return s;
}

/** Legacy: no leading `(`. Compound: `(f:o:v)and(...)` */
export function parseFilterExpression(value: string): { clauses: FilterClause[]; joiners: FilterJoiner[] } {
  const v = (value ?? '').trim();
  if (!v) {
    return { clauses: [{ field: '', operator: '', value: '' }], joiners: [] };
  }
  if (!v.startsWith('(')) {
    const parts = v.split(':');
    return {
      clauses: [
        {
          field: parts[0] ?? '',
          operator: parts[1] ?? '',
          value: parts.slice(2).join(':'),
        },
      ],
      joiners: [],
    };
  }

  const clauses: FilterClause[] = [];
  const joiners: FilterJoiner[] = [];
  let pos = 0;

  while (pos < v.length) {
    if (v[pos] !== '(') {
      return { clauses: [{ field: '', operator: '', value: v }], joiners: [] };
    }
    const close = v.indexOf(')', pos + 1);
    if (close === -1) {
      return { clauses: [{ field: '', operator: '', value: v }], joiners: [] };
    }
    const inner = v.slice(pos + 1, close);
    const colonParts = inner.split(':');
    clauses.push({
      field: colonParts[0] ?? '',
      operator: colonParts[1] ?? '',
      value: colonParts.slice(2).join(':'),
    });
    pos = close + 1;
    if (pos >= v.length) {
      break;
    }
    if (v.startsWith('and', pos)) {
      joiners.push('and');
      pos += 3;
    } else if (v.startsWith('or', pos)) {
      joiners.push('or');
      pos += 2;
    } else {
      return { clauses: [{ field: '', operator: '', value: v }], joiners: [] };
    }
  }

  while (joiners.length < Math.max(0, clauses.length - 1)) {
    joiners.push('and');
  }
  while (joiners.length > clauses.length - 1) {
    joiners.pop();
  }

  if (clauses.length === 0) {
    return { clauses: [{ field: '', operator: '', value: '' }], joiners: [] };
  }
  return { clauses, joiners };
}

export function removeClauseAt(
  clauses: FilterClause[],
  joiners: FilterJoiner[],
  index: number
): { clauses: FilterClause[]; joiners: FilterJoiner[] } {
  if (clauses.length <= 1) {
    return { clauses: [{ field: '', operator: '', value: '' }], joiners: [] };
  }
  const newClauses = clauses.filter((_, i) => i !== index);
  let newJoiners: FilterJoiner[];
  if (index === 0) {
    newJoiners = joiners.slice(1);
  } else if (index === clauses.length - 1) {
    newJoiners = joiners.slice(0, -1);
  } else {
    newJoiners = [...joiners.slice(0, index - 1), joiners[index]!, ...joiners.slice(index + 1)];
  }
  return { clauses: newClauses, joiners: newJoiners };
}

export function addClause(clauses: FilterClause[], joiners: FilterJoiner[]): { clauses: FilterClause[]; joiners: FilterJoiner[] } {
  if (clauses.length >= MAX_FILTER_CLAUSES) {
    return { clauses, joiners };
  }
  return {
    clauses: [...clauses, { field: '', operator: '', value: '' }],
    joiners: [...joiners, 'and'],
  };
}

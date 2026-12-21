export interface FormulaPreviewColumn {
  id: string;
  displayName?: string;
}

export interface FormulaPreviewResult {
  preview: string;
  resolvedFormula: string;
  hasSample: boolean;
}

function formatLiteral(value: unknown): string {
  if (value === null || value === undefined) {
    return 'null';
  }
  if (typeof value === 'number' || typeof value === 'boolean') {
    return String(value);
  }
  return JSON.stringify(String(value));
}

function splitTopLevelArgs(input: string): string[] {
  const args: string[] = [];
  let depth = 0;
  let quote: '"' | "'" | null = null;
  let current = '';

  for (let i = 0; i < input.length; i += 1) {
    const ch = input[i];
    if (quote) {
      current += ch;
      if (ch === quote && input[i - 1] !== '\\') {
        quote = null;
      }
      continue;
    }
    if (ch === '"' || ch === "'") {
      quote = ch;
      current += ch;
      continue;
    }
    if (ch === '(') {
      depth += 1;
      current += ch;
      continue;
    }
    if (ch === ')') {
      depth = Math.max(0, depth - 1);
      current += ch;
      continue;
    }
    if (ch === ',' && depth === 0) {
      args.push(current.trim());
      current = '';
      continue;
    }
    current += ch;
  }
  if (current.trim().length > 0 || args.length > 0) {
    args.push(current.trim());
  }
  return args;
}

function splitTopLevelOperators(input: string, allowed: string) {
  let depth = 0;
  let quote: '"' | "'" | null = null;
  const parts: string[] = [];
  const operators: string[] = [];
  let start = 0;

  for (let i = 0; i < input.length; i += 1) {
    const ch = input[i];
    if (quote) {
      if (ch === quote && input[i - 1] !== '\\') {
        quote = null;
      }
    } else if (ch === '"' || ch === "'") {
      quote = ch;
    } else if (ch === '(') {
      depth += 1;
    } else if (ch === ')') {
      depth = Math.max(0, depth - 1);
    } else if (depth === 0 && allowed.includes(ch)) {
      parts.push(input.slice(start, i).trim());
      operators.push(ch);
      start = i + 1;
    }
  }
  if (operators.length === 0) {
    return null;
  }
  parts.push(input.slice(start).trim());
  return { parts, operators };
}

function unquote(expr: string): string | null {
  if (expr.length < 2) {
    return null;
  }
  const quote = expr[0];
  if ((quote !== '"' && quote !== "'") || expr[expr.length - 1] !== quote) {
    return null;
  }
  for (let i = 1; i < expr.length - 1; i += 1) {
    if (expr[i] === quote && expr[i - 1] !== '\\') {
      return null;
    }
  }
  return expr.slice(1, -1).replace(/\\(["'\\])/g, '$1');
}

function matchTopLevelFunctionCall(
  expr: string
): { name: string; rawArgs: string } | null {
  const head = /^([A-Za-z_][A-Za-z0-9_]*)\(/.exec(expr);
  if (!head || !expr.endsWith(')')) {
    return null;
  }
  const openIdx = head[1].length;
  let depth = 0;
  let quote: '"' | "'" | null = null;
  for (let i = openIdx; i < expr.length; i += 1) {
    const ch = expr[i];
    if (quote) {
      if (ch === quote && expr[i - 1] !== '\\') {
        quote = null;
      }
      continue;
    }
    if (ch === '"' || ch === "'") {
      quote = ch;
      continue;
    }
    if (ch === '(') {
      depth += 1;
    } else if (ch === ')') {
      depth -= 1;
      if (depth === 0) {
        if (i === expr.length - 1) {
          return {
            name: head[1].toUpperCase(),
            rawArgs: expr.slice(openIdx + 1, -1),
          };
        }
        return null;
      }
    }
  }
  return null;
}

function evaluateExpr(expr: string): string | number | null | undefined {
  const trimmed = expr.trim();
  if (!trimmed) {
    return undefined;
  }

  if (trimmed === 'null') {
    return null;
  }

  const literal = unquote(trimmed);
  if (literal !== null) {
    return literal;
  }

  if (/^-?\d+(\.\d+)?$/.test(trimmed)) {
    return Number(trimmed);
  }

  const fnCall = matchTopLevelFunctionCall(trimmed);
  if (fnCall) {
    const args = splitTopLevelArgs(fnCall.rawArgs).map(evaluateExpr);
    if (args.some((v) => v === undefined)) {
      return undefined;
    }
    if (fnCall.name === 'LOWER') {
      return args[0] === null ? null : String(args[0]).toLowerCase();
    }
    if (fnCall.name === 'UPPER') {
      return args[0] === null ? null : String(args[0]).toUpperCase();
    }
    if (fnCall.name === 'TRIM') {
      return args[0] === null ? null : String(args[0]).trim();
    }
    if (fnCall.name === 'LEN' || fnCall.name === 'LENGTH') {
      return args[0] === null ? null : String(args[0]).length;
    }
    if (fnCall.name === 'CONCAT' || fnCall.name === 'CONCATENATE') {
      return args.map((v) => (v === null ? '' : String(v))).join('');
    }
    if (fnCall.name === 'COALESCE') {
      const found = args.find((v) => v !== null && String(v).trim() !== '');
      return found ?? '';
    }
    if (fnCall.name === 'DOMAIN' || fnCall.name === 'EXTRACT_DOMAIN') {
      if (args[0] === null) {
        return null;
      }
      const raw = String(args[0]).trim();
      const atIdx = raw.indexOf('@');
      if (atIdx !== -1) {
        return raw.slice(atIdx + 1).toLowerCase();
      }
      try {
        const parsed = new URL(raw.includes('://') ? raw : `https://${raw}`);
        return parsed.hostname.replace(/^www\./, '').toLowerCase();
      } catch {
        return raw;
      }
    }
    return undefined;
  }

  const addition = splitTopLevelOperators(trimmed, '+');
  if (addition) {
    const vals = addition.parts.map(evaluateExpr);
    if (vals.some((v) => v === undefined)) {
      return undefined;
    }
    if (vals.every((v) => typeof v === 'number')) {
      return (vals as number[]).reduce((acc, n) => acc + n, 0);
    }
    return vals.map((v) => (v === null ? '' : String(v))).join('');
  }

  const product = splitTopLevelOperators(trimmed, '*/');
  if (product) {
    const values = product.parts.map(evaluateExpr);
    if (!values.every((value): value is number => typeof value === 'number')) {
      return undefined;
    }
    const result = product.operators.reduce(
      (left, op, i) => op === '*' ? left * values[i + 1] : left / values[i + 1],
      values[0]
    );
    return Number.isFinite(result) ? result : undefined;
  }

  if (trimmed.startsWith('(') && trimmed.endsWith(')')) {
    return evaluateExpr(trimmed.slice(1, -1));
  }

  return undefined;
}

/**
 * Resolves {{column}} references against a sample row and evaluates common
 * formula expressions locally for instant preview.
 */
export function evaluateFormulaPreview(
  formula: string,
  columns: FormulaPreviewColumn[],
  sampleRow?: Record<string, unknown> | null
): FormulaPreviewResult {
  const trimmed = formula.trim();
  if (!trimmed || !sampleRow) {
    return {
      preview: trimmed,
      resolvedFormula: trimmed,
      hasSample: false,
    };
  }

  const byId = new Map<string, unknown>();
  const byName = new Map<string, unknown>();
  for (const col of columns) {
    const cell = sampleRow[col.id];
    const val = cell && typeof cell === 'object' && 'value' in cell ? cell.value : cell;
    byId.set(col.id, val);
    if (col.displayName) {
      byName.set(col.displayName.toLowerCase(), val);
    }
  }

  const resolvedFormula = trimmed.replace(
    /\{\{(.+?)\}\}/g,
    (match, rawToken: string) => {
      const token = rawToken.trim().replace(/\?$/, '');
      if (byId.has(token)) {
        return formatLiteral(byId.get(token));
      }
      const lower = token.toLowerCase();
      if (byName.has(lower)) {
        return formatLiteral(byName.get(lower));
      }
      return match;
    }
  );

  const template = /^([\p{L}_][\p{L}_ ]*-)\{\{(.+?)\}\}$/u.exec(trimmed);
  const templateValue = template && evaluateExpr(resolvedFormula.slice(template[1].length));
  const evaluated = template && templateValue !== undefined
    ? template[1] + (templateValue ?? '')
    : evaluateExpr(resolvedFormula);
  return {
    preview:
      evaluated === undefined
        ? 'Preview unavailable for this expression'
        : evaluated === null
          ? ''
          : String(evaluated),
    resolvedFormula,
    hasSample: true,
  };
}

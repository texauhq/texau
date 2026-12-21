export interface ClayColumnSpec {
  name: string;
  type: string;
  actionName?: string;
  prompt?: string;
  formula?: string;
  url?: string;
  method?: string;
  config?: Record<string, unknown>;
}

export interface ClayTableImportRequest {
  tableName: string;
  columns: ClayColumnSpec[];
}

export interface TexAuMappedColumn {
  columnName: string;
  displayName: string;
  columnType: 'static' | 'derived' | 'processor' | 'datasource' | 'out';
  dataType: 'text' | 'number' | 'boolean' | 'date' | 'json';
  dataSemanticType: string;
  actionKey?: string;
  processorConfig?: Record<string, unknown>;
  derivedConfig?: Record<string, unknown>;
  datasourceConfig?: Record<string, unknown>;
  outConfig?: Record<string, unknown>;
  mappedFromClay: string;
  requiresManualFix?: boolean;
}

export interface ClayImportMappingResult {
  tableName: string;
  columns: TexAuMappedColumn[];
  mappedCount: number;
  unmappedCount: number;
  coveragePercent: number;
  warnings: string[];
}

export interface CsvParityOptions {
  keyColumn?: string;
  caseInsensitive?: boolean;
  trimWhitespace?: boolean;
}

export interface ColumnParityDetail {
  columnName: string;
  matchedCells: number;
  mismatchCells: number;
  parityPercent: number;
}

export interface CsvRowDiff {
  rowKey: string;
  columnName: string;
  sourceValue: string;
  targetValue: string;
}

export interface CsvParityReport {
  sourceRowCount: number;
  targetRowCount: number;
  sourceColumns: string[];
  targetColumns: string[];
  matchedColumns: string[];
  missingInTarget: string[];
  extraInTarget: string[];
  matchedRows: number;
  mismatchedRows: number;
  missingRowsInTarget: number;
  extraRowsInTarget: number;
  overallParityPercent: number;
  columnParity: ColumnParityDetail[];
  sampleDiffs: CsvRowDiff[];
}

const MAX_PARITY_SAMPLE_DIFFS = 25;
const MAX_PARITY_CSV_BYTES = 10 * 1024 * 1024;
const MAX_PARITY_CSV_ROWS = 50000;
const RE_UTF8_BOM = /^\uFEFF/;
const RE_TRAILING_NEWLINES = /(?:\r?\n)+$/;

const CLAY_ACTION_KEY_MAP: Record<string, string> = {
  hubspot_upsert: 'hubspot-create-contact',
  hubspot_create: 'hubspot-create-contact',
  attio_assert_record: 'attio-assert-record',
  pipedrive_create_deal: 'pipedrive-create-deal',
  sheets_append: 'google-sheets-append-rows',
};

function slugifyColumnName(name: string): string {
  const s = (name ?? '')
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9_]+/g, '_')
    .replace(/^_+|_+$/g, '');
  return s || 'column';
}

function translateClayTemplateVars(
  expr: string | undefined,
  nameToSlug: Map<string, string>
): string {
  if (!expr) return '';
  return expr.replace(/\{\{([^{}]+)\}\}/g, (_match, rawInner: string) => {
    const inner = rawInner.trim();
    const slug =
      nameToSlug.get(inner.toLowerCase()) ?? slugifyColumnName(inner);
    return `{{${slug}}}`;
  });
}

export function mapClayConfigToTexAu(
  req: ClayTableImportRequest
): ClayImportMappingResult {
  if (!req.columns || req.columns.length === 0) {
    throw new Error('At least one column is required');
  }

  const tableName = req.tableName?.trim() || 'Imported Clay Table';
  const usedSlugs = new Set<string>();
  const nameToSlug = new Map<string, string>();
  const slugs: string[] = [];

  for (const col of req.columns) {
    const rawName = typeof col.name === 'string' ? col.name : '';
    const base = slugifyColumnName(rawName);
    let candidate = base;
    let counter = 1;
    while (usedSlugs.has(candidate)) {
      counter++;
      candidate = `${base}_${counter}`;
    }
    usedSlugs.add(candidate);
    slugs.push(candidate);
    const key = rawName.trim().toLowerCase();
    if (key && !nameToSlug.has(key)) {
      nameToSlug.set(key, candidate);
    }
  }

  const columns: TexAuMappedColumn[] = [];
  const warnings: string[] = [];
  let mappedCount = 0;
  let unmappedCount = 0;

  for (let i = 0; i < req.columns.length; i++) {
    const col = req.columns[i];
    const clayType = (typeof col.type === 'string' ? col.type : '')
      .trim()
      .toLowerCase();
    const displayName =
      (typeof col.name === 'string' ? col.name : '').trim() || slugs[i];
    const mapped: TexAuMappedColumn = {
      columnName: slugs[i],
      displayName,
      columnType: 'static',
      dataType: 'text',
      dataSemanticType: 'text',
      mappedFromClay: clayType,
    };

    switch (clayType) {
      case 'text':
      case 'string':
      case 'select':
        mapped.columnType = 'static';
        mapped.dataType = 'text';
        mapped.dataSemanticType = 'text';
        break;
      case 'checkbox':
        mapped.columnType = 'static';
        mapped.dataType = 'boolean';
        mapped.dataSemanticType = 'boolean';
        break;
      case 'date':
        mapped.columnType = 'static';
        mapped.dataType = 'date';
        mapped.dataSemanticType = 'date';
        break;
      case 'number':
      case 'currency':
        mapped.columnType = 'static';
        mapped.dataType = 'number';
        mapped.dataSemanticType = 'number';
        break;
      case 'email':
        mapped.columnType = 'static';
        mapped.dataType = 'text';
        mapped.dataSemanticType = 'email';
        break;
      case 'url':
      case 'linkedin_url':
        mapped.columnType = 'static';
        mapped.dataType = 'text';
        mapped.dataSemanticType = 'url';
        break;
      case 'domain':
        mapped.columnType = 'static';
        mapped.dataType = 'text';
        mapped.dataSemanticType = 'domain';
        break;
      case 'formula':
        mapped.columnType = 'derived';
        mapped.dataType = 'text';
        mapped.dataSemanticType = 'text';
        mapped.derivedConfig = {
          formula: translateClayTemplateVars(col.formula, nameToSlug),
        };
        break;
      case 'ai':
      case 'claygent':
      case 'use_ai':
        mapped.columnType = 'processor';
        mapped.dataType = 'text';
        mapped.dataSemanticType = 'text';
        mapped.processorConfig = {
          type: 'ai',
          prompt_config: {
            user_prompt: translateClayTemplateVars(col.prompt, nameToSlug),
            output_type: 'text',
          },
        };
        break;
      case 'http':
      case 'http_api':
      case 'webhook':
        mapped.columnType = 'processor';
        mapped.dataType = 'json';
        mapped.dataSemanticType = 'json';
        mapped.processorConfig = {
          type: 'http_endpoint',
          http_endpoint: {
            url: translateClayTemplateVars(col.url, nameToSlug),
            method: col.method ? col.method.toUpperCase() : 'GET',
          },
        };
        break;
      case 'waterfall':
      case 'waterfall_email':
      case 'find_work_email':
        mapped.columnType = 'processor';
        mapped.dataType = 'text';
        mapped.dataSemanticType = 'email';
        mapped.processorConfig = {
          type: 'waterfall',
          waterfall: { targetType: 'work_email' },
        };
        break;
      case 'sheets_append':
      case 'hubspot_upsert':
      case 'attio_assert_record':
      case 'pipedrive_create_deal':
        mapped.columnType = 'out';
        mapped.dataType = 'json';
        mapped.dataSemanticType = 'json';
        mapped.actionKey = CLAY_ACTION_KEY_MAP[clayType];
        mapped.outConfig = { actionKey: mapped.actionKey };
        break;
      case 'datasource':
      case 'source':
        mapped.columnType = 'datasource';
        mapped.dataType = 'json';
        mapped.dataSemanticType = 'json';
        mapped.datasourceConfig = { source: col.actionName };
        break;
      case 'enrich_person':
      case 'enrich_company':
      case 'enrichment':
      case 'lookup':
      case 'action': {
        mapped.columnType = 'processor';
        mapped.dataType = 'json';
        mapped.dataSemanticType = 'json';
        const actionSlug = slugifyColumnName(col.actionName ?? '');
        const resolved = CLAY_ACTION_KEY_MAP[actionSlug];
        if (resolved) {
          mapped.actionKey = resolved;
          mapped.processorConfig = { type: 'action', actionKey: resolved };
        } else {
          mapped.requiresManualFix = true;
          mapped.processorConfig = {
            type: 'action',
            unmappedClayAction: col.actionName,
          };
          unmappedCount++;
          warnings.push(
            `Column "${displayName}" enrichment action "${col.actionName ?? ''}" requires manual ActionRegistry selection.`
          );
          columns.push(mapped);
          continue;
        }
        break;
      }
      default:
        mapped.columnType = 'static';
        mapped.dataType = 'text';
        mapped.dataSemanticType = 'text';
        mapped.requiresManualFix = true;
        unmappedCount++;
        warnings.push(
          `Column "${displayName}" has unsupported Clay type "${col.type}"; defaulted to static text.`
        );
        columns.push(mapped);
        continue;
    }

    mappedCount++;
    if (col.config && Object.keys(col.config).length > 0) {
      mergeColConfig(mapped, col.config);
    }
    columns.push(mapped);
  }

  return {
    tableName,
    columns,
    mappedCount,
    unmappedCount,
    coveragePercent:
      columns.length > 0 ? (mappedCount * 100) / columns.length : 0,
    warnings,
  };
}

function mergeColConfig(
  mapped: TexAuMappedColumn,
  extra: Record<string, unknown>
): void {
  let target: Record<string, unknown>;
  if (mapped.columnType === 'derived') {
    mapped.derivedConfig ??= {};
    target = mapped.derivedConfig;
  } else if (mapped.columnType === 'out') {
    mapped.outConfig ??= {};
    target = mapped.outConfig;
  } else if (mapped.columnType === 'datasource') {
    mapped.datasourceConfig ??= {};
    target = mapped.datasourceConfig;
  } else {
    mapped.processorConfig ??= {};
    target = mapped.processorConfig;
  }
  for (const [k, v] of Object.entries(extra)) {
    if (!(k in target)) {
      target[k] = v;
    }
  }
}

function parseCsvRows(csvText: string): {
  headers: string[];
  rows: string[][];
} {
  if (new TextEncoder().encode(csvText).length > MAX_PARITY_CSV_BYTES) {
    throw new Error(`CSV payload exceeds ${MAX_PARITY_CSV_BYTES} bytes limit`);
  }
  const cleaned = csvText
    .replace(RE_UTF8_BOM, '')
    .replace(RE_TRAILING_NEWLINES, '');
  if (!cleaned) {
    throw new Error('CSV payload is empty');
  }
  const records: string[][] = [];
  let row: string[] = [];
  let field = '';
  let inQuotes = false;

  for (let i = 0; i < cleaned.length; i++) {
    const ch = cleaned[i];
    if (inQuotes) {
      if (ch === '"') {
        if (cleaned[i + 1] === '"') {
          field += '"';
          i++;
        } else {
          inQuotes = false;
        }
      } else {
        field += ch;
      }
    } else if (ch === '"') {
      inQuotes = true;
    } else if (ch === ',') {
      row.push(field);
      field = '';
    } else if (ch === '\n' || ch === '\r') {
      if (ch === '\r' && cleaned[i + 1] === '\n') i++;
      row.push(field);
      records.push(row);
      if (records.length - 1 > MAX_PARITY_CSV_ROWS) {
        throw new Error(`CSV row count exceeds ${MAX_PARITY_CSV_ROWS} limit`);
      }
      row = [];
      field = '';
    } else {
      field += ch;
    }
  }
  row.push(field);
  records.push(row);
  if (records.length - 1 > MAX_PARITY_CSV_ROWS) {
    throw new Error(`CSV row count exceeds ${MAX_PARITY_CSV_ROWS} limit`);
  }

  const [rawHeaders, ...dataRows] = records;
  return {
    headers: rawHeaders.map((h) => h.trim()),
    rows: dataRows,
  };
}

function normalizeCsvCell(val: string, opts: CsvParityOptions): string {
  let out = opts.trimWhitespace === true ? val.trim() : val;
  if (opts.caseInsensitive) out = out.toLowerCase();
  return out;
}

export function checkCsvParity(
  sourceCsv: string,
  targetCsv: string,
  opts: CsvParityOptions = {}
): CsvParityReport {
  const src = parseCsvRows(sourceCsv);
  const tgt = parseCsvRows(targetCsv);

  const colKey = (name: string) =>
    opts.caseInsensitive ? name.toLowerCase() : name;

  const tgtColIndex = new Map<string, number>();
  tgt.headers.forEach((h, idx) => {
    const k = colKey(h);
    if (!tgtColIndex.has(k)) tgtColIndex.set(k, idx);
  });

  const srcColIndex = new Map<string, number>();
  const matchedColumns: string[] = [];
  const missingInTarget: string[] = [];
  const matchedKeys = new Set<string>();

  src.headers.forEach((h, idx) => {
    const k = colKey(h);
    srcColIndex.set(k, idx);
    if (tgtColIndex.has(k)) {
      matchedColumns.push(h);
      matchedKeys.add(k);
    } else {
      missingInTarget.push(h);
    }
  });

  const extraInTarget = tgt.headers.filter((h) => !matchedKeys.has(colKey(h)));

  const pairs: Array<{ rowKey: string; src: string[]; tgt: string[] }> = [];
  let missingRowsInTarget = 0;
  let extraRowsInTarget = 0;

  const requestedKey = opts.keyColumn?.trim()
    ? colKey(opts.keyColumn.trim())
    : '';
  if (requestedKey) {
    const sKeyIdx = srcColIndex.get(requestedKey);
    const tKeyIdx = tgtColIndex.get(requestedKey);
    if (sKeyIdx === undefined || tKeyIdx === undefined) {
      throw new Error(
        `Key column "${opts.keyColumn}" not found in both source and target CSVs`
      );
    }

    const tgtByKey = new Map<string, string[][]>();
    for (const r of tgt.rows) {
      const k = normalizeCsvCell(r[tKeyIdx] ?? '', opts);
      const bucket = tgtByKey.get(k);
      if (bucket) bucket.push(r);
      else tgtByKey.set(k, [r]);
    }

    src.rows.forEach((r, idx) => {
      const k = normalizeCsvCell(r[sKeyIdx] ?? '', opts);
      const displayKey = k || `row_${idx + 1}`;
      const queue = tgtByKey.get(k);
      if (!k || !queue || queue.length === 0) {
        missingRowsInTarget++;
        return;
      }
      const match = queue.shift()!;
      if (queue.length === 0) tgtByKey.delete(k);
      pairs.push({ rowKey: displayKey, src: r, tgt: match });
    });

    for (const remaining of tgtByKey.values()) {
      extraRowsInTarget += remaining.length;
    }
  } else {
    const minLen = Math.min(src.rows.length, tgt.rows.length);
    if (tgt.rows.length < src.rows.length) {
      missingRowsInTarget = src.rows.length - tgt.rows.length;
    } else if (tgt.rows.length > src.rows.length) {
      extraRowsInTarget = tgt.rows.length - src.rows.length;
    }
    for (let i = 0; i < minLen; i++) {
      pairs.push({
        rowKey: `row_${i + 1}`,
        src: src.rows[i],
        tgt: tgt.rows[i],
      });
    }
  }

  const colMatched = new Array<number>(matchedColumns.length).fill(0);
  const colMismatched = new Array<number>(matchedColumns.length).fill(0);
  const sampleDiffs: CsvRowDiff[] = [];
  let matchedRows = 0;
  let mismatchedRows = 0;
  let totalCells = 0;
  let matchedCells = 0;

  for (const pair of pairs) {
    let rowOk = true;
    matchedColumns.forEach((colName, cIdx) => {
      const k = colKey(colName);
      const sVal = pair.src[srcColIndex.get(k) ?? -1] ?? '';
      const tVal = pair.tgt[tgtColIndex.get(k) ?? -1] ?? '';
      totalCells++;
      if (normalizeCsvCell(sVal, opts) === normalizeCsvCell(tVal, opts)) {
        matchedCells++;
        colMatched[cIdx]++;
      } else {
        rowOk = false;
        colMismatched[cIdx]++;
        if (sampleDiffs.length < MAX_PARITY_SAMPLE_DIFFS) {
          sampleDiffs.push({
            rowKey: pair.rowKey,
            columnName: colName,
            sourceValue: sVal,
            targetValue: tVal,
          });
        }
      }
    });
    if (rowOk) matchedRows++;
    else mismatchedRows++;
  }

  const columnParity: ColumnParityDetail[] = matchedColumns.map(
    (colName, cIdx) => {
      const tot = colMatched[cIdx] + colMismatched[cIdx];
      return {
        columnName: colName,
        matchedCells: colMatched[cIdx],
        mismatchCells: colMismatched[cIdx],
        parityPercent: tot > 0 ? (colMatched[cIdx] * 100) / tot : 0,
      };
    }
  );

  return {
    sourceRowCount: src.rows.length,
    targetRowCount: tgt.rows.length,
    sourceColumns: src.headers,
    targetColumns: tgt.headers,
    matchedColumns,
    missingInTarget,
    extraInTarget,
    matchedRows,
    mismatchedRows,
    missingRowsInTarget,
    extraRowsInTarget,
    overallParityPercent:
      totalCells > 0 ? (matchedCells * 100) / totalCells : 0,
    columnParity,
    sampleDiffs,
  };
}

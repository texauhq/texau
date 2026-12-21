import type { WebhookHttpMethod } from '../WebhooksModal/utils/curlParser';

export interface CurlBuilderColumn {
  id: string;
  displayName?: string;
}

export interface CurlBuilderParam {
  key: string;
  columnId: string;
  rawValue: string;
}

export interface CurlBuilderHeader {
  key: string;
  value: string;
}

export interface BuildHttpCurlInput {
  method: WebhookHttpMethod | string;
  url: string;
  headers: CurlBuilderHeader[];
  pathParams: CurlBuilderParam[];
  queryParams: CurlBuilderParam[];
  bodyJson: string;
  tableColumns: CurlBuilderColumn[];
  sampleRow?: Record<string, unknown> | null;
  maskSecrets?: boolean;
}

const SENSITIVE_HEADERS = new Set([
  'authorization',
  'proxy-authorization',
  'x-api-key',
  'api-key',
  'x-auth-token',
  'cookie',
  'set-cookie',
]);

const SENSITIVE_QUERY_KEYS = new Set([
  'token',
  'api_key',
  'apikey',
  'key',
  'secret',
  'password',
  'access_token',
  'auth',
]);

function stripControlChars(value: string): string {
  return value.replace(/[\r\n\0]/g, '');
}

function escapeRegExp(value: string): string {
  return value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

function shellEscapeSingle(value: string): string {
  return `'${value.replace(/'/g, "'\\''")}'`;
}

function maskHeaderValue(key: string, value: string): string {
  if (!SENSITIVE_HEADERS.has(key.trim().toLowerCase())) {
    return value;
  }
  const trimmed = value.trim();
  if (/^bearer\s+/i.test(trimmed)) {
    return 'Bearer ***';
  }
  return '***';
}

function maskUrlUserinfo(rawUrl: string): string {
  return rawUrl.replace(/^([a-zA-Z][a-zA-Z0-9+.-]*:\/\/)([^/@]+)@/, '$1***@');
}

function resolveTemplateTokens(
  input: string,
  tableColumns: CurlBuilderColumn[],
  sampleRow?: Record<string, unknown> | null
): string {
  if (!input || !sampleRow) {
    return input;
  }
  const byId = new Map<string, string>();
  const byName = new Map<string, string>();
  for (const col of tableColumns) {
    const val = sampleRow[col.id];
    const str = val === undefined || val === null ? '' : String(val);
    byId.set(col.id, str);
    if (col.displayName) {
      byName.set(col.displayName.toLowerCase(), str);
    }
  }
  return input.replace(/\{\{(.+?)\}\}/g, (match, rawToken: string) => {
    const token = rawToken.trim().replace(/\?$/, '');
    if (byId.has(token)) {
      return byId.get(token) ?? '';
    }
    const lower = token.toLowerCase();
    if (byName.has(lower)) {
      return byName.get(lower) ?? '';
    }
    return match;
  });
}

function resolveParamValue(
  param: CurlBuilderParam,
  tableColumns: CurlBuilderColumn[],
  sampleRow?: Record<string, unknown> | null
): string {
  if (param.columnId) {
    if (sampleRow && param.columnId in sampleRow) {
      const val = sampleRow[param.columnId];
      return val === undefined || val === null ? '' : String(val);
    }
    const col = tableColumns.find((c) => c.id === param.columnId);
    return `{{${col?.displayName || param.columnId}}}`;
  }
  return resolveTemplateTokens(param.rawValue, tableColumns, sampleRow);
}

export function buildHttpCurlCommand({
  method,
  url,
  headers,
  pathParams,
  queryParams,
  bodyJson,
  tableColumns,
  sampleRow,
  maskSecrets = true,
}: BuildHttpCurlInput): string {
  const safeMethodRaw = stripControlChars(method).trim().toUpperCase();
  const safeMethod = /^[A-Z]+$/.test(safeMethodRaw) ? safeMethodRaw : 'GET';

  let resolvedUrl = stripControlChars(
    resolveTemplateTokens(url.trim(), tableColumns, sampleRow)
  );

  for (const param of pathParams) {
    const key = stripControlChars(param.key).trim();
    if (!key) {
      continue;
    }
    const escapedKey = escapeRegExp(key);
    const value = stripControlChars(
      resolveParamValue(param, tableColumns, sampleRow)
    );
    resolvedUrl = resolvedUrl
      .replace(new RegExp(`\\{${escapedKey}\\}`, 'g'), encodeURIComponent(value))
      .replace(new RegExp(`:${escapedKey}\\b`, 'g'), encodeURIComponent(value));
  }

  // Separate hash and existing query string so we don't duplicate query params
  const hashIdx = resolvedUrl.indexOf('#');
  const hashPart = hashIdx >= 0 ? resolvedUrl.slice(hashIdx) : '';
  const withoutHash = hashIdx >= 0 ? resolvedUrl.slice(0, hashIdx) : resolvedUrl;

  const queryIdx = withoutHash.indexOf('?');
  const baseUrl = queryIdx >= 0 ? withoutHash.slice(0, queryIdx) : withoutHash;
  const existingQuery = queryIdx >= 0 ? withoutHash.slice(queryIdx + 1) : '';

  const queryMap = new Map<string, string>();
  if (existingQuery) {
    for (const pair of existingQuery.split('&')) {
      if (!pair) continue;
      const eqIdx = pair.indexOf('=');
      const rawK = eqIdx >= 0 ? pair.slice(0, eqIdx) : pair;
      const rawV = eqIdx >= 0 ? pair.slice(eqIdx + 1) : '';
      try {
        queryMap.set(decodeURIComponent(rawK), decodeURIComponent(rawV));
      } catch {
        queryMap.set(rawK, rawV);
      }
    }
  }

  for (const param of queryParams) {
    const key = stripControlChars(param.key).trim();
    if (!key) {
      continue;
    }
    const value = stripControlChars(
      resolveParamValue(param, tableColumns, sampleRow)
    );
    queryMap.set(key, value);
  }

  const queryParts: string[] = [];
  for (const [k, v] of queryMap.entries()) {
    const finalV =
      maskSecrets && SENSITIVE_QUERY_KEYS.has(k.toLowerCase()) ? '***' : v;
    queryParts.push(`${encodeURIComponent(k)}=${encodeURIComponent(finalV)}`);
  }

  let finalUrl = baseUrl;
  if (queryParts.length > 0) {
    finalUrl = `${finalUrl}?${queryParts.join('&')}`;
  }
  finalUrl = `${finalUrl}${hashPart}`;
  if (maskSecrets) {
    finalUrl = maskUrlUserinfo(finalUrl);
  }

  const parts: string[] = [
    `curl -X ${safeMethod} ${shellEscapeSingle(finalUrl)}`,
  ];

  for (const header of headers) {
    const key = stripControlChars(header.key).trim();
    if (!key) {
      continue;
    }
    const rawValue = stripControlChars(
      resolveTemplateTokens(header.value, tableColumns, sampleRow)
    );
    const value = maskSecrets ? maskHeaderValue(key, rawValue) : rawValue;
    parts.push(`  -H ${shellEscapeSingle(`${key}: ${value}`)}`);
  }

  const trimmedBody = bodyJson.trim();
  if (safeMethod !== 'GET' && trimmedBody.length > 0) {
    const resolvedBody = resolveTemplateTokens(
      trimmedBody,
      tableColumns,
      sampleRow
    );
    parts.push(`  -d ${shellEscapeSingle(resolvedBody)}`);
  }

  return parts.join(' \\\n');
}

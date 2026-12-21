'use client';

import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import type { TableColumn, RunConditions, TableRowData } from '@/services/types';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import { toast } from '@repo/design-system/components/ui/sonner';
import type { ColumnOption } from '@repo/design-system/components/ui/AutoComplete';
import { type WebhookHttpMethod } from '../WebhooksModal/utils/curlParser';
import { getAvailableTableColumns } from '@/utils/tableUtils';
import { RunConditionSection } from '../RunConditionSection';
import { HttpColumnRequestSection } from './HttpColumnRequestSection';
import { HttpColumnHeadersSection } from './HttpColumnHeadersSection';
import { HttpColumnParamsSection } from './HttpColumnParamsSection';
import { HttpColumnBodySection } from './HttpColumnBodySection';
import { HttpColumnTestPanel } from './HttpColumnTestPanel';
import { HttpColumnFormFooter } from './HttpColumnFormFooter';
import { useHttpTestApi } from './useHttpTestApi';
import { buildHttpCurlCommand } from './curlBuilder';
import {
  extractPathParamNames,
  extractQueryEntries,
  hasQueryString,
  createColumnIdToDisplayNameMap,
  createColumnNameToIdMap,
  resolveTokenToColumnId,
  resolveParamRowValueForTest,
  resolveBodyRecursively,
} from './httpColumnUtils';

/** True when the form will send a JSON body (matches Test API / non-GET + non-empty body JSON). */
function jsonRequestBodyProvided(bodyJson: string, method: WebhookHttpMethod): boolean {
  return method !== 'GET' && bodyJson.trim().length > 0;
}

function isApplicationJsonContentType(value: string): boolean {
  const base = value.trim().toLowerCase().split(';')[0]?.trim() ?? '';
  return base === 'application/json';
}

/**
 * When there is no request body, drop Content-Type: application/json entries only
 * (including a previously auto-saved default) so we do not send a body type without a body.
 * Other Content-Type values are kept.
 */
function withoutApplicationJsonContentTypeWhenNoBody(
  headers: Record<string, string>,
  requestHasJsonBody: boolean,
): Record<string, string> {
  if (requestHasJsonBody) return { ...headers };
  const out: Record<string, string> = {};
  for (const [key, val] of Object.entries(headers)) {
    if (key.trim().toLowerCase() === 'content-type' && isApplicationJsonContentType(val)) {
      continue;
    }
    out[key] = val;
  }
  return out;
}

/**
 * If the request has a JSON body and the user did not set Content-Type, use application/json
 * (avoids fetch's default text/plain for string bodies). Never overrides an existing Content-Type.
 */
function withJsonContentTypeIfMissing(headers: Record<string, string>): Record<string, string> {
  const hasContentType = Object.keys(headers).some(
    (name) => name.trim().toLowerCase() === 'content-type',
  );
  if (hasContentType) return headers;
  return { ...headers, 'Content-Type': 'application/json' };
}

export interface HttpEndpointConfig {
  url: string;
  method: WebhookHttpMethod;
  headers: Record<string, string>;
  path_params?: Record<string, string>;
  query_params?: Record<string, string>;
  body: Record<string, unknown>;
  timeout: number;
  rate_limit_per_minute?: number;
}

export interface HttpColumnFormProps {
  tableId: string;
  /** When editing an existing HTTP column, pass the column to preload config. */
  column?: TableColumn | null;
  /** Optional pre-fetched table columns to avoid extra API call. */
  tableColumns?: TableColumn[] | null;
  /** Column order to use when creating a new column. */
  columnOrder?: number;
  onSuccess: () => void;
}

interface HeaderRow {
  id: string;
  key: string;
  value: string;
}

export interface ParamRow {
  id: string;
  key: string;
  columnId: string;
  rawValue: string;
}

export const HttpColumnForm = ({
  tableId,
  column,
  tableColumns: tableColumnsProp,
  columnOrder,
  onSuccess,
}: HttpColumnFormProps) => {
  const parseConfigValueToParamRow = useCallback(
    (key: string, value: unknown, options: ColumnOption[]): ParamRow => {
      const strValue = String(value ?? '');
      const match = strValue.match(/^\{\{(.+?)\}\}$/);
      const token = match?.[1];
      if (token) {
        const byId = options.find((o) => o.id === token);
        const byName = options.find((o) => o.name === token);
        const mappedId = byId?.id || byName?.id;
        if (mappedId) {
          return {
            id: `param-${key}-${Date.now()}`,
            key,
            columnId: mappedId,
            rawValue: '',
          };
        }
        return {
          id: `param-${key}-${Date.now()}`,
          key,
          columnId: '',
          rawValue: strValue,
        };
      }
      return {
        id: `param-${key}-${Date.now()}`,
        key,
        columnId: '',
        rawValue: strValue,
      };
    },
    [],
  );
  const resolveParamRowValueForConfig = useCallback((row: ParamRow): string => {
    if (row.columnId) return `{{${row.columnId}}}`;
    return row.rawValue || '';
  }, []);

  const buildUrlWithQueryParams = useCallback(
    (currentUrl: string, rows: ParamRow[], options: ColumnOption[]): string => {
      const [beforeHash, hashRest] = currentUrl.split('#');
      const base = (beforeHash || '').split('?')[0] || '';
      const hash = hashRest !== undefined ? `#${hashRest}` : '';

      const pairs = rows
        .filter((r) => r.key.trim().length > 0)
        .map((r) => {
          const key = r.key.trim();
          const value = r.columnId
            ? `{{${options.find((o) => o.id === r.columnId)?.name || r.columnId}}}`
            : (r.rawValue || '');
          return value.length > 0 ? `${key}=${value}` : key;
        });

      const query = pairs.length > 0 ? `?${pairs.join('&')}` : '';
      return `${base}${query}${hash}`;
    }, []);

  const isEditMode = Boolean(column?.id);
  const { createColumn, updateColumn, getWorkspaceTable, getTableRows, isAuthReady } = useWorkspaceTablesApi();

  const [displayName, setDisplayName] = useState<string>('');
  const displayNameRef = useRef<HTMLInputElement | null>(null);
  const [timeout, setTimeoutValue] = useState<number>(30);
  const [rateLimitPerMinute, setRateLimitPerMinute] = useState<number>(60);

  const [editorKey, setEditorKey] = useState(0);

  const [method, setMethod] = useState<WebhookHttpMethod>('POST');
  const [url, setUrl] = useState('');
  const [headers, setHeaders] = useState<HeaderRow[]>(() =>
    isEditMode
      ? []
      : [
        {
          id: 'header-default-authorization',
          key: 'Authorization',
          value: '',
        },
      ],
  );
  const [pathParams, setPathParams] = useState<ParamRow[]>([]);
  const [queryParams, setQueryParams] = useState<ParamRow[]>([]);
  // Set to true just before we programmatically update `url` from the params table.
  // The URL→queryParams effect checks this and skips the re-parse, then clears itself.
  const isParamTableEditRef = useRef(false);
  const [bodyJson, setBodyJson] = useState<string>('');
  const [runConditions, setRunConditions] = useState<RunConditions | null>(null);

  const [tableColumns, setTableColumns] = useState<TableColumn[]>([]);
  const [isLoadingColumns, setIsLoadingColumns] = useState(false);
  const [isSaving, setIsSaving] = useState(false);
  const [isTesting, setIsTesting] = useState(false);
  const [testResponse, setTestResponse] = useState<{
    status: number;
    body: unknown;
  } | null>(null);
  const [testError, setTestError] = useState<string | null>(null);
  const [errors, setErrors] = useState<{
    displayName?: string;
    url?: string;
    body?: string;
    timeout?: string;
    rateLimit?: string;
  }>({});

  const bodyEditorRef = useRef<any>(null);

  const columnOptions: ColumnOption[] = useMemo(() => {
    return tableColumns.map((col) => ({
      id: col.id,
      name: col.displayName || col.columnName || col.name || col.id,
      type: (col as any)?.dataType || (col as any)?.type || 'text',
    }));
  }, [tableColumns]);

  // Always-current refs used in imperative handlers to avoid stale closures.
  const columnOptionsRef = useRef(columnOptions);
  columnOptionsRef.current = columnOptions;

  useEffect(() => {
    setDisplayName(
      (column?.displayName ||
        column?.columnName ||
        column?.name ||
        '') as string,
    );

    const httpConfig = (column?.processorConfig as any)?.http_endpoint as
      | HttpEndpointConfig
      | undefined;

    if (httpConfig) {
      setMethod(httpConfig.method || 'POST');
      const baseUrl = httpConfig.url || '';
      setTimeoutValue(
        typeof httpConfig.timeout === 'number' && !Number.isNaN(httpConfig.timeout)
          ? httpConfig.timeout
          : 30,
      );
      setRateLimitPerMinute(
        typeof httpConfig.rate_limit_per_minute === 'number' && httpConfig.rate_limit_per_minute > 0
          ? httpConfig.rate_limit_per_minute
          : 60,
      );

      const headerRows: HeaderRow[] = Object.entries(httpConfig.headers || {}).map(
        ([key, value], index) => ({
          id: `header-${index}-${key}`,
          key,
          value: String(value ?? ''),
        }),
      );
      setHeaders(headerRows);

      const savedPathParams = httpConfig.path_params || {};
      setPathParams(
        Object.entries(savedPathParams).map(([key, value]) =>
          parseConfigValueToParamRow(key, value, columnOptions),
        ),
      );

      const savedQueryParams = httpConfig.query_params || {};
      const queryRows = Object.entries(savedQueryParams).map(([key, value]) =>
        parseConfigValueToParamRow(key, value, columnOptions),
      );
      setQueryParams(queryRows);

      // Treat queryParams as the source of truth on load: sync them into the URL.
      // Mark as param-table driven so the URL→queryParams effect skips re-parsing/clearing.
      if (queryRows.length > 0) {
        isParamTableEditRef.current = true;
        setUrl(buildUrlWithQueryParams(baseUrl, queryRows, columnOptions));
      } else {
        setUrl(baseUrl);
      }

      try {
        const body = httpConfig.body || {};
        setBodyJson(JSON.stringify(body, null, 2));
      } catch {
        setBodyJson('');
      }

      // Load existing run conditions (supports object or JSON string).
      const existingRunConditions = (column?.processorConfig as any)?.run_settings?.run_conditions;
      if (typeof existingRunConditions === 'string') {
        try {
          setRunConditions(JSON.parse(existingRunConditions));
        } catch {
          setRunConditions(null);
        }
      } else if (existingRunConditions && typeof existingRunConditions === 'object') {
        setRunConditions(existingRunConditions as RunConditions);
      } else {
        setRunConditions(null);
      }
    } else {
      setTimeoutValue(30);
      setRunConditions(null);
      setPathParams([]);
      setQueryParams([]);
    }
  }, [column, columnOptions, parseConfigValueToParamRow]);

  useEffect(() => {
    const names = extractPathParamNames(url);
    setPathParams((prev) => {
      const prevByKey = new Map(prev.map((p) => [p.key, p]));
      return names.map((name) => {
        const existing = prevByKey.get(name);
        return (
          existing || {
            id: `path-param-${name}-${Date.now()}`,
            key: name,
            columnId: '',
            rawValue: '',
          }
        );
      });
    });
  }, [extractPathParamNames, url]);

  // ONE-WAY: URL input → queryParams table.
  // When the user types/pastes in the URL field we parse the query string and populate the table.
  // When the params TABLE changes we skip this (isParamTableEditRef) to prevent a loop.
  useEffect(() => {
    if (isParamTableEditRef.current) {
      // URL was set programmatically by a param-table edit — skip re-parse and clear flag.
      isParamTableEditRef.current = false;
      return;
    }
    if (!hasQueryString(url)) {
      setQueryParams([]);
      return;
    }
    const entries = extractQueryEntries(url);
    setQueryParams((prev) => {
      const prevByKey = new Map(prev.map((p) => [p.key, p]));
      return entries.map(({ key, value }) => {
        const existing = prevByKey.get(key);
        if (existing) {
          // Preserve column mapping; refresh raw value if it changed.
          if (!existing.columnId) return { ...existing, rawValue: value };
          return existing;
        }
        return parseConfigValueToParamRow(key, value, columnOptionsRef.current);
      });
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [url]); // ← ONLY url. Do NOT add queryParams — that would recreate the loop.

  const currentColumnOrder = useMemo(() => {
    return column?.columnOrder ?? columnOrder ?? Number.MAX_SAFE_INTEGER;
  }, [column?.columnOrder, columnOrder]);

  useEffect(() => {
    if (tableColumnsProp === undefined) return;
    const available = getAvailableTableColumns(tableColumnsProp ?? []);
    setTableColumns(available);
    setIsLoadingColumns(false);
  }, [tableColumnsProp]);

  useEffect(() => {
    if (tableColumnsProp !== undefined) return;

    const fetchColumns = async () => {
      if (!isAuthReady || !tableId || typeof tableId !== 'string') return;
      try {
        setIsLoadingColumns(true);
        const response = await getWorkspaceTable(tableId);
        const available = getAvailableTableColumns(response.data.columns || []);
        setTableColumns(available);
      } catch (error) {
        console.error('[HttpColumnForm] Failed to fetch table columns:', error);
        toast.error('Failed to load table columns');
      } finally {
        setIsLoadingColumns(false);
      }
    };

    fetchColumns();
  }, [tableColumnsProp, isAuthReady, tableId, getWorkspaceTable]);

  const headerObject = useMemo(() => {
    const obj: Record<string, string> = {};
    headers.forEach((row) => {
      if (row.key.trim()) {
        obj[row.key.trim()] = row.value;
      }
    });
    return obj;
  }, [headers]);

  // ONE-WAY: queryParams table → URL.
  // Called imperatively from every query-param mutation handler.
  // Using functional setUrl so we always get the latest URL base even under rapid edits.
  const syncQueryParamsToUrl = useCallback((newRows: ParamRow[]) => {
    isParamTableEditRef.current = true;
    setUrl((latestUrl) =>
      buildUrlWithQueryParams(latestUrl, newRows, columnOptionsRef.current),
    );
  }, [buildUrlWithQueryParams]);

  const handleReset = useCallback(() => {
    setMethod('POST');
    setUrl('');
    setHeaders([]);
    setPathParams([]);
    setQueryParams([]);
    setBodyJson('');
    setEditorKey((k) => k + 1);
    setRunConditions(null);
    setTimeoutValue(30);
    setErrors({});
    toast.success('Form reset successfully');
  }, []);

  const handleAddHeader = useCallback(() => {
    const newHeader: HeaderRow = {
      id: `header-${Date.now()}`,
      key: '',
      value: '',
    };
    setHeaders((prev) => [...prev, newHeader]);
  }, []);

  const handleRemoveHeader = useCallback((id: string) => {
    setHeaders((prev) => prev.filter((h) => h.id !== id));
  }, []);

  // ── Path-param handlers (keys are read-only, values don't affect the URL) ──────────────
  const handlePathParamRemove = useCallback((id: string) => {
    setPathParams((prev) => prev.filter((p) => p.id !== id));
  }, []);

  const handlePathParamValueChange = useCallback(
    (id: string, value: string) => {
      const isColumn = columnOptionsRef.current.some((o) => o.id === value);
      setPathParams((prev) =>
        prev.map((p) =>
          p.id === id
            ? isColumn
              ? { ...p, columnId: value, rawValue: '' }
              : { ...p, columnId: '', rawValue: value }
            : p,
        ),
      );
    },
    [],
  );

  // ── Query-param handlers (each mutation also rebuilds the URL) ────────────────────────
  const handleAddQueryParam = useCallback(() => {
    // Empty key → no change to URL yet; user will type the key next.
    setQueryParams((prev) => [
      ...prev,
      { id: `query-param-${Date.now()}`, key: '', columnId: '', rawValue: '' },
    ]);
  }, []);

  const handleQueryParamRemove = useCallback(
    (id: string) => {
      let newRows: ParamRow[] = [];
      setQueryParams((prev) => {
        newRows = prev.filter((p) => p.id !== id);
        return newRows;
      });
      syncQueryParamsToUrl(newRows);
    },
    [syncQueryParamsToUrl],
  );

  const handleQueryParamKeyChange = useCallback(
    (id: string, key: string) => {
      let newRows: ParamRow[] = [];
      setQueryParams((prev) => {
        newRows = prev.map((p) => (p.id === id ? { ...p, key } : p));
        return newRows;
      });
      syncQueryParamsToUrl(newRows);
    },
    [syncQueryParamsToUrl],
  );

  const handleQueryParamValueChange = useCallback(
    (id: string, value: string) => {
      const isColumn = columnOptionsRef.current.some((o) => o.id === value);
      let newRows: ParamRow[] = [];
      setQueryParams((prev) => {
        newRows = prev.map((p) =>
          p.id === id
            ? isColumn
              ? { ...p, columnId: value, rawValue: '' }
              : { ...p, columnId: '', rawValue: value }
            : p,
        );
        return newRows;
      });
      syncQueryParamsToUrl(newRows);
    },
    [syncQueryParamsToUrl],
  );

  const handleHeaderKeyChange = useCallback((id: string, key: string) => {
    setHeaders((prev) =>
      prev.map((h) => (h.id === id ? { ...h, key } : h)),
    );
  }, []);

  const handleHeaderValueChange = useCallback((id: string, value: string) => {
    setHeaders((prev) =>
      prev.map((h) => (h.id === id ? { ...h, value } : h)),
    );
  }, []);

  const buildParamObject = useCallback(
    (rows: ParamRow[]): Record<string, string> => {
      const obj: Record<string, string> = {};
      rows.forEach((r) => {
        const key = r.key.trim();
        if (!key) return;
        obj[key] = resolveParamRowValueForConfig(r);
      });
      return obj;
    },
    [resolveParamRowValueForConfig],
  );

  const handleBodyJsonChange = useCallback(
    (value: string) => {
      setBodyJson(value);
      if (errors.body) {
        setErrors((prev) => ({ ...prev, body: undefined }));
      }
    },
    [errors.body],
  );

  const validateForm = useCallback((): boolean => {
    const nextErrors: {
      displayName?: string;
      url?: string;
      body?: string;
      timeout?: string;
      rateLimit?: string;
    } = {};

    if (!displayName.trim()) {
      nextErrors.displayName = 'Display name is required';
    }

    if (!url.trim()) {
      nextErrors.url = 'URL is required';
    } else {
      try {
        // Allow template URLs like /:id and {{column}} by sanitizing for validation.
        const sanitized = url
          .replace(/:([A-Za-z0-9_]+)/g, '1')
          .replace(/\{\{[^}]+\}\}/g, '1');
        new URL(sanitized, 'http://localhost');
      } catch {
        nextErrors.url = 'Please enter a valid URL';
      }
    }

    if (timeout <= 0 || Number.isNaN(timeout)) {
      nextErrors.timeout = 'Timeout must be a positive number of seconds';
    }

    if (!Number.isInteger(rateLimitPerMinute) || rateLimitPerMinute < 1 || rateLimitPerMinute > 600) {
      nextErrors.rateLimit = 'Rate limit must be a whole number between 1 and 600';
    }

    const bodyRequiresContent = method === 'POST' || method === 'PUT' || method === 'PATCH';
    const bodyProvided = bodyJson.trim().length > 0;

    // Only require/validate JSON when:
    // - the method expects content, OR
    // - the user provided a body (advanced use-cases)
    if (bodyRequiresContent || bodyProvided) {
      if (!bodyProvided && bodyRequiresContent) {
        nextErrors.body = 'Request body is required';
      } else {
        try {
          JSON.parse(bodyJson);
        } catch {
          nextErrors.body = 'Body must be valid JSON';
        }
      }
    }

    setErrors(nextErrors);

    // Ensure the user sees the missing field even when scrolled down.
    if (nextErrors.displayName) {
      setTimeout(() => {
        displayNameRef.current?.scrollIntoView({ behavior: 'smooth', block: 'center' });
      }, 50);
    }
    return Object.keys(nextErrors).length === 0;
  }, [displayName, url, timeout, rateLimitPerMinute, bodyJson, method]);

  const buildBodyObject = useCallback((): Record<string, unknown> => {
    try {
      const parsed = JSON.parse(bodyJson || '{}');
      return parsed;
    } catch {
      return {};
    }
  }, [bodyJson]);

  const handleSubmit = useCallback(async () => {
    const isValid = validateForm();
    if (!isValid) {
      if (!displayName.trim()) {
        toast.error('Display name is required before saving');
      }
      return;
    }
    if (!isAuthReady) {
      toast.error(
        `Unable to ${isEditMode ? 'update' : 'create'} HTTP column: auth not ready`,
      );
      return;
    }

    setIsSaving(true);
    try {
      const body = buildBodyObject();
      const requestHasJsonBody = jsonRequestBodyProvided(bodyJson, method);
      const cleanedHeaders = withoutApplicationJsonContentTypeWhenNoBody(
        headerObject,
        requestHasJsonBody,
      );
      const httpEndpoint: HttpEndpointConfig = {
        url: url.trim(),
        method,
        headers: requestHasJsonBody
          ? withJsonContentTypeIfMissing(cleanedHeaders)
          : cleanedHeaders,
        path_params: buildParamObject(pathParams),
        query_params: buildParamObject(queryParams),
        body,
        timeout,
        rate_limit_per_minute: rateLimitPerMinute, // validated 1..600 before save
      };

      if (isEditMode && column?.id) {
        const existingRunSettings = (column.processorConfig as any)?.run_settings || {};
        await updateColumn(tableId, column.id, {
          displayName: displayName.trim(),
          processorConfig: {
            ...(column.processorConfig || {}),
            http_endpoint: httpEndpoint,
            run_settings: {
              ...existingRunSettings,
              depends_on: existingRunSettings.depends_on ?? [],
              trigger_columns: existingRunSettings.trigger_columns ?? [],
              auto_trigger: existingRunSettings.auto_trigger ?? false,
              run_conditions: runConditions || { conditions: [], operator: 'and' },
            },
          },
        } as any);
        toast.success('HTTP column updated successfully');
      } else {
        await createColumn(tableId, {
          displayName: displayName.trim(),
          columnType: 'processor',
          dataType: 'json',
          columnOrder,
          isVisible: true,
          isRequired: false,
          processorConfig: {
            http_endpoint: httpEndpoint,
            run_settings: {
              depends_on: [],
              trigger_columns: [],
              auto_trigger: false,
              run_conditions: runConditions || { conditions: [], operator: 'and' },
            },
          },
        } as any);
        toast.success('HTTP column created successfully');
      }

      onSuccess();
    } catch (error) {
      // apiClient already toasts the backend's specific error message (e.g. which
      // column mapping is misconfigured) — a generic toast here would bury it.
      console.error(
        `[HttpColumnForm] Failed to ${isEditMode ? 'update' : 'create'} HTTP column:`,
        error,
      );
    } finally {
      setIsSaving(false);
    }
  }, [
    buildBodyObject,
    buildParamObject,
    column?.id,
    column?.processorConfig,
    columnOrder,
    createColumn,
    displayName,
    headerObject,
    isAuthReady,
    isEditMode,
    method,
    onSuccess,
    pathParams,
    queryParams,
    rateLimitPerMinute,
    runConditions,
    tableId,
    timeout,
    updateColumn,
    url,
    bodyJson,
  ]);

  const columnIdToDisplayName = useMemo(
    () => createColumnIdToDisplayNameMap(tableColumns),
    [tableColumns],
  );

  const columnNameToId = useMemo(
    () => createColumnNameToIdMap(tableColumns),
    [tableColumns],
  );

  const resolveToken = useCallback(
    (token: string): string | null =>
      resolveTokenToColumnId(token, columnIdToDisplayName, columnNameToId),
    [columnIdToDisplayName, columnNameToId],
  );

  const resolveBody = useCallback(
    (node: unknown, row: TableRowData, missing: Set<string>): unknown =>
      resolveBodyRecursively(node, row, missing, resolveToken),
    [resolveToken],
  );

  // Initialize the Test API hook
  const { handleTestApi: runTestApi, setStateRef } = useHttpTestApi({
    url,
    method,
    bodyJson,
    pathParams,
    queryParams,
    headerObject,
    tableId,
    getTableRows,
    columnIdToDisplayName,
    resolveBodyRecursively: resolveBody,
    resolveParamRowValueForTest,
  });

  // Update the hook's state setters whenever they change
  useEffect(() => {
    setStateRef({
      isTesting,
      setIsTesting,
      setTestError,
      setTestResponse,
    });
  }, [isTesting, setIsTesting, setTestError, setTestResponse, setStateRef]);

  const methodOptions: WebhookHttpMethod[] = ['POST', 'GET', 'PUT', 'PATCH', 'DELETE'];

  const curlPreview = useMemo(
    () =>
      url.trim()
        ? buildHttpCurlCommand({
            method,
            url,
            headers,
            pathParams,
            queryParams,
            bodyJson,
            tableColumns,
            maskSecrets: true,
          })
        : '',
    [bodyJson, headers, method, pathParams, queryParams, tableColumns, url],
  );

  const handleCopyCurl = useCallback(async () => {
    if (!url.trim()) return;
    const rawCurl = buildHttpCurlCommand({
      method,
      url,
      headers,
      pathParams,
      queryParams,
      bodyJson,
      tableColumns,
      maskSecrets: false,
    });
    try {
      await navigator.clipboard.writeText(rawCurl);
      toast.success('Copied cURL command');
    } catch {
      toast.error('Could not copy cURL command');
    }
  }, [bodyJson, headers, method, pathParams, queryParams, tableColumns, url]);

  return (
    <div className="flex flex-col h-full bg-background">
      <div className="flex-1 overflow-y-auto px-4 py-3 space-y-4">
        {/* Column Name */}
        <div className="space-y-1.5">
          <Label htmlFor="displayName" className="text-xs">Column name</Label>
          <Input
            id="displayName"
            ref={displayNameRef}
            value={displayName}
            onChange={(e) => setDisplayName(e.target.value)}
            placeholder="Enter column display name"
            className={errors.displayName ? 'border-destructive' : ''}
          />
          {errors.displayName && (
            <p className="mt-1 text-xs text-destructive">{errors.displayName}</p>
          )}
        </div>

        {/* Request Section */}
        <HttpColumnRequestSection
          method={method}
          url={url}
          timeout={timeout}
          rateLimitPerMinute={rateLimitPerMinute}
          onRateLimitPerMinuteChange={setRateLimitPerMinute}
          errors={errors}
          methodOptions={methodOptions}
          onMethodChange={setMethod}
          onUrlChange={setUrl}
          onTimeoutChange={setTimeoutValue}
          onBodyJsonChange={handleBodyJsonChange}
          onHeadersChange={(headerObj) => {
            const headerRows = Object.entries(headerObj).map(([key, value], index) => ({
              id: `header-${index}-${key}`,
              key,
              value,
            }));
            setHeaders(headerRows);
          }}
        />

        {/* Headers Section */}
        <HttpColumnHeadersSection
          headers={headers}
          onAddHeader={handleAddHeader}
          onRemoveHeader={handleRemoveHeader}
          onKeyChange={handleHeaderKeyChange}
          onValueChange={handleHeaderValueChange}
        />

        {/* Params Section */}
        <HttpColumnParamsSection
          pathParams={pathParams}
          queryParams={queryParams}
          columnOptions={columnOptions}
          onAddQueryParam={handleAddQueryParam}
          onRemovePathParam={handlePathParamRemove}
          onRemoveQueryParam={handleQueryParamRemove}
          onPathParamValueChange={handlePathParamValueChange}
          onQueryParamKeyChange={handleQueryParamKeyChange}
          onQueryParamValueChange={handleQueryParamValueChange}
        />

        {/* Body Section */}
        <HttpColumnBodySection
          method={method}
          bodyJson={bodyJson}
          errors={errors}
          tableColumns={tableColumns}
          isLoadingColumns={isLoadingColumns}
          editorKey={editorKey}
          bodyEditorRef={bodyEditorRef as any}
          onBodyJsonChange={handleBodyJsonChange}
        />

        {/* Run Conditions */}
        <div className="space-y-2">
          <RunConditionSection
            tableId={tableId}
            tableColumns={tableColumns}
            currentColumnOrder={currentColumnOrder}
            initialRunConditions={runConditions}
            onChange={setRunConditions}
          />
        </div>

        {/* Live cURL Preview */}
        {curlPreview ? (
          <div className="space-y-1.5 rounded-lg border border-border bg-muted/30 p-3">
            <div className="flex items-center justify-between">
              <Label className="text-xs font-medium">Live cURL preview</Label>
            </div>
            <pre
              data-testid="http-curl-preview"
              className="max-h-28 overflow-auto whitespace-pre-wrap break-all rounded bg-muted p-2 font-mono text-xs text-muted-foreground"
            >
              {curlPreview}
            </pre>
          </div>
        ) : null}
      </div>

      {/* Test Panel */}
      <HttpColumnTestPanel
        testError={testError}
        testResponse={testResponse}
        isTesting={isTesting}
        onClose={() => {
          setTestResponse(null);
          setTestError(null);
        }}
      />

      {/* Footer with Buttons */}
      <HttpColumnFormFooter
        isEditMode={isEditMode}
        isSaving={isSaving}
        isTesting={isTesting}
        urlTrimmed={url.trim()}
        onReset={handleReset}
        onCopyCurl={handleCopyCurl}
        onTestApi={runTestApi}
        onSubmit={handleSubmit}
      />
    </div>
  );
};


import { useCallback, useRef } from 'react';
import { useAuth } from '@repo/auth/client';
import { toast } from '@repo/design-system/components/ui/sonner';
import type { TableRowData } from '@/services/types';
import type { ParamRow } from './HttpColumnForm';
import type { WebhookHttpMethod } from '../WebhooksModal/utils/curlParser';

interface UseHttpTestApiProps {
  url: string;
  method: WebhookHttpMethod;
  bodyJson: string;
  pathParams: ParamRow[];
  queryParams: ParamRow[];
  headerObject: Record<string, string>;
  tableId: string;
  getTableRows: (id: string, limit: number, offset: number) => Promise<{ data?: TableRowData[] }>;
  columnIdToDisplayName: Map<string, string>;
  resolveBodyRecursively: (node: unknown, row: TableRowData, missing: Set<string>) => unknown;
  resolveParamRowValueForTest: (param: ParamRow, row: TableRowData, missing: Set<string>) => string;
}

export function useHttpTestApi({
  url,
  method,
  bodyJson,
  pathParams,
  queryParams,
  headerObject,
  tableId,
  getTableRows,
  columnIdToDisplayName,
  resolveBodyRecursively,
  resolveParamRowValueForTest,
}: UseHttpTestApiProps) {
  const { getToken } = useAuth();
  const testStateRef = useRef<{
    isTesting: boolean;
    setIsTesting: (v: boolean) => void;
    setTestError: (v: string | null) => void;
    setTestResponse: (v: { status: number; body: unknown } | null) => void;
  } | null>(null);

  const withJsonContentTypeIfMissing = useCallback(
    (headers: Record<string, string>): Record<string, string> => {
      const hasContentType = Object.keys(headers).some(
        (name) => name.trim().toLowerCase() === 'content-type',
      );
      if (hasContentType) return headers;
      return { ...headers, 'Content-Type': 'application/json' };
    },
    [],
  );

  const withoutApplicationJsonContentTypeWhenNoBody = useCallback(
    (headers: Record<string, string>, requestHasJsonBody: boolean): Record<string, string> => {
      if (requestHasJsonBody) return { ...headers };
      const out: Record<string, string> = {};
      for (const [key, val] of Object.entries(headers)) {
        if (
          key.trim().toLowerCase() === 'content-type' &&
          val.trim().toLowerCase().split(';')[0]?.trim() === 'application/json'
        ) {
          continue;
        }
        out[key] = val;
      }
      return out;
    },
    [],
  );

  const handleTestApi = useCallback(async () => {
    if (!testStateRef.current) return;
    const { setIsTesting, setTestError, setTestResponse } = testStateRef.current;

    if (!url.trim()) {
      toast.error('URL is required to test the API');
      return;
    }

    const bodyRequiresContent = method === 'POST' || method === 'PUT' || method === 'PATCH';
    const methodDisallowsBody = method === 'GET';
    const bodyProvided = bodyJson.trim().length > 0;

    if (bodyRequiresContent && !bodyProvided) {
      toast.error(`Request body is required for ${method} requests`);
      return;
    }

    let parsedBody: Record<string, unknown> | undefined = undefined;
    if (bodyProvided && !methodDisallowsBody) {
      try {
        parsedBody = JSON.parse(bodyJson);
      } catch {
        toast.error('Request body must be valid JSON');
        return;
      }
    }

    setIsTesting(true);
    setTestError(null);
    setTestResponse(null);

    try {
      const rowsResponse = await getTableRows(tableId, 1, 1);
      const firstRow = rowsResponse.data?.[0];
      if (!firstRow) {
        console.warn('[HttpColumnForm][TestAPI] Aborted: table has no rows to substitute values from');
        toast.error('Add at least 1 row to test this endpoint');
        return;
      }

      const missingColumnIds = new Set<string>();

      // Resolve URL (path + query)
      const rawUrl = url.trim();
      const [beforeHash, hashRest] = rawUrl.split('#');
      const hash = hashRest !== undefined ? `#${hashRest}` : '';
      const baseWithPath = (beforeHash || '').split('?')[0] || '';

      let resolvedPathUrl = baseWithPath;
      pathParams.forEach((p) => {
        if (!p.key.trim()) return;
        const replacement = resolveParamRowValueForTest(p, firstRow, missingColumnIds);
        resolvedPathUrl = resolvedPathUrl.replaceAll(`:${p.key.trim()}`, replacement);
      });

      const queryPairs = queryParams
        .filter((p) => p.key.trim().length > 0)
        .map((p) => {
          const key = encodeURIComponent(p.key.trim());
          const value = resolveParamRowValueForTest(p, firstRow, missingColumnIds);
          return value.length > 0 ? `${key}=${value}` : key;
        });
      const query = queryPairs.length > 0 ? `?${queryPairs.join('&')}` : '';
      const resolvedUrl = `${resolvedPathUrl}${query}${hash}`;

      // Resolve headers using the same token-to-column resolution as the body,
      // so `{{token}}` behaves consistently (display name or id, cell `{value}` unwrap).
      const resolvedHeaders: Record<string, string> = {};

      Object.entries(headerObject).forEach(([k, v]) => {
        resolvedHeaders[k] = String(
          resolveBodyRecursively(String(v ?? ''), firstRow, missingColumnIds) ?? '',
        );
      });

      // Resolve body
      const resolvedBody =
        parsedBody !== undefined
          ? (resolveBodyRecursively(parsedBody, firstRow, missingColumnIds) as Record<string, unknown>)
          : undefined;

      if (missingColumnIds.size > 0) {
        const missingNames = Array.from(missingColumnIds).map(
          (id) => columnIdToDisplayName.get(id) || id,
        );
        console.warn('[HttpColumnForm][TestAPI] Aborted: first row has no value for mapped columns', missingNames);
        toast.error(
          `Test API failed: missing first-row values for ${missingNames.slice(0, 6).join(', ')}${
            missingNames.length > 6 ? '…' : ''
          }`,
        );
        return;
      }

      const serializedBody =
        !methodDisallowsBody && resolvedBody !== undefined
          ? JSON.stringify(resolvedBody)
          : undefined;
      const hasSerializedJsonBody = serializedBody !== undefined && serializedBody.length > 0;
      const fetchHeaders = hasSerializedJsonBody
        ? withJsonContentTypeIfMissing({ ...resolvedHeaders })
        : withoutApplicationJsonContentTypeWhenNoBody(resolvedHeaders, false);

      // Get authentication token
      const token = await getToken();
      if (!token) {
        setTestError('Authentication failed');
        toast.error('Unable to authenticate. Please try again or refresh the page.');
        return;
      }

      // Send request through local backend proxy to bypass CSP restrictions
      let backendRes: Response;
      try {
        backendRes = await fetch('/api/http-test', {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            Authorization: `Bearer ${token}`,
          },
          body: JSON.stringify({
            url: resolvedUrl,
            method,
            headers: fetchHeaders,
            body: serializedBody,
          }),
        });
      } catch {
        setTestError('Network error');
        toast.error('Could not reach the test server. Please check your connection and try again.');
        return;
      }

      if (!backendRes.ok) {
        setTestError(`Server error (${backendRes.status})`);
        toast.error('Test server encountered an error. Please try again.');
        return;
      }

      let testResponse: { status: number; body: unknown };
      try {
        testResponse = await backendRes.json();
      } catch {
        setTestError('Invalid response');
        toast.error('Test server returned an invalid response. Please try again.');
        return;
      }

      setTestResponse({ status: testResponse.status, body: testResponse.body });

      if (testResponse.status >= 400) {
        toast.error(`Test API failed with status ${testResponse.status}`);
      } else {
        toast.success('Test API request succeeded');
      }
    } catch (error) {
      setTestError('Test failed');
      toast.error('Test API request failed. Please try again.');
      console.debug('[HttpColumnForm][TestAPI] Unexpected error:', error);
    } finally {
      setIsTesting(false);
    }
  }, [
    bodyJson,
    columnIdToDisplayName,
    getTableRows,
    getToken,
    headerObject,
    method,
    pathParams,
    queryParams,
    resolveBodyRecursively,
    resolveParamRowValueForTest,
    tableId,
    url,
    withJsonContentTypeIfMissing,
    withoutApplicationJsonContentTypeWhenNoBody,
  ]);

  return {
    handleTestApi,
    setStateRef: (ref: typeof testStateRef.current) => {
      testStateRef.current = ref;
    },
  };
}

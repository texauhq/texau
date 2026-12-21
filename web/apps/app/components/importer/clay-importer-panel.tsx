'use client';

import { useApiClient } from '@/hooks/useApiClient';
import {
  type ClayImportMappingResult,
  type ClayTableImportRequest,
  type CsvParityReport,
  checkCsvParity,
  mapClayConfigToTexAu,
} from '@/lib/clay-importer';
import { useState } from 'react';

export interface ClayImporterPanelProps {
  workspaceId?: string;
}

export function ClayImporterPanel({ workspaceId }: ClayImporterPanelProps) {
  const { apiClient, isAuthReady } = useApiClient();
  const [clayJson, setClayJson] = useState('');
  const [mappingResult, setMappingResult] =
    useState<ClayImportMappingResult | null>(null);
  const [mappingError, setMappingError] = useState<string | null>(null);
  const [copiedJson, setCopiedJson] = useState(false);

  const [sourceCsv, setSourceCsv] = useState('');
  const [targetCsv, setTargetCsv] = useState('');
  const [keyColumn, setKeyColumn] = useState('email');
  const [parityReport, setParityReport] = useState<CsvParityReport | null>(
    null
  );
  const [parityError, setParityError] = useState<string | null>(null);

  const handleConvertClayConfig = async () => {
    setMappingError(null);
    setCopiedJson(false);
    try {
      const parsed = JSON.parse(clayJson) as ClayTableImportRequest;
      if (workspaceId && isAuthReady && apiClient) {
        try {
          const resp = await apiClient.post<ClayImportMappingResult>(
            `/workspaces/${encodeURIComponent(workspaceId)}/imports/clay/preview`,
            parsed,
            { skipToast: true }
          );
          setMappingResult(resp.data);
          return;
        } catch {
          // Fall back to local offline mapper when backend is unreachable.
        }
      }
      setMappingResult(mapClayConfigToTexAu(parsed));
    } catch (err) {
      setMappingResult(null);
      setMappingError(
        err instanceof Error ? err.message : 'Invalid Clay configuration JSON'
      );
    }
  };

  const handleCopyMappedJson = async () => {
    if (!mappingResult) {
      return;
    }
    try {
      await navigator.clipboard.writeText(
        JSON.stringify(mappingResult.columns, null, 2)
      );
      setCopiedJson(true);
    } catch {
      setCopiedJson(false);
    }
  };

  const handleRunParityCheck = async () => {
    setParityError(null);
    try {
      const opts = {
        keyColumn: keyColumn.trim() || undefined,
        caseInsensitive: true,
        trimWhitespace: true,
      };
      if (workspaceId && isAuthReady && apiClient) {
        try {
          const resp = await apiClient.post<CsvParityReport>(
            `/workspaces/${encodeURIComponent(workspaceId)}/imports/csv-parity`,
            {
              sourceCsv,
              targetCsv,
              keyColumn: opts.keyColumn ?? '',
              caseInsensitive: opts.caseInsensitive,
              trimWhitespace: opts.trimWhitespace,
            },
            { skipToast: true }
          );
          setParityReport(resp.data);
          return;
        } catch {
          // Fall back to local offline parity checker.
        }
      }
      setParityReport(checkCsvParity(sourceCsv, targetCsv, opts));
    } catch (err) {
      setParityReport(null);
      setParityError(
        err instanceof Error ? err.message : 'Failed to compare CSVs'
      );
    }
  };

  return (
    <div className="mx-auto max-w-5xl space-y-8 p-6">
      <section className="space-y-4 rounded-lg border p-5">
        <div>
          <h2 className="font-semibold text-lg">
            Clay-to-TexAu Config Importer
          </h2>
          <p className="text-muted-foreground text-sm">
            Paste a Clay table JSON export to map columns, formulas, and AI
            prompts into a TexAu workbook schema.
          </p>
        </div>
        <textarea
          aria-label="Clay Table JSON"
          className="min-h-[140px] w-full rounded-md border p-3 font-mono text-xs"
          placeholder='{"tableName":"Leads","columns":[{"name":"Email","type":"email"}]}'
          value={clayJson}
          onChange={(e) => setClayJson(e.target.value)}
        />
        <div className="flex items-center gap-3">
          <button
            type="button"
            onClick={handleConvertClayConfig}
            className="rounded-md bg-primary px-4 py-2 font-medium text-primary-foreground text-sm"
          >
            Preview TexAu Mapping
          </button>
          {mappingError && (
            <span className="text-destructive text-sm">{mappingError}</span>
          )}
        </div>
        {mappingResult && (
          <div className="space-y-4 rounded-md bg-muted/40 p-4 text-sm">
            <div className="flex items-center justify-between gap-3">
              <div className="font-medium">
                {mappingResult.tableName} — {mappingResult.mappedCount}/
                {mappingResult.columns.length} columns mapped (
                {mappingResult.coveragePercent.toFixed(1)}%)
              </div>
              <button
                type="button"
                onClick={handleCopyMappedJson}
                className="rounded-md border px-3 py-1 text-xs"
              >
                {copiedJson ? 'Copied JSON' : 'Copy TexAu JSON'}
              </button>
            </div>
            <div className="overflow-x-auto">
              <table className="w-full border-collapse text-left text-xs">
                <thead>
                  <tr className="border-b">
                    <th className="py-1.5 pr-3">Column</th>
                    <th className="py-1.5 pr-3">Slug</th>
                    <th className="py-1.5 pr-3">TexAu Type</th>
                    <th className="py-1.5 pr-3">Data Type</th>
                    <th className="py-1.5 pr-3">Action / Status</th>
                  </tr>
                </thead>
                <tbody>
                  {mappingResult.columns.map((col) => (
                    <tr key={col.columnName} className="border-b last:border-0">
                      <td className="py-1.5 pr-3 font-medium">
                        {col.displayName}
                      </td>
                      <td className="py-1.5 pr-3 font-mono">
                        {col.columnName}
                      </td>
                      <td className="py-1.5 pr-3">{col.columnType}</td>
                      <td className="py-1.5 pr-3">{col.dataType}</td>
                      <td className="py-1.5 pr-3">
                        {col.requiresManualFix
                          ? 'Manual review'
                          : (col.actionKey ?? 'Native')}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <pre className="max-h-48 overflow-auto rounded border bg-background p-2 font-mono text-xs">
              {JSON.stringify(mappingResult.columns, null, 2)}
            </pre>
            {mappingResult.warnings.length > 0 && (
              <ul className="list-disc pl-5 text-warning">
                {mappingResult.warnings.map((w, idx) => (
                  <li key={`${w}-${idx}`}>{w}</li>
                ))}
              </ul>
            )}
          </div>
        )}
      </section>

      <section className="space-y-4 rounded-lg border p-5">
        <div>
          <h2 className="font-semibold text-lg">CSV Parity Checker</h2>
          <p className="text-muted-foreground text-sm">
            Compare a Clay CSV export against a TexAu CSV export to verify
            column and row-level parity.
          </p>
        </div>
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <textarea
            aria-label="Source CSV (Clay)"
            className="min-h-[120px] w-full rounded-md border p-3 font-mono text-xs"
            placeholder="Paste Clay CSV export..."
            value={sourceCsv}
            onChange={(e) => setSourceCsv(e.target.value)}
          />
          <textarea
            aria-label="Target CSV (TexAu)"
            className="min-h-[120px] w-full rounded-md border p-3 font-mono text-xs"
            placeholder="Paste TexAu CSV export..."
            value={targetCsv}
            onChange={(e) => setTargetCsv(e.target.value)}
          />
        </div>
        <div className="flex flex-wrap items-center gap-3">
          <input
            aria-label="Key Column"
            type="text"
            className="rounded-md border px-3 py-2 text-sm"
            placeholder="Key column (e.g. email)"
            value={keyColumn}
            onChange={(e) => setKeyColumn(e.target.value)}
          />
          <button
            type="button"
            onClick={handleRunParityCheck}
            className="rounded-md bg-primary px-4 py-2 font-medium text-primary-foreground text-sm"
          >
            Check CSV Parity
          </button>
          {parityError && (
            <span className="text-destructive text-sm">{parityError}</span>
          )}
        </div>
        {parityReport && (
          <div className="space-y-4 rounded-md bg-muted/40 p-4 text-sm">
            <div className="font-medium">
              Overall Parity: {parityReport.overallParityPercent.toFixed(1)}% (
              {parityReport.matchedRows} matched / {parityReport.mismatchedRows}{' '}
              mismatched rows)
            </div>
            <div>
              Matched Columns:{' '}
              {parityReport.matchedColumns.join(', ') || 'None'} | Missing:{' '}
              {parityReport.missingInTarget.join(', ') || 'None'}
            </div>
            {parityReport.columnParity.length > 0 && (
              <div className="overflow-x-auto">
                <table className="w-full border-collapse text-left text-xs">
                  <thead>
                    <tr className="border-b">
                      <th className="py-1.5 pr-3">Column</th>
                      <th className="py-1.5 pr-3">Matched</th>
                      <th className="py-1.5 pr-3">Mismatched</th>
                      <th className="py-1.5 pr-3">Parity %</th>
                    </tr>
                  </thead>
                  <tbody>
                    {parityReport.columnParity.map((cp) => (
                      <tr
                        key={cp.columnName}
                        className="border-b last:border-0"
                      >
                        <td className="py-1.5 pr-3 font-medium">
                          {cp.columnName}
                        </td>
                        <td className="py-1.5 pr-3">{cp.matchedCells}</td>
                        <td className="py-1.5 pr-3">{cp.mismatchCells}</td>
                        <td className="py-1.5 pr-3">
                          {cp.parityPercent.toFixed(1)}%
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
            {parityReport.sampleDiffs.length > 0 && (
              <div className="space-y-1">
                <div className="font-medium text-xs">
                  Sample Diffs (up to 25)
                </div>
                <div className="overflow-x-auto">
                  <table className="w-full border-collapse text-left text-xs">
                    <thead>
                      <tr className="border-b">
                        <th className="py-1.5 pr-3">Row Key</th>
                        <th className="py-1.5 pr-3">Column</th>
                        <th className="py-1.5 pr-3">Source (Clay)</th>
                        <th className="py-1.5 pr-3">Target (TexAu)</th>
                      </tr>
                    </thead>
                    <tbody>
                      {parityReport.sampleDiffs.map((d, idx) => (
                        <tr
                          key={`${d.rowKey}-${d.columnName}-${idx}`}
                          className="border-b last:border-0"
                        >
                          <td className="py-1.5 pr-3 font-mono">{d.rowKey}</td>
                          <td className="py-1.5 pr-3">{d.columnName}</td>
                          <td className="py-1.5 pr-3">{d.sourceValue}</td>
                          <td className="py-1.5 pr-3">{d.targetValue}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </div>
            )}
          </div>
        )}
      </section>
    </div>
  );
}

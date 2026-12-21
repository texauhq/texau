'use client';

import {
  type BundleImportAction,
  type BundleImportResult,
  type IntegrationBundle,
  useBundleAdminApi,
} from '@/services/bundleAdminApi';
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from '@repo/design-system/components/ui/alert';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Button } from '@repo/design-system/components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@repo/design-system/components/ui/dialog';
import { Label } from '@repo/design-system/components/ui/label';
import { toast } from '@repo/design-system/components/ui/sonner';
import { Textarea } from '@repo/design-system/components/ui/textarea';
import { AlertTriangle, Globe, Info, Upload } from 'lucide-react';
import {
  type ChangeEvent,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react';

export const INSTANCE_VISIBILITY_NOTICE =
  'Packages, actions, and waterfalls saved here are available to all workspaces on this instance.';

interface BundleImportDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onImported?: (result: BundleImportResult) => void;
}

function actionBadgeVariant(action: BundleImportAction) {
  switch (action) {
    case 'create':
      return 'success-subtle' as const;
    case 'update':
      return 'warning-subtle' as const;
    case 'invalid':
      return 'destructive-subtle' as const;
    default:
      return 'neutral-subtle' as const;
  }
}

function extractRequestErrorMessage(err: unknown, fallback: string): string {
  if (err && typeof err === 'object' && 'data' in err) {
    const data = (err as { data?: unknown }).data;
    if (data && typeof data === 'object') {
      const rec = data as {
        errors?: unknown;
        message?: unknown;
        error?: unknown;
      };
      if (Array.isArray(rec.errors) && rec.errors.length > 0) {
        const lines = rec.errors
          .map((item) => {
            if (typeof item === 'string') {
              return item;
            }
            if (item && typeof item === 'object' && 'message' in item) {
              const path =
                'path' in item && typeof item.path === 'string' && item.path
                  ? `${item.path}: `
                  : '';
              return `${path}${String((item as { message: unknown }).message)}`;
            }
            return '';
          })
          .filter(Boolean);
        if (lines.length > 0) {
          return lines.join('\n');
        }
      }
      if (typeof rec.error === 'string' && rec.error.trim()) {
        return rec.error.trim();
      }
      if (typeof rec.message === 'string' && rec.message.trim()) {
        return rec.message.trim();
      }
    }
  }
  if (err && typeof err === 'object' && 'message' in err) {
    const msg = String((err as { message: unknown }).message).trim();
    if (msg) {
      return msg;
    }
  }
  return fallback;
}

export function BundleImportDialog({
  open,
  onOpenChange,
  onImported,
}: BundleImportDialogProps) {
  const { importBundle } = useBundleAdminApi();
  const fileInputRef = useRef<HTMLInputElement>(null);
  const dryRunSeqRef = useRef(0);

  const [rawJson, setRawJson] = useState('');
  const [fileName, setFileName] = useState<string | null>(null);
  const [parseError, setParseError] = useState<string | null>(null);
  const [requestError, setRequestError] = useState<string | null>(null);
  const [overwrite, setOverwrite] = useState(false);
  const [allowSystemOverwrite, setAllowSystemOverwrite] = useState(false);
  const [dryRunResult, setDryRunResult] = useState<BundleImportResult | null>(null);
  const [isValidating, setIsValidating] = useState(false);
  const [isCommitting, setIsCommitting] = useState(false);

  useEffect(() => {
    if (!open) {
      dryRunSeqRef.current += 1;
      setRawJson('');
      setFileName(null);
      setParseError(null);
      setRequestError(null);
      setOverwrite(false);
      setAllowSystemOverwrite(false);
      setDryRunResult(null);
      setIsValidating(false);
      setIsCommitting(false);
      if (fileInputRef.current) {
        fileInputRef.current.value = '';
      }
    }
  }, [open]);

  const previewItems = useMemo(
    () => dryRunResult?.items ?? [],
    [dryRunResult]
  );

  const hasInvalidItem = useMemo(() => {
    if (!dryRunResult) {
      return false;
    }
    return (
      !dryRunResult.valid ||
      previewItems.some((item) => item.action === 'invalid')
    );
  }, [dryRunResult, previewItems]);

  const canCommit = Boolean(
    dryRunResult && !hasInvalidItem && !isValidating && !isCommitting
  );

  const parseBundle = useCallback((text: string): IntegrationBundle | null => {
    const trimmed = text.trim();
    if (!trimmed) {
      setParseError('Paste or upload a *.texau-bundle.json file first.');
      return null;
    }
    try {
      const parsed = JSON.parse(trimmed) as IntegrationBundle;
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
        setParseError('Bundle JSON must be an object.');
        return null;
      }
      setParseError(null);
      return parsed;
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : 'Invalid JSON';
      setParseError(`Invalid JSON: ${msg}`);
      return null;
    }
  }, []);

  const runDryRun = useCallback(
    async (
      sourceText: string,
      opts: { overwrite: boolean; allowSystemOverwrite: boolean }
    ) => {
      const bundle = parseBundle(sourceText);
      if (!bundle) {
        setDryRunResult(null);
        return;
      }

      const seq = ++dryRunSeqRef.current;
      setIsValidating(true);
      setRequestError(null);
      try {
        const result = await importBundle(bundle, {
          dryRun: true,
          overwrite: opts.overwrite,
          allowSystemOverwrite: opts.allowSystemOverwrite,
        });
        if (seq !== dryRunSeqRef.current) {
          return;
        }
        setDryRunResult(result);
      } catch (err: unknown) {
        if (seq !== dryRunSeqRef.current) {
          return;
        }
        setRequestError(
          extractRequestErrorMessage(err, 'Dry-run validation failed')
        );
        setDryRunResult(null);
      } finally {
        if (seq === dryRunSeqRef.current) {
          setIsValidating(false);
        }
      }
    },
    [importBundle, parseBundle]
  );

  const handleFileChange = useCallback(
    async (event: ChangeEvent<HTMLInputElement>) => {
      const file = event.target.files?.[0];
      if (!file) {
        return;
      }
      setFileName(file.name);
      let text: string;
      try {
        text = await file.text();
      } catch {
        setRequestError('Could not read the file. Choose the file again or paste the bundle JSON.');
        return;
      }
      setRawJson(text);
      await runDryRun(text, { overwrite, allowSystemOverwrite });
    },
    [allowSystemOverwrite, overwrite, runDryRun]
  );

  const handleRawJsonChange = useCallback((value: string) => {
    dryRunSeqRef.current += 1;
    setRawJson(value);
    setDryRunResult(null);
    setIsValidating(false);
    setParseError(null);
    setRequestError(null);
  }, []);

  const handleToggleOverwrite = useCallback((checked: boolean) => {
    dryRunSeqRef.current += 1;
    setOverwrite(checked);
    setDryRunResult(null);
    setIsValidating(false);
  }, []);

  const handleToggleAllowSystemOverwrite = useCallback((checked: boolean) => {
    dryRunSeqRef.current += 1;
    setAllowSystemOverwrite(checked);
    setDryRunResult(null);
    setIsValidating(false);
  }, []);

  const handleCommit = useCallback(async () => {
    const bundle = parseBundle(rawJson);
    if (!bundle || !dryRunResult || hasInvalidItem) {
      return;
    }

    setIsCommitting(true);
    setRequestError(null);
    try {
      const result = await importBundle(bundle, {
        dryRun: false,
        overwrite,
        allowSystemOverwrite,
      });
      if (!result.valid) {
        setDryRunResult(result);
        return;
      }
      toast.success('Integration bundle imported.');
      onImported?.(result);
      onOpenChange(false);
    } catch (err: unknown) {
      setRequestError(extractRequestErrorMessage(err, 'Bundle import failed'));
    } finally {
      setIsCommitting(false);
    }
  }, [
    allowSystemOverwrite,
    dryRunResult,
    hasInvalidItem,
    importBundle,
    onImported,
    onOpenChange,
    overwrite,
    parseBundle,
    rawJson,
  ]);

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[min(90dvh,var(--dialog-available-height))] max-w-2xl overflow-y-auto">
        <DialogHeader>
          <DialogTitle>Import Integration Bundle</DialogTitle>
          <DialogDescription>
            Upload or paste a <code>*.texau-bundle.json</code> file. A dry-run
            preview validates every package, action, waterfall, and outbound
            host before anything is written.
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-4">
          <Alert>
            <Info className="h-4 w-4" />
            <AlertTitle>Instance-wide visibility</AlertTitle>
            <AlertDescription>{INSTANCE_VISIBILITY_NOTICE}</AlertDescription>
          </Alert>

          <div className="flex flex-wrap items-center gap-3">
            <input
              ref={fileInputRef}
              type="file"
              accept=".json,.texau-bundle.json,application/json"
              className="hidden"
              aria-label="Upload bundle file"
              onChange={handleFileChange}
            />
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => fileInputRef.current?.click()}
            >
              <Upload className="mr-2 h-4 w-4" />
              Upload .texau-bundle.json
            </Button>
            {fileName ? (
              <span className="text-muted-foreground text-xs">{fileName}</span>
            ) : null}
          </div>

          <div className="space-y-1.5">
            <Label htmlFor="bundle-json-input">Bundle JSON</Label>
            <Textarea
              id="bundle-json-input"
              aria-label="Bundle JSON"
              value={rawJson}
              onChange={(e) => handleRawJsonChange(e.target.value)}
              placeholder='{"format":"texau.integration-bundle","version":1,"packages":[],"actions":[]}'
              rows={7}
              className="font-mono text-xs"
            />
          </div>

          <div className="flex flex-col gap-2 rounded-md border border-border bg-muted/40 p-3">
            <label className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={overwrite}
                onChange={(e) => handleToggleOverwrite(e.target.checked)}
              />
              <span>Overwrite existing non-system items with matching keys</span>
            </label>
            <label className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={allowSystemOverwrite}
                onChange={(e) =>
                  handleToggleAllowSystemOverwrite(e.target.checked)
                }
              />
              <span>Allow system package overwrite (platform admin override)</span>
            </label>
          </div>

          {parseError ? (
            <Alert variant="destructive">
              <AlertTriangle className="h-4 w-4" />
              <AlertTitle>Invalid JSON</AlertTitle>
              <AlertDescription>{parseError}</AlertDescription>
            </Alert>
          ) : null}

          {requestError ? (
            <Alert variant="destructive">
              <AlertTriangle className="h-4 w-4" />
              <AlertTitle>Import Error</AlertTitle>
              <AlertDescription>{requestError}</AlertDescription>
            </Alert>
          ) : null}

          {dryRunResult ? (
            <div className="space-y-3 rounded-md border border-border p-3">
              <div className="flex items-center justify-between">
                <span className="font-medium text-sm">Dry-Run Preview</span>
                <Badge
                  variant={
                    hasInvalidItem ? 'destructive-subtle' : 'success-subtle'
                  }
                >
                  {hasInvalidItem ? 'Invalid' : 'Ready to commit'}
                </Badge>
              </div>

              <div className="space-y-1.5">
                <div className="flex items-center gap-1.5 font-medium text-xs">
                  <Globe className="h-3.5 w-3.5 text-muted-foreground" />
                  <span>Outbound Hosts</span>
                </div>
                {dryRunResult.outboundHosts &&
                dryRunResult.outboundHosts.length > 0 ? (
                  <div className="flex flex-wrap gap-1.5">
                    {dryRunResult.outboundHosts.map((host) => (
                      <Badge
                        key={host}
                        variant="outline"
                        className="font-mono text-xs"
                      >
                        {host}
                      </Badge>
                    ))}
                  </div>
                ) : (
                  <p className="text-muted-foreground text-xs">
                    No outbound hosts detected.
                  </p>
                )}
              </div>

              <div className="space-y-1.5">
                <div className="font-medium text-xs">Planned Changes</div>
                {previewItems.length === 0 ? (
                  <p className="text-muted-foreground text-xs">
                    No items in bundle.
                  </p>
                ) : (
                  <ul className="space-y-1.5">
                    {previewItems.map((item) => (
                      <li
                        key={`${item.kind}:${item.key}`}
                        className="rounded border border-border bg-card p-2 text-xs"
                      >
                        <div className="flex items-center justify-between gap-2">
                          <div className="flex items-center gap-2">
                            <Badge variant="outline">{item.kind}</Badge>
                            <span className="font-mono font-medium">
                              {item.key}
                            </span>
                          </div>
                          <Badge variant={actionBadgeVariant(item.action)}>
                            {item.action}
                          </Badge>
                        </div>
                        {item.errors && item.errors.length > 0 ? (
                          <ul className="mt-1.5 list-disc space-y-0.5 pl-5 text-destructive">
                            {item.errors.map((err, idx) => (
                              <li key={`${err.code}-${idx}`}>
                                <span className="font-mono">{err.path}</span>:{' '}
                                {err.message}
                              </li>
                            ))}
                          </ul>
                        ) : null}
                        {item.warnings && item.warnings.length > 0 ? (
                          <ul className="mt-1.5 list-disc space-y-0.5 pl-5 text-muted-foreground">
                            {item.warnings.map((warn, idx) => (
                              <li key={`${warn.code}-${idx}`}>
                                <span className="font-mono">{warn.path}</span>:{' '}
                                {warn.message}
                              </li>
                            ))}
                          </ul>
                        ) : null}
                      </li>
                    ))}
                  </ul>
                )}
              </div>

              {dryRunResult.errors && dryRunResult.errors.length > 0 ? (
                <div className="space-y-1">
                  <div className="font-medium text-destructive text-xs">
                    Errors ({dryRunResult.errors.length})
                  </div>
                  <ul className="list-disc space-y-0.5 pl-5 text-destructive text-xs">
                    {dryRunResult.errors.map((err, idx) => (
                      <li key={`root-err-${err.code}-${idx}`}>
                        {err.path ? (
                          <span className="font-mono">{err.path}: </span>
                        ) : null}
                        {err.message}
                      </li>
                    ))}
                  </ul>
                </div>
              ) : null}

              {dryRunResult.warnings && dryRunResult.warnings.length > 0 ? (
                <div className="space-y-1">
                  <div className="font-medium text-xs">
                    Warnings ({dryRunResult.warnings.length})
                  </div>
                  <ul className="list-disc space-y-0.5 pl-5 text-muted-foreground text-xs">
                    {dryRunResult.warnings.map((warn, idx) => (
                      <li key={`root-warn-${warn.code}-${idx}`}>
                        {warn.path ? (
                          <span className="font-mono">{warn.path}: </span>
                        ) : null}
                        {warn.message}
                      </li>
                    ))}
                  </ul>
                </div>
              ) : null}
            </div>
          ) : null}
        </div>

        <DialogFooter className="gap-2">
          <Button
            type="button"
            variant="outline"
            onClick={() => onOpenChange(false)}
          >
            Cancel
          </Button>
          <Button
            type="button"
            variant="secondary"
            disabled={isValidating || !rawJson.trim()}
            onClick={() => runDryRun(rawJson, { overwrite, allowSystemOverwrite })}
          >
            {isValidating ? 'Validating...' : 'Validate Dry Run'}
          </Button>
          <Button
            type="button"
            disabled={!canCommit}
            onClick={handleCommit}
          >
            {isCommitting ? 'Committing...' : 'Commit Import'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

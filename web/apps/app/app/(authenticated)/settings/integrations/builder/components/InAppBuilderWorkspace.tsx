'use client';

import {
  type AdminActionSummary,
  type AdminPackageSummary,
  type AdminWaterfallTemplateSummary,
  type BundleImportResult,
  useBundleAdminApi,
} from '@/services/bundleAdminApi';
import { AssetIcon } from '@/components/AssetIcon';
import { selectActiveWorkspace } from '@/store/selectors';
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from '@repo/design-system/components/ui/alert';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Button } from '@repo/design-system/components/ui/button';
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@repo/design-system/components/ui/card';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import { toast } from '@repo/design-system/components/ui/sonner';
import { Textarea } from '@repo/design-system/components/ui/textarea';
import {
  ArrowLeft,
  Download,
  ExternalLink,
  Info,
  Play,
  Save,
  Sparkles,
  Upload,
  Wrench,
} from 'lucide-react';
import Link from 'next/link';
import { useCallback, useEffect, useState } from 'react';
import { useSelector } from 'react-redux';
import {
  BundleImportDialog,
  INSTANCE_VISIBILITY_NOTICE,
} from './BundleImportDialog';

function isSafeHttpsUrl(raw: string | undefined): raw is string {
  if (!raw) {
    return false;
  }
  try {
    const parsed = new URL(raw);
    return parsed.protocol === 'https:';
  } catch {
    return false;
  }
}

function SafeIcon({
  iconUrl,
  alt,
  fallback,
}: {
  iconUrl?: string;
  alt: string;
  fallback: string;
}) {
  const initial = (
    <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded bg-muted font-semibold text-foreground text-xs">
      {fallback.charAt(0).toUpperCase() || '?'}
    </span>
  );
  // AssetIcon serves TexAu bucket icons from the local assets on self-hosted
  // installs, and shows the initial when the image fails to load.
  return (
    <AssetIcon
      src={isSafeHttpsUrl(iconUrl) ? iconUrl : undefined}
      alt={alt}
      width={28}
      height={28}
      className="h-7 w-7 shrink-0 rounded object-contain"
      fallback={initial}
    />
  );
}

function formatApiError(err: unknown, fallback: string): string {
  if (err && typeof err === 'object' && 'data' in err) {
    const data = (err as { data?: unknown }).data;
    if (data && typeof data === 'object') {
      const rec = data as {
        errors?: unknown;
        error?: unknown;
        message?: unknown;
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
  if (err instanceof Error && err.message.trim()) {
    return err.message;
  }
  return fallback;
}

function downloadJsonFile(filename: string, payload: unknown) {
  const blob = new Blob([JSON.stringify(payload, null, 2)], {
    type: 'application/json',
  });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = filename;
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  URL.revokeObjectURL(url);
}

export function InAppBuilderWorkspace() {
  const activeWorkspace = useSelector(selectActiveWorkspace);
  const {
    isAuthReady,
    getConfig,
    listPackages,
    listActions,
    listWaterfallTemplates,
    exportBundle,
    getActionForAdmin,
    updateAction,
    saveAction,
    validateAction,
    testAction,
    generateAction,
    editActionJson,
  } = useBundleAdminApi();

  const [packages, setPackages] = useState<AdminPackageSummary[]>([]);
  const [actions, setActions] = useState<AdminActionSummary[]>([]);
  const [waterfalls, setWaterfalls] = useState<AdminWaterfallTemplateSummary[]>(
    []
  );
  const [actionBuilderAI, setActionBuilderAI] = useState(false);
  const [isLoading, setIsLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);

  const [importDialogOpen, setImportDialogOpen] = useState(false);
  const [recentActionKey, setRecentActionKey] = useState<string | null>(null);

  // Live action editor & test state
  const [selectedActionId, setSelectedActionId] = useState<string | null>(null);
  const [selectedPackageId, setSelectedPackageId] = useState<string>('');
  const [editorJson, setEditorJson] = useState<string>('');
  const [testInputsJson, setTestInputsJson] = useState<string>('{}');
  const [editorOutput, setEditorOutput] = useState<string | null>(null);
  const [isBusy, setIsBusy] = useState(false);

  // Optional AI generate/edit state
  const [showAiGenerate, setShowAiGenerate] = useState(false);
  const [aiCurl, setAiCurl] = useState('');
  const [aiSampleResponse, setAiSampleResponse] = useState('');
  const [aiEditInstruction, setAiEditInstruction] = useState('');

  const loadWorkspaceData = useCallback(async () => {
    if (!isAuthReady) {
      return;
    }
    setIsLoading(true);
    setLoadError(null);
    try {
      const [configRes, pkgRes, actRes, wfRes] = await Promise.all([
        getConfig().catch(() => ({ capabilities: { actionBuilderAI: false } })),
        listPackages({ limit: 100 }),
        listActions({ limit: 100 }),
        listWaterfallTemplates({ limit: 100 }).catch(() => ({ data: [] })),
      ]);
      setActionBuilderAI(Boolean(configRes?.capabilities?.actionBuilderAI));
      setPackages(Array.isArray(pkgRes?.data) ? pkgRes.data : []);
      setActions(Array.isArray(actRes?.data) ? actRes.data : []);
      setWaterfalls(Array.isArray(wfRes?.data) ? wfRes.data : []);
    } catch (err: unknown) {
      setLoadError(formatApiError(err, 'Failed to load builder catalog'));
    } finally {
      setIsLoading(false);
    }
  }, [getConfig, isAuthReady, listActions, listPackages, listWaterfallTemplates]);

  useEffect(() => {
    loadWorkspaceData();
  }, [loadWorkspaceData]);

  const handleExportPackage = useCallback(
    async (packageKey: string) => {
      try {
        const bundle = await exportBundle({ packageKey });
        downloadJsonFile(`${packageKey}.texau-bundle.json`, bundle);
        toast.success(`Exported ${packageKey}.texau-bundle.json`);
      } catch {
        // Error toast handled by apiClient
      }
    },
    [exportBundle]
  );

  const handleExportAction = useCallback(
    async (actionKey: string) => {
      try {
        const bundle = await exportBundle({ actionKey });
        downloadJsonFile(`${actionKey}.texau-bundle.json`, bundle);
        toast.success(`Exported ${actionKey}.texau-bundle.json`);
      } catch {
        // Error toast handled by apiClient
      }
    },
    [exportBundle]
  );

  const handleExportWaterfall = useCallback(
    async (waterfallKey: string) => {
      try {
        const bundle = await exportBundle({ waterfallKey });
        downloadJsonFile(`${waterfallKey}.texau-bundle.json`, bundle);
        toast.success(`Exported ${waterfallKey}.texau-bundle.json`);
      } catch {
        // Error toast handled by apiClient
      }
    },
    [exportBundle]
  );

  const handleSelectAction = useCallback(
    async (action: AdminActionSummary) => {
      setIsBusy(true);
      setEditorOutput(null);
      try {
        const res = await getActionForAdmin(action.id);
        const data = res?.data ?? action;
        setSelectedActionId(action.id);
        setSelectedPackageId(data.packageId ?? action.packageId ?? '');
        setEditorJson(JSON.stringify(data, null, 2));
      } catch (err: unknown) {
        setEditorOutput(formatApiError(err, 'Failed to load action details'));
      } finally {
        setIsBusy(false);
      }
    },
    [getActionForAdmin]
  );

  const parseEditorJson = useCallback((): Record<string, unknown> | null => {
    try {
      const parsed = JSON.parse(editorJson);
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
        setEditorOutput('Action JSON must be a JSON object.');
        return null;
      }
      return parsed as Record<string, unknown>;
    } catch (err: unknown) {
      setEditorOutput(
        `Invalid Action JSON: ${err instanceof Error ? err.message : 'parse error'}`
      );
      return null;
    }
  }, [editorJson]);

  const handleValidateAction = useCallback(async () => {
    const actionData = parseEditorJson();
    if (!actionData) {
      return;
    }
    setIsBusy(true);
    try {
      const res = await validateAction({ actionData });
      setEditorOutput(JSON.stringify(res, null, 2));
    } catch (err: unknown) {
      setEditorOutput(formatApiError(err, 'Action validation failed'));
    } finally {
      setIsBusy(false);
    }
  }, [parseEditorJson, validateAction]);

  const handleTestAction = useCallback(async () => {
    const actionData = parseEditorJson();
    if (!actionData) {
      return;
    }
    const pkgId =
      selectedPackageId ||
      (typeof actionData.packageId === 'string' ? actionData.packageId : '');
    if (!pkgId) {
      setEditorOutput('Select or specify a packageId before testing.');
      return;
    }

    let testInputs: Record<string, string>;
    try {
      const parsedInputs = JSON.parse(testInputsJson || '{}');
      if (!parsedInputs || typeof parsedInputs !== 'object' || Array.isArray(parsedInputs)) {
        setEditorOutput('Test inputs must be a JSON object.');
        return;
      }
      testInputs = Object.fromEntries(
        Object.entries(parsedInputs as Record<string, unknown>).map(([k, v]) => [
          k,
          v == null ? '' : String(v),
        ])
      );
    } catch (err: unknown) {
      setEditorOutput(
        `Invalid test inputs JSON: ${err instanceof Error ? err.message : 'parse error'}`
      );
      return;
    }

    setIsBusy(true);
    try {
      const res = await testAction(
        { actionData, testInputs, packageId: pkgId },
        activeWorkspace?.id
      );
      setEditorOutput(JSON.stringify(res, null, 2));
    } catch (err: unknown) {
      setEditorOutput(formatApiError(err, 'Action test failed'));
    } finally {
      setIsBusy(false);
    }
  }, [activeWorkspace?.id, parseEditorJson, selectedPackageId, testAction, testInputsJson]);

  const handleSaveAction = useCallback(async () => {
    const actionData = parseEditorJson();
    if (!actionData) {
      return;
    }
    setIsBusy(true);
    try {
      const res = selectedActionId
        ? await updateAction(selectedActionId, { actionData })
        : await saveAction({ actionData });
      setEditorOutput(JSON.stringify(res, null, 2));
      if (res?.success) {
        const savedKey =
          res.data?.actionKey ||
          (typeof actionData.actionKey === 'string' ? actionData.actionKey : null);
        setRecentActionKey(savedKey ?? '');
        toast.success('Action saved.');
        await loadWorkspaceData();
      }
    } catch (err: unknown) {
      setEditorOutput(formatApiError(err, 'Failed to save action'));
    } finally {
      setIsBusy(false);
    }
  }, [loadWorkspaceData, parseEditorJson, saveAction, selectedActionId, updateAction]);

  const handleAiGenerate = useCallback(async () => {
    const pkgId = selectedPackageId || packages[0]?.id || '';
    if (!pkgId || !aiCurl.trim() || !aiSampleResponse.trim()) {
      setEditorOutput('Package, cURL command, and sample API response are required.');
      return;
    }
    setIsBusy(true);
    try {
      const res = await generateAction({
        packageId: pkgId,
        curlCommand: aiCurl,
        apiResponse: aiSampleResponse,
      });
      if (res?.data) {
        setSelectedActionId(null);
        setSelectedPackageId(pkgId);
        setEditorJson(JSON.stringify(res.data, null, 2));
        setShowAiGenerate(false);
      }
      setEditorOutput(JSON.stringify(res, null, 2));
    } catch (err: unknown) {
      setEditorOutput(formatApiError(err, 'AI generation failed'));
    } finally {
      setIsBusy(false);
    }
  }, [aiCurl, aiSampleResponse, generateAction, packages, selectedPackageId]);

  const handleAiEdit = useCallback(async () => {
    const currentJson = parseEditorJson();
    if (!currentJson || !aiEditInstruction.trim()) {
      return;
    }
    setIsBusy(true);
    try {
      const res = await editActionJson({
        currentJson,
        instruction: aiEditInstruction,
      });
      if (res?.data) {
        setEditorJson(JSON.stringify(res.data, null, 2));
        setAiEditInstruction('');
      }
      setEditorOutput(JSON.stringify(res, null, 2));
    } catch (err: unknown) {
      setEditorOutput(formatApiError(err, 'AI edit failed'));
    } finally {
      setIsBusy(false);
    }
  }, [aiEditInstruction, editActionJson, parseEditorJson]);

  const handleImported = useCallback(
    (result: BundleImportResult) => {
      const importedAction = (result.items ?? []).find(
        (item) => item.kind === 'action'
      );
      setRecentActionKey(importedAction?.key ?? '');
      void loadWorkspaceData();
    },
    [loadWorkspaceData]
  );

  const openTableHref = recentActionKey
    ? `/workbooks?actionKey=${encodeURIComponent(recentActionKey)}`
    : '/workbooks';

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="space-y-1">
          <div className="flex items-center gap-2">
            <Button variant="ghost" size="sm" asChild>
              <Link href="/settings/integrations">
                <ArrowLeft className="mr-1.5 h-4 w-4" />
                Back to Integrations
              </Link>
            </Button>
          </div>
          <h2 className="flex items-center gap-2 font-semibold text-xl">
            <Wrench className="h-5 w-5" />
            Integration &amp; Action Builder
          </h2>
          <p className="text-muted-foreground text-sm">
            Import, export, edit, and test packages, actions, and waterfall
            bundles with your workspace credentials.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {actionBuilderAI ? (
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => setShowAiGenerate((prev) => !prev)}
            >
              <Sparkles className="mr-2 h-4 w-4" />
              AI Generate
            </Button>
          ) : null}
          <Button
            type="button"
            size="sm"
            onClick={() => setImportDialogOpen(true)}
          >
            <Upload className="mr-2 h-4 w-4" />
            Import Bundle
          </Button>
        </div>
      </div>

      <Alert>
        <Info className="h-4 w-4" />
        <AlertTitle>Instance-wide visibility</AlertTitle>
        <AlertDescription>{INSTANCE_VISIBILITY_NOTICE}</AlertDescription>
      </Alert>

      {recentActionKey !== null ? (
        <Alert>
          <ExternalLink className="h-4 w-4" />
          <AlertTitle>Ready to use in tables</AlertTitle>
          <AlertDescription className="flex flex-wrap items-center justify-between gap-3">
            <span>
              Your changes are live across workspaces on this instance.
            </span>
            <Button size="sm" variant="outline" asChild>
              <Link href={openTableHref}>Open a table with this action</Link>
            </Button>
          </AlertDescription>
        </Alert>
      ) : null}

      {actionBuilderAI && showAiGenerate ? (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">AI Generate Action</CardTitle>
            <CardDescription>
              Paste a cURL command and sample JSON response to draft an action
              definition.
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-3">
            <div className="space-y-1.5">
              <Label htmlFor="ai-package-select">Target Package</Label>
              <select
                id="ai-package-select"
                value={selectedPackageId || packages[0]?.id || ''}
                onChange={(e) => setSelectedPackageId(e.target.value)}
                className="flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-foreground text-sm shadow-xs focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
              >
                {packages.length === 0 ? (
                  <option value="">No packages available</option>
                ) : (
                  packages.map((pkg) => (
                    <option key={pkg.id} value={pkg.id}>
                      {pkg.displayName} ({pkg.packageKey})
                    </option>
                  ))
                )}
              </select>
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="ai-curl-input">cURL command</Label>
              <Textarea
                id="ai-curl-input"
                rows={3}
                value={aiCurl}
                onChange={(e) => setAiCurl(e.target.value)}
                placeholder="curl -X GET https://api.example.com/v1/contacts"
                className="font-mono text-xs"
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="ai-response-input">Sample API response</Label>
              <Textarea
                id="ai-response-input"
                rows={4}
                value={aiSampleResponse}
                onChange={(e) => setAiSampleResponse(e.target.value)}
                placeholder='{"id": "123", "email": "ada@example.com"}'
                className="font-mono text-xs"
              />
            </div>
            <Button
              type="button"
              size="sm"
              disabled={isBusy}
              onClick={handleAiGenerate}
            >
              <Sparkles className="mr-2 h-4 w-4" />
              Generate Draft
            </Button>
          </CardContent>
        </Card>
      ) : null}

      {isLoading ? (
        <div className="py-12 text-center text-muted-foreground text-sm">
          Loading packages and actions...
        </div>
      ) : loadError ? (
        <Alert variant="destructive">
          <AlertTitle>Failed to load catalog</AlertTitle>
          <AlertDescription>{loadError}</AlertDescription>
        </Alert>
      ) : (
        <div className="grid gap-6 lg:grid-cols-2">
          <Card>
            <CardHeader>
              <CardTitle className="text-base">
                Packages ({packages.length})
              </CardTitle>
              <CardDescription>
                Export any package and its actions as a portable bundle.
              </CardDescription>
            </CardHeader>
            <CardContent className="space-y-2">
              {packages.length === 0 ? (
                <p className="text-muted-foreground text-sm">
                  No packages found.
                </p>
              ) : (
                packages.map((pkg) => (
                  <div
                    key={pkg.id}
                    className="flex items-center justify-between gap-3 rounded-md border border-border p-3"
                  >
                    <div className="flex min-w-0 items-center gap-2.5">
                      <SafeIcon
                        iconUrl={pkg.iconUrl}
                        alt={pkg.displayName}
                        fallback={pkg.displayName}
                      />
                      <div className="min-w-0">
                        <div className="truncate font-medium text-sm">
                          {pkg.displayName}
                        </div>
                        <div className="truncate font-mono text-muted-foreground text-xs">
                          {pkg.packageKey}
                        </div>
                      </div>
                    </div>
                    <div className="flex shrink-0 items-center gap-2">
                      {pkg.isSystemPackage ? (
                        <Badge variant="outline">System</Badge>
                      ) : null}
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={() => handleExportPackage(pkg.packageKey)}
                      >
                        <Download className="mr-1.5 h-3.5 w-3.5" />
                        Export Bundle
                      </Button>
                    </div>
                  </div>
                ))
              )}
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">
                Actions ({actions.length})
              </CardTitle>
              <CardDescription>
                Select an action to edit, test with stored workspace
                credentials, or export.
              </CardDescription>
            </CardHeader>
            <CardContent className="space-y-2">
              {actions.length === 0 ? (
                <p className="text-muted-foreground text-sm">
                  No actions found.
                </p>
              ) : (
                actions.map((action) => (
                  <div
                    key={action.id}
                    className="flex items-center justify-between gap-3 rounded-md border border-border p-3"
                  >
                    <div className="flex min-w-0 items-center gap-2.5">
                      <SafeIcon
                        iconUrl={action.iconUrl}
                        alt={action.displayName}
                        fallback={action.displayName}
                      />
                      <div className="min-w-0">
                        <div className="truncate font-medium text-sm">
                          {action.displayName}
                        </div>
                        <div className="truncate font-mono text-muted-foreground text-xs">
                          {action.actionKey}
                        </div>
                      </div>
                    </div>
                    <div className="flex shrink-0 items-center gap-1.5">
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={() => handleSelectAction(action)}
                      >
                        Edit &amp; Test
                      </Button>
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        onClick={() => handleExportAction(action.actionKey)}
                        aria-label={`Export ${action.displayName}`}
                      >
                        <Download className="h-3.5 w-3.5" />
                      </Button>
                    </div>
                  </div>
                ))
              )}
            </CardContent>
          </Card>

          <Card className="lg:col-span-2">
            <CardHeader>
              <CardTitle className="text-base">
                Waterfalls ({waterfalls.length})
              </CardTitle>
              <CardDescription>
                Export any waterfall template along with its referenced actions
                and packages as a portable bundle.
              </CardDescription>
            </CardHeader>
            <CardContent className="space-y-2">
              {waterfalls.length === 0 ? (
                <p className="text-muted-foreground text-sm">
                  No waterfall templates found.
                </p>
              ) : (
                waterfalls.map((wf) => (
                  <div
                    key={wf.id}
                    className="flex items-center justify-between gap-3 rounded-md border border-border p-3"
                  >
                    <div className="min-w-0">
                      <div className="truncate font-medium text-sm">
                        {wf.templateName}
                      </div>
                      <div className="truncate font-mono text-muted-foreground text-xs">
                        {wf.templateKey}
                      </div>
                    </div>
                    <div className="flex shrink-0 items-center gap-2">
                      {wf.isSystemTemplate ? (
                        <Badge variant="outline">System</Badge>
                      ) : null}
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        aria-label={`Export waterfall ${wf.templateName}`}
                        onClick={() => handleExportWaterfall(wf.templateKey)}
                      >
                        <Download className="mr-1.5 h-3.5 w-3.5" />
                        Export Bundle
                      </Button>
                    </div>
                  </div>
                ))
              )}
            </CardContent>
          </Card>
        </div>
      )}

      {editorJson ? (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">
              {selectedActionId ? 'Edit & Test Action' : 'Draft Action'}
            </CardTitle>
            <CardDescription>
              Tests execute against your active workspace&apos;s stored
              integration credentials.
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="space-y-1.5">
              <Label htmlFor="action-json-editor">Action JSON</Label>
              <Textarea
                id="action-json-editor"
                rows={12}
                value={editorJson}
                onChange={(e) => setEditorJson(e.target.value)}
                className="font-mono text-xs"
              />
            </div>

            {actionBuilderAI ? (
              <div className="flex flex-wrap items-end gap-2">
                <div className="min-w-[240px] flex-1 space-y-1">
                  <Label htmlFor="ai-edit-instruction">AI Edit Instruction</Label>
                  <Input
                    id="ai-edit-instruction"
                    value={aiEditInstruction}
                    onChange={(e) => setAiEditInstruction(e.target.value)}
                    placeholder="e.g. Add optional limit query parameter"
                  />
                </div>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={isBusy || !aiEditInstruction.trim()}
                  onClick={handleAiEdit}
                >
                  <Sparkles className="mr-1.5 h-3.5 w-3.5" />
                  AI Edit
                </Button>
              </div>
            ) : null}

            <div className="space-y-1.5">
              <Label htmlFor="test-inputs-json">Test Inputs (JSON)</Label>
              <Textarea
                id="test-inputs-json"
                rows={3}
                value={testInputsJson}
                onChange={(e) => setTestInputsJson(e.target.value)}
                className="font-mono text-xs"
              />
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={isBusy}
                onClick={handleValidateAction}
              >
                Validate
              </Button>
              <Button
                type="button"
                variant="secondary"
                size="sm"
                disabled={isBusy}
                onClick={handleTestAction}
              >
                <Play className="mr-1.5 h-3.5 w-3.5" />
                Test with Workspace Credentials
              </Button>
              <Button
                type="button"
                size="sm"
                disabled={isBusy}
                onClick={handleSaveAction}
              >
                <Save className="mr-1.5 h-3.5 w-3.5" />
                Save Action
              </Button>
            </div>

            {editorOutput ? (
              <pre className="max-h-64 overflow-auto rounded-md border border-border bg-muted p-3 font-mono text-xs">
                {editorOutput}
              </pre>
            ) : null}
          </CardContent>
        </Card>
      ) : null}

      <BundleImportDialog
        open={importDialogOpen}
        onOpenChange={setImportDialogOpen}
        onImported={handleImported}
      />
    </div>
  );
}

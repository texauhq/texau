'use client';

import { AssetIcon } from '@/components/AssetIcon';
import { useWorkbooksApi } from '@/services/workbooksApi';
import { useTablesApi } from '@/services/tablesApi';
import type {
  Action,
  ImportCreateRequest,
  ImportCreateResponse,
  // Template, // Dashboard template recommendations are temporarily disabled.
} from '@/services/types';
import type { IntegrationProvider } from '@/services/integrationsApi';
import { useIntegrationsApi } from '@/services/integrationsApi';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import { getWorkspaceFromStorage } from '@/utils/workspace';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Button } from '@repo/design-system/components/ui/button';
import { Card } from '@repo/design-system/components/ui/card';
import {
  Dialog,
  DialogContent,
  DialogTitle,
} from '@repo/design-system/components/ui/dialog';
import { Skeleton } from '@repo/design-system/components/ui/skeleton';
// import { Separator } from '@repo/design-system/components/ui/separator';
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@repo/design-system/components/ui/tooltip';
import {
  Calendar,
  CheckIcon,
  InfoIcon,
} from 'lucide-react';
import { useRouter } from 'next/navigation';
import { useCallback, useEffect, useRef, useState } from 'react';
import { useApiClient } from '@/hooks/useApiClient';
import { CSVImportFlow } from '@/app/(authenticated)/workbooks/[workbookId]/[tableId]/components/TableTabs/CSVImport';
import { DashboardRecentTables } from './DashboardRecentTables';
// import { FindActions } from './FindActions';
import { QuickActions } from './QuickActions';
import { useBillingSubscription } from '@/store/hooks/useBilling';
import { useUser } from '@repo/auth/client';
import { useSelector } from 'react-redux';
import { selectActiveWorkspace, selectIsOnboarded } from '@/store/selectors';
import { AboutYouModal } from './AboutYouModal';

// Milestone type
interface Milestone {
  name: string;
  display_name: string;
  description: string;
  credits: number;
  completed: boolean;
}

// Progress Item Component
const ProgressItem = ({
  label,
  description,
  completed = false,
  number,
  credits,
}: {
  label: string;
  description?: string;
  completed?: boolean;
  number?: string;
  credits: string;
}) => (
  <div className="flex gap-2">
    <div
      className={`flex h-6 w-6 shrink-0 items-center justify-center rounded-full mt-0.5 ${completed ? 'bg-success' : 'bg-border'}`}
    >
      {completed ? (
        <CheckIcon className="h-4 w-4 text-white" strokeWidth={2} />
      ) : (
        <span className="font-light text-muted-foreground text-sm leading-[120%]">
          {number}
        </span>
      )}
    </div>
    <div className="flex flex-1 items-center justify-between gap-2 min-w-0">
      {description ? (
        <Tooltip>
          <TooltipTrigger asChild>
            <span className="font-light text-foreground text-sm leading-[120%] break-words cursor-help">
              {label}
            </span>
          </TooltipTrigger>
          <TooltipContent
            side="top"
            className="max-w-xs bg-foreground text-white"
            sideOffset={8}
          >
            <p className="text-xs leading-relaxed">{description}</p>
          </TooltipContent>
        </Tooltip>
      ) : (
        <span className="font-light text-foreground text-sm leading-[120%] break-words">
          {label}
        </span>
      )}
      <Badge className="rounded-lg bg-accent px-1.5 py-0.5 font-light text-primary text-sm leading-[120%] shrink-0">
        {credits}
      </Badge>
    </div>
  </div>
);

// CRM Import Modal
const CRMImportModal = ({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) => {
  const router = useRouter();
  const { createWorkbook, getWorkbook, isAuthReady: isCreateWorkbookAuthReady } = useWorkbooksApi();
  const { getProviders, isAuthReady: isIntegrationsAuthReady } = useIntegrationsApi();
  const { getActions, isAuthReady: isTablesAuthReady } = useWorkspaceTablesApi();
  const { createTable } = useTablesApi();

  const { subscription } = useBillingSubscription();

  type Step =
    | 'loadingProviders'
    | 'noConnected'
    | 'selectProvider'
    | 'loadingActions'
    | 'selectAction';

  const FILTER_CRM_ONLY = true;

  const [step, setStep] = useState<Step>('loadingProviders');
  const [providers, setProviders] = useState<IntegrationProvider[]>([]);
  const [selectedProvider, setSelectedProvider] = useState<IntegrationProvider | null>(null);
  const [actions, setActions] = useState<Action[]>([]);
  const [error, setError] = useState<string | null>(null);

  const connectedProviders = providers.filter((p) => p.isConnected);
  const eligibleProviders = FILTER_CRM_ONLY
    ? connectedProviders.filter((p) =>
      (p.categories ?? []).some((c) => c.toLowerCase() === 'crm')
    )
    : connectedProviders;

  // Reset modal state when closed
  useEffect(() => {
    if (open) return;
    setStep('loadingProviders');
    setProviders([]);
    setSelectedProvider(null);
    setActions([]);
    setError(null);
  }, [open]);

  // Fetch providers when modal opens
  useEffect(() => {
    if (!open) return;
    if (!isIntegrationsAuthReady) return;

    const loadProviders = async () => {
      try {
        setError(null);
        setStep('loadingProviders');

        const response = await getProviders();
        // Support both wrapped and direct array responses (matches integrations page behavior)
        const data = Array.isArray(response) ? response : (response?.data ?? []);
        const providersList = Array.isArray(data) ? (data as IntegrationProvider[]) : [];

        setProviders(providersList);

        const connected = providersList.filter((p) => p.isConnected);
        const eligible = FILTER_CRM_ONLY
          ? connected.filter((p) =>
            (p.categories ?? []).some((c) => c.toLowerCase() === 'crm')
          )
          : connected;

        setStep(eligible.length === 0 ? 'noConnected' : 'selectProvider');
      } catch (err) {
        const message = err instanceof Error ? err.message : 'Failed to load providers';
        setError(message);
        setProviders([]);
        setStep('noConnected');
      }
    };

    loadProviders();
  }, [open, isIntegrationsAuthReady, getProviders]);

  const handleGoToIntegrations = useCallback(() => {
    onOpenChange(false);
    router.push('/settings/integrations?category=crm');
  }, [onOpenChange, router]);

  const handleSelectProvider = useCallback(
    async (provider: IntegrationProvider) => {
      // Ensure auth is ready for actions API
      if (!isTablesAuthReady) {
        return;
      }

      try {
        setError(null);
        setSelectedProvider(provider);
        setActions([]);
        setStep('loadingActions');

        const response = await getActions({
          outputsMultipleResults: true,
          packageId: provider.id, // provider.id is the packageId per real payload
          limit: 100,
          isActive: true,
          isPublic: true,
        });

        const flat = [...(response.data.all ?? []), ...(response.data.suggested ?? [])];
        const deduped = Array.from(new Map(flat.map((a) => [a.id, a])).values());
        setActions(deduped);
        setStep('selectAction');
      } catch (err) {
        const message = err instanceof Error ? err.message : 'Failed to load actions';
        setError(message);
        setStep('selectAction');
      }
    },
    [getActions, isTablesAuthReady]
  );

  const handleChangeProvider = useCallback(() => {
    setSelectedProvider(null);
    setActions([]);
    setError(null);
    setStep(eligibleProviders.length === 0 ? 'noConnected' : 'selectProvider');
  }, [eligibleProviders.length]);

  const handleSelectAction = useCallback(
    async (action: Action) => {
      if (!selectedProvider) return;

      const workspaceId = getWorkspaceFromStorage();
      if (!workspaceId || !isCreateWorkbookAuthReady) return;

      try {
        const workbook = await createWorkbook({
          name: `Import from ${selectedProvider.displayName} ${getRandomAlphaSuffix(3, false)}`,
          description: 'Created from CRM import flow',
        });

        // The create response may not include tables — fetch with includeTables as fallback
        let tableId = workbook.tables?.[0]?.id;
        if (!tableId) {
          const full = await getWorkbook(workbook.id, { includeTables: true });
          tableId = full.tables?.[0]?.id;
        }

        // If the backend didn't create a default table, create one explicitly
        if (!tableId) {
          const res = await createTable({ workspaceId, workbookId: workbook.id, name: 'Table 1' });
          tableId = res.data.id;
        }

        // Close the modal before navigation
        onOpenChange(false);

        // Deep-link into DataSourceModal (one-shot; params will be stripped on table page)
        router.push(
          `/workbooks/${workbook.id}/${tableId}?openDataSource=1&dataSourceActionId=${action.id}&dataSourcePackageId=${selectedProvider.id}`
        );
      } catch (err) {
        const message = err instanceof Error ? err.message : 'Failed to create workbook';
        setError(message);
      }
    },
    [createWorkbook, createTable, getWorkbook, isCreateWorkbookAuthReady, onOpenChange, router, selectedProvider]
  );

  const renderProvidersSkeleton = () => (
    <div className="w-full space-y-3">
      {[...new Array(3)].map((_, i) => (
        <div
          key={`provider-skel-${i}`}
          className="flex items-center gap-3 rounded-lg border border-border p-3"
        >
          <Skeleton className="h-9 w-9 rounded-lg" />
          <div className="flex flex-1 flex-col gap-2">
            <Skeleton className="h-4 w-40" />
            <Skeleton className="h-3 w-56" />
          </div>
        </div>
      ))}
    </div>
  );

  const renderActionsSkeleton = () => (
    <div className="w-full space-y-2">
      {[...new Array(6)].map((_, i) => (
        <div
          key={`action-skel-${i}`}
          className="flex items-center justify-between gap-3 rounded-lg border border-border p-3"
        >
          <div className="flex flex-1 flex-col gap-2">
            <Skeleton className="h-4 w-48" />
            <Skeleton className="h-3 w-64" />
          </div>
          <Skeleton className="h-4 w-10" />
        </div>
      ))}
    </div>
  );

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md max-h-[min(90dvh,var(--dialog-available-height))]! overflow-y-auto">
        <div className="flex flex-col gap-4 py-6">
          <div className="flex items-start justify-between gap-3">
            <div className="flex flex-col gap-1">
              <h3 className="font-semibold text-foreground text-lg">Import from CRM</h3>
              <p className="text-muted-foreground text-sm">
                {step === 'selectAction'
                  ? 'Pick an action to import data.'
                  : 'Select a connected CRM integration to continue.'}
              </p>
            </div>
            {/* <Button variant="outline" onClick={() => onOpenChange(false)}>
              Close
            </Button> */}
          </div>

          {error ? (
            <div className="rounded-lg border border-destructive/24 bg-destructive/10 px-3 py-2 text-destructive text-sm">
              {error}
            </div>
          ) : null}

          {step === 'loadingProviders' ? (
            renderProvidersSkeleton()
          ) : step === 'noConnected' ? (
            <div className="flex flex-col gap-3">
              <div className="rounded-lg border border-border bg-card p-4">
                <p className="font-medium text-foreground text-sm">No providers connected</p>
                <p className="mt-1 text-muted-foreground text-sm">
                  Connect a CRM in Integrations to import contacts automatically.
                </p>
              </div>
              <div className="flex gap-2">
                <Button variant="outline" onClick={() => onOpenChange(false)} className="flex-1">
                  Cancel
                </Button>
                <Button variant="default" onClick={handleGoToIntegrations} className="flex-1">
                  Go to Integrations
                </Button>
              </div>
            </div>
          ) : step === 'selectProvider' ? (
            <div className="flex flex-col gap-3">
              <div className="space-y-2">
                {eligibleProviders.map((p) => (
                  <button
                    key={p.id}
                    type="button"
                    onClick={() => handleSelectProvider(p)}
                    className="flex w-full items-center gap-3 rounded-lg border border-border bg-card p-3 text-left transition-colors hover:bg-muted"
                  >
                    <div className="flex h-9 w-9 items-center justify-center overflow-hidden rounded-lg bg-muted">
                      <AssetIcon
                        src={p.iconUrl}
                        alt={p.displayName}
                        width={36}
                        height={36}
                        className="h-9 w-9 object-cover"
                        fallback={
                          <span className="font-semibold text-muted-foreground text-xs">
                            {p.displayName.slice(0, 2).toUpperCase()}
                          </span>
                        }
                      />
                    </div>
                    <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                      <div className="flex items-center gap-2">
                        <span className="truncate font-medium text-foreground text-sm">{p.displayName}</span>
                        <Badge variant="success-subtle" className="rounded-md px-2 py-0.5 text-xs">
                          Connected
                        </Badge>
                      </div>
                      <span className="line-clamp-1 text-muted-foreground text-xs">{p.description}</span>
                    </div>
                  </button>
                ))}
              </div>
              <Button variant="outline" onClick={handleGoToIntegrations}>
                Manage CRM
              </Button>
            </div>
          ) : step === 'loadingActions' ? (
            renderActionsSkeleton()
          ) : (
            <div className="flex flex-col gap-3">
              <div className="flex items-center justify-between gap-2 rounded-lg border border-border bg-card p-3">
                <div className="flex min-w-0 items-center gap-2">
                  <div className="flex h-7 w-7 items-center justify-center overflow-hidden rounded-md bg-muted">
                    <AssetIcon
                      src={selectedProvider?.iconUrl}
                      alt={selectedProvider?.displayName ?? ''}
                      width={28}
                      height={28}
                      className="h-7 w-7 object-cover"
                    />
                  </div>
                  <span className="truncate font-medium text-foreground text-sm">
                    {selectedProvider?.displayName ?? 'Provider'}
                  </span>
                </div>
                <Button variant="outline" onClick={handleChangeProvider}>
                  Change
                </Button>
              </div>

              <div className="space-y-2">
                {actions.length === 0 ? (
                  <div className="rounded-lg border border-border bg-card p-4">
                    <p className="font-medium text-foreground text-sm">No actions found</p>
                    <p className="mt-1 text-muted-foreground text-sm">
                      This provider doesn’t have any matching actions yet.
                    </p>
                  </div>
                ) : (
                  actions.map((action) => (
                    <button
                      key={action.id}
                      type="button"
                      onClick={() => handleSelectAction(action)}
                      className="flex w-full items-start justify-between gap-3 rounded-lg border border-border bg-card p-3 text-left transition-colors hover:bg-muted"
                    >
                      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                        <span className="truncate font-medium text-foreground text-sm">
                          {action.displayName || action.actionName || action.actionKey}
                        </span>
                        {action.description ? (
                          <span className="line-clamp-2 text-muted-foreground text-xs">{action.description}</span>
                        ) : null}
                      </div>
                      <span className="shrink-0 text-primary text-xs">Open</span>
                    </button>
                  ))
                )}
              </div>
            </div>
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
};

// Skeleton loader for Setup Progress card
const SetupProgressSkeleton = () => (
  <Card className="flex flex-col gap-4 rounded-xl border border-border bg-card p-4 shadow-[0_1.5px_4px_-1px_rgba(16,25,40,0.07)]">
    <div>
      <Skeleton className="mb-2 h-5 w-32" />
      <Skeleton className="h-4 w-48" />
    </div>
    <div className="flex flex-col gap-2.5">
      {[...new Array(6)].map((_, i) => (
        <div key={`skeleton-progress-${i}`} className="flex items-center justify-between">
          <div className="flex items-center gap-2">
            <Skeleton className="h-6 w-6 rounded-full" />
            <Skeleton className="h-4 w-40" />
          </div>
          <Skeleton className="h-5 w-12 rounded-lg" />
        </div>
      ))}
    </div>
  </Card>
);

// Compute days left until a given ISO date (inclusive of end date day)
function getDaysLeftUntil(endIso: string | undefined): number {
  if (!endIso) return 0;
  const end = new Date(endIso);
  const now = new Date();
  now.setHours(0, 0, 0, 0);
  end.setHours(0, 0, 0, 0);
  const diffMs = end.getTime() - now.getTime();
  return Math.max(0, Math.ceil(diffMs / (1000 * 60 * 60 * 24)));
}

// Random alphabetic suffix for generated table names (e.g. "ABC" or "xyz")
function getRandomAlphaSuffix(length = 3, uppercase = true): string {
  const base = uppercase ? 65 : 97;
  return Array.from({ length }, () =>
    String.fromCharCode(base + Math.floor(Math.random() * 26))
  ).join('');
}

// Main Onboarding Dashboard Component
const OnboardingDashboard = () => {
  const router = useRouter();
  const { user, isLoaded: isUserLoaded } = useUser();
  const { apiClient, isAuthReady } = useApiClient();
  const { subscription } = useBillingSubscription();
  const { uploadImportFile, createImport } = useWorkspaceTablesApi();
  const { createWorkbook, isAuthReady: isWorkbookAuthReady } = useWorkbooksApi();
  const isOnboarded = useSelector(selectIsOnboarded);
  const activeWorkspace = useSelector(selectActiveWorkspace);
  const isInvited = activeWorkspace?.role !== 'OWNER';
  // Session-only guard so the modal doesn't flash again right after `onDone`,
  // before the backend `isOnboarded` flag has refreshed. Must NOT be seeded
  // from `userOnboardingData` (a global, unscoped localStorage key) — that
  // key survives Clerk-side account deletion and falsely suppressed
  // onboarding for a brand-new account signing in from the same browser.
  const [modalDismissed, setModalDismissed] = useState(false);
  // Defense in depth: once onboarding is confirmed complete server-side, drop
  // the scratch answers key so it can't be misread as a dismissal signal by
  // a different account signing in later in the same browser.
  useEffect(() => {
    if (!isOnboarded) return;
    try {
      localStorage.removeItem('userOnboardingData');
    } catch {
      // localStorage can fail in private mode
    }
  }, [isOnboarded]);
  const [csvImportOpen, setCSVImportOpen] = useState(false);
  const [crmImportOpen, setCRMImportOpen] = useState(false);
  const [isLoadingMilestoneProgress, setIsLoadingMilestoneProgress] = useState(true);
  const [milestones, setMilestones] = useState<Milestone[]>([]);
  const [recentWorkbooksKey, setRecentWorkbooksKey] = useState(0);
  // Holds the workbookId resolved during CSV import so onRedirect can navigate directly
  const csvImportWorkbookIdRef = useRef<string | null>(null);

  const workspaceId = getWorkspaceFromStorage() ?? '';

  const isTrialing = subscription?.status === 'trialing';
  const trialDaysLeft = isTrialing ? getDaysLeftUntil(subscription?.period?.end) : 0;

  const greetingName = (() => {
    if (!isUserLoaded) return 'there';
    const emailLocal = user?.primaryEmailAddress?.emailAddress?.split('@')[0];
    return user?.firstName || user?.fullName || emailLocal || 'there';
  })();

  const handleDashboardImportComplete = useCallback(
    async (importRequest: Omit<ImportCreateRequest, 'workspaceId'>) => {
      csvImportWorkbookIdRef.current = null;

      // Create a workbook first so we can navigate directly to it after import
      if (isWorkbookAuthReady) {
        const workbook = await createWorkbook({
          name: `CSV Import ${getRandomAlphaSuffix(3, true)}`,
          description: 'Created from CSV import flow',
        });
        const firstTableId = workbook.tables?.[0]?.id;
        if (firstTableId) {
          csvImportWorkbookIdRef.current = workbook.id;
          const response = (await createImport({
            ...importRequest,
            targetTableId: firstTableId,
          })) as ImportCreateResponse | undefined;
          return response;
        }
      }

      // Fallback: create a standalone table if workbook creation is unavailable
      const response = (await createImport({
        ...importRequest,
        tableName: `CSV Import ${getRandomAlphaSuffix(3, true)}`,
      })) as ImportCreateResponse | undefined;
      return response;
    },
    [createImport, createWorkbook, isWorkbookAuthReady]
  );

  // Dashboard template recommendations are temporarily disabled.
  // const handleActionSelect = useCallback(
  //   (template: Template | null, templateId: string) => {
  //     router.push(`/globalTemplates/preview/${templateId}`);
  //   },
  //   [router]
  // );

  // Fetch milestone progress
  useEffect(() => {
    const fetchMilestoneProgress = async () => {
      if (!isAuthReady) {
        return;
      }

      try {
        setIsLoadingMilestoneProgress(true);
        const response = await apiClient.get<{ data: { milestones: Milestone[] }; message: string }>('/workspaces/milestone-progress');
        // biome-ignore lint/suspicious/noConsole: Logging API response for debugging

        if (response.data?.data?.milestones) {
          setMilestones(response.data.data.milestones);
        }
      } catch (error) {
        // biome-ignore lint/suspicious/noConsole: Error logging is intentional for debugging
        console.error('Failed to fetch milestone progress:', error);
      } finally {
        setIsLoadingMilestoneProgress(false);
      }
    };

    fetchMilestoneProgress();
  }, [apiClient, isAuthReady]);

  return (
    <div className="flex max-h-screen min-h-0 flex-col gap-4 overflow-auto p-3 sm:px-8">

      {/* Main Content Area - stacks on mobile/tablet, side-by-side on lg+ */}
      <div className="flex min-h-0 flex-1 flex-col gap-4 lg:flex-row">
        {/* Left Content */}
        <div className="flex min-h-0 min-w-0 flex-1 flex-col gap-4">
          {/* Welcome Header */}
          <div className="flex min-w-0 flex-col gap-0.5">
            <h1 className="font-semibold text-foreground text-lg leading-[100%] sm:text-xl">
              Hi {greetingName} 👋
            </h1>
            <p className="font-light text-muted-foreground text-sm leading-[145%] sm:text-base">
              Build, enrich, and move data exactly where your GTM needs it.
            </p>
          </div>

          {/* Quick Actions Section */}
          <QuickActions
            onOpenCSVImport={() => setCSVImportOpen(true)}
            onOpenCRMImport={() => setCRMImportOpen(true)}
          />

          {/* Dashboard template recommendations are temporarily disabled. */}
          {/* <Separator className="bg-border" /> */}
          {/* <FindActions onActionSelect={handleActionSelect} /> */}
          {/* <Separator className="bg-border" /> */}

          {/* Recent Workbooks - key forces refetch after CSV import */}
          <DashboardRecentTables key={recentWorkbooksKey} />
        </div>

        {/* Right Sidebar - full width when stacked, fixed width on lg+ */}
        <div className="w-full shrink-0 lg:w-[370px]">
          {/* Setup Progress */}
          {isLoadingMilestoneProgress ? (
            <SetupProgressSkeleton />
          ) : (
            <Card className="flex flex-col gap-4 rounded-xl border border-border bg-card p-4 shadow-[0_1.5px_4px_-1px_rgba(16,25,40,0.07)]">
              <div>
                <h3 className="font-semibold text-foreground text-base leading-[100%]">
                  Milestones
                </h3>
                <p className="line-clamp-1 font-light text-muted-foreground text-sm leading-[145%]">
                  Complete these steps to unlock credits
                </p>
              </div>
              <div className="flex flex-col gap-2.5">
                {milestones.length > 0 ? (
                  [...milestones]
                    .sort((a, b) => (a.completed === b.completed ? 0 : a.completed ? -1 : 1))
                    .map((milestone, index) => (
                      <ProgressItem
                        key={milestone.name}
                        label={milestone.display_name}
                        description={milestone.description}
                        completed={milestone.completed}
                        number={milestone.completed ? undefined : String(index + 1)}
                        credits={`+${milestone.credits}`}
                      />
                    ))
                ) : (
                  <div className="flex items-center justify-center py-4">
                    <p className="font-light text-muted-foreground text-sm">
                      No milestones available
                    </p>
                  </div>
                )}
              </div>
            </Card>
          )}

          {/* Need Help Card */}
          <Card className="mt-4 flex flex-col gap-4 rounded-xl border border-border bg-card p-4 shadow-[0_1.5px_4px_-1px_rgba(16,25,40,0.07)]">
            <div>
              <h3 className="font-semibold text-foreground text-base leading-[100%]">
                Need Help?
              </h3>
              <p className="mt-2 font-light text-muted-foreground text-sm leading-[120%]">
                We’ll help you set up TexAu, migrate data, or fine-tune your workflows.
              </p>
            </div>
            <div className="flex items-end gap-2">
              {/* Watch Guide Button - Commented out per requirements
              <Button variant="outline" className="flex-1">
                <Play className="h-4 w-4" />
                Watch Guide
              </Button>
              */}
              <Button variant="outline" className="flex-1" onClick={() => window.open('https://calendly.com/texau-v3/meet-with-product-expert', '_blank')}>
                <Calendar className="h-4 w-4" />
                Talk to our expert
              </Button>
            </div>
          </Card>
        </div>
      </div>

      {/* CSV Import Flow - creates a workbook+table first, then imports into it; countdown in modal */}
      <CSVImportFlow
        open={csvImportOpen}
        onOpenChange={setCSVImportOpen}
        onFileUpload={uploadImportFile}
        onImportComplete={handleDashboardImportComplete}
        existingColumns={[]}
        workspaceId={workspaceId}
        showTimeout={true}
        timeoutTime={3}
        onRedirect={(tableId) => {
          const workbookId = csvImportWorkbookIdRef.current;
          csvImportWorkbookIdRef.current = null;
          router.push(
            workbookId
              ? `/workbooks/${workbookId}/${tableId}`
              : `/workbooks/open/${tableId}`
          );
          setRecentWorkbooksKey((k) => k + 1);
        }}
      />

      {/* CRM Import Modal */}
      <CRMImportModal open={crmImportOpen} onOpenChange={setCRMImportOpen} />

      {/* About You modal — shown once for non-onboarded users */}
      {!isOnboarded && !modalDismissed && (
        <AboutYouModal onDone={() => setModalDismissed(true)} isInvited={isInvited} />
      )}
    </div>
  );
};

export { OnboardingDashboard };
export default OnboardingDashboard;

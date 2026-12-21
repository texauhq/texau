'use client';

import { useApiClient } from '@/hooks/useApiClient';
import { useCallback, useMemo } from 'react';

export interface BundleDiagnostic {
  path: string;
  code: string;
  message: string;
  severity: 'error' | 'warning' | string;
}

export interface BundleMetadata {
  name?: string;
  description?: string;
  author?: string;
  source?: string;
  tags?: string[];
}

export interface BundlePackageSpec {
  packageKey: string;
  displayName: string;
  description?: string;
  isTexauProvided?: boolean;
  iconUrl?: string;
  categories?: string[];
  allowedHosts?: string[];
  authConfig?: Record<string, unknown>;
  testConfig?: Record<string, unknown>;
  isActive?: boolean;
  isSystemPackage?: boolean;
}

export interface BundleActionSpec {
  actionKey: string;
  actionName?: string;
  displayName: string;
  description?: string;
  ragDescription?: string;
  packageKey: string;
  type: string;
  version?: number;
  iconUrl?: string;
  documentationUrl?: string;
  categories?: string[];
  dataSemanticType?: string[];
  inputParameterSchema?: Record<string, unknown>[];
  outputParameterSchema?: Record<string, unknown>[];
  pricingConfig?: Record<string, unknown>;
  actionLabels?: Record<string, unknown>;
  actionConfig?: Record<string, unknown>;
  outputsMultipleResults?: boolean;
  isAsync?: boolean;
  pollingConfig?: Record<string, unknown>;
  isPublic?: boolean;
  isActive?: boolean;
  maxLatencyMs?: number;
}

export interface BundleWaterfallSpec {
  templateKey: string;
  templateName: string;
  description?: string;
  category?: string;
  tags?: string[];
  useCase?: string;
  version?: number;
  stopOnFirstSuccess?: boolean;
  maxProvidersToTry?: number;
  aggregatedInputMapping?: Record<string, unknown>;
  aggregatedOutputMapping?: Record<string, unknown>;
  actionOutputFields?: Record<string, unknown>;
  validationConfig?: Record<string, unknown>;
  actionSequence: string[];
  additionalSettings?: Record<string, unknown>;
  runSettings?: Record<string, unknown>;
  conditionConfig?: Record<string, unknown>;
  isPremium?: boolean;
  creditCostEstimate?: number;
  isPublic?: boolean;
  isActive?: boolean;
  isFeatured?: boolean;
  isSystemTemplate?: boolean;
}

export interface IntegrationBundle {
  format: string;
  version: number;
  exportedAt?: string;
  metadata?: BundleMetadata;
  packages?: BundlePackageSpec[];
  actions?: BundleActionSpec[];
  waterfalls?: BundleWaterfallSpec[];
}

export interface BundleExportParams {
  packageKey?: string;
  actionKey?: string;
  waterfallKey?: string;
}

export interface BundleImportOptions {
  dryRun?: boolean;
  overwrite?: boolean;
  allowSystemOverwrite?: boolean;
}

export type BundleImportAction = 'create' | 'update' | 'skip' | 'invalid';

export interface BundleImportItem {
  kind: string;
  key: string;
  action: BundleImportAction;
  id?: string;
  errors?: BundleDiagnostic[];
  warnings?: BundleDiagnostic[];
}

export interface BundleImportResult {
  valid: boolean;
  dryRun: boolean;
  outboundHosts?: string[] | null;
  errors?: BundleDiagnostic[] | null;
  warnings?: BundleDiagnostic[] | null;
  items?: BundleImportItem[] | null;
}

export interface AdminWaterfallTemplateSummary {
  id: string;
  templateKey: string;
  templateName: string;
  description?: string;
  category?: string;
  isSystemTemplate?: boolean;
  actionSequence?: string[];
}

export interface AdminPackageSummary {
  id: string;
  packageKey: string;
  displayName: string;
  description?: string;
  iconUrl?: string;
  categories?: string[];
  isActive?: boolean;
  isSystemPackage?: boolean;
  authConfig?: Record<string, unknown>;
  testConfig?: Record<string, unknown>;
}

export interface AdminActionSummary {
  id: string;
  actionKey: string;
  displayName: string;
  description?: string;
  packageId?: string;
  packageKey?: string;
  iconUrl?: string;
  type?: string;
  isActive?: boolean;
  actionConfig?: Record<string, unknown>;
  inputParameterSchema?: Record<string, unknown>[];
  outputParameterSchema?: Record<string, unknown>[];
}

export interface PaginatedAdminList<T> {
  data: T[];
  pagination?: {
    total: number;
    page: number;
    limit: number;
    totalPages: number;
  };
}

export interface AdminMutationResponse<T = unknown> {
  success: boolean;
  data?: T;
  errors?: string[];
  warnings?: string[];
  message?: string;
}

export interface CreatePackageInput {
  packageKey: string;
  displayName: string;
  description?: string;
  isTexauProvided?: boolean;
  iconUrl?: string;
  categories?: string[];
  testConfig: Record<string, unknown>;
  authConfig: Record<string, unknown>;
  isActive?: boolean;
  isSystemPackage?: boolean;
}

export interface UpdatePackageInput {
  displayName?: string;
  description?: string;
  isTexauProvided?: boolean;
  iconUrl?: string;
  categories?: string[];
  testConfig?: Record<string, unknown>;
  authConfig?: Record<string, unknown>;
  isActive?: boolean;
  isSystemPackage?: boolean;
}

export interface GenerateActionInput {
  curlCommand: string;
  apiResponse: string;
  packageId: string;
  overrides?: {
    actionKey?: string;
    displayName?: string;
    description?: string;
    categories?: string[];
  };
}

export interface EditActionJsonInput {
  currentJson: Record<string, unknown>;
  instruction: string;
}

export interface ValidateActionInput {
  actionData: Record<string, unknown>;
}

export interface ExecuteCurlInput {
  curlCommand: string;
  packageId: string;
}

export interface TestActionInput {
  actionData: Record<string, unknown>;
  testInputs: Record<string, string>;
  packageId: string;
}

export interface SaveActionInput {
  actionData: Record<string, unknown>;
}

export interface UpdateActionInput {
  actionData: Record<string, unknown>;
}

export interface CreateWaterfallTemplateInput {
  templateKey: string;
  templateName: string;
  description?: string;
  category?: string;
  tags?: string[];
  useCase?: string;
  version?: number;
  stopOnFirstSuccess?: boolean;
  maxProvidersToTry?: number;
  aggregatedInputMapping?: Record<string, unknown>;
  aggregatedOutputMapping?: Record<string, unknown>;
  actionOutputFields?: Record<string, unknown>;
  validationConfig?: Record<string, unknown>;
  actionSequence: string[];
  additionalSettings?: Record<string, unknown>;
  runSettings?: Record<string, unknown>;
  conditionConfig?: Record<string, unknown>;
  isPremium?: boolean;
  creditCostEstimate?: number;
  isPublic?: boolean;
  isActive?: boolean;
  isFeatured?: boolean;
  isSystemTemplate?: boolean;
}

export type UpdateWaterfallTemplateInput = Partial<Omit<CreateWaterfallTemplateInput, 'templateKey'>>;

export interface PublicConfigCapabilities {
  capabilities?: {
    actionBuilderAI?: boolean;
  };
}

function buildQuery(params: Record<string, string | number | boolean | undefined>): string {
  const sp = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== '') {
      sp.set(key, String(value));
    }
  }
  const qs = sp.toString();
  return qs ? `?${qs}` : '';
}

export function useBundleAdminApi() {
  const { apiClient, isAuthReady } = useApiClient();

  const getConfig = useCallback(async (): Promise<PublicConfigCapabilities> => {
    const res = await apiClient.get<PublicConfigCapabilities>('/config', {
      skipToast: true,
    });
    return res.data;
  }, [apiClient]);

  const exportBundle = useCallback(
    async (params: BundleExportParams): Promise<IntegrationBundle> => {
      const qs = buildQuery({
        packageKey: params.packageKey,
        actionKey: params.actionKey,
        waterfallKey: params.waterfallKey,
      });
      const res = await apiClient.get<IntegrationBundle>(`/admin/bundles/export${qs}`);
      return res.data;
    },
    [apiClient]
  );

  const importBundle = useCallback(
    async (
      bundle: IntegrationBundle,
      options: BundleImportOptions = {}
    ): Promise<BundleImportResult> => {
      const qs = buildQuery({
        dryRun: options.dryRun ?? true,
        overwrite: options.overwrite ?? false,
        allowSystemOverwrite: options.allowSystemOverwrite ?? false,
      });
      try {
        const res = await apiClient.post<BundleImportResult>(
          `/admin/bundles/import${qs}`,
          bundle,
          { skipToast: true }
        );
        return res.data;
      } catch (err: unknown) {
        if (
          err &&
          typeof err === 'object' &&
          'status' in err &&
          (err as { status: unknown }).status === 422 &&
          'data' in err &&
          (err as { data: unknown }).data &&
          typeof (err as { data: unknown }).data === 'object' &&
          'valid' in ((err as { data: Record<string, unknown> }).data)
        ) {
          return (err as { data: BundleImportResult }).data;
        }
        throw err;
      }
    },
    [apiClient]
  );

  const listPackages = useCallback(
    async (params?: { search?: string; page?: number; limit?: number }) => {
      const qs = buildQuery({
        search: params?.search,
        page: params?.page ?? 1,
        limit: params?.limit ?? 100,
      });
      const res = await apiClient.get<PaginatedAdminList<AdminPackageSummary>>(
        `/admin/packages${qs}`
      );
      return res.data;
    },
    [apiClient]
  );

  const getPackageForAdmin = useCallback(
    async (id: string) => {
      const res = await apiClient.get<AdminMutationResponse<AdminPackageSummary>>(
        `/admin/packages/${encodeURIComponent(id)}`
      );
      return res.data;
    },
    [apiClient]
  );

  const createPackage = useCallback(
    async (input: CreatePackageInput) => {
      const res = await apiClient.post<AdminMutationResponse<AdminPackageSummary>>(
        '/admin/packages',
        input
      );
      return res.data;
    },
    [apiClient]
  );

  const updatePackage = useCallback(
    async (id: string, input: UpdatePackageInput) => {
      const res = await apiClient.patch<AdminMutationResponse<AdminPackageSummary>>(
        `/admin/packages/${encodeURIComponent(id)}`,
        input
      );
      return res.data;
    },
    [apiClient]
  );

  const listActions = useCallback(
    async (params?: { search?: string; page?: number; limit?: number }) => {
      const qs = buildQuery({
        search: params?.search,
        page: params?.page ?? 1,
        limit: params?.limit ?? 100,
      });
      const res = await apiClient.get<PaginatedAdminList<AdminActionSummary>>(
        `/admin/actions${qs}`
      );
      return res.data;
    },
    [apiClient]
  );

  const getActionForAdmin = useCallback(
    async (id: string) => {
      const res = await apiClient.get<AdminMutationResponse<AdminActionSummary>>(
        `/admin/actions/${encodeURIComponent(id)}`
      );
      return res.data;
    },
    [apiClient]
  );

  const updateAction = useCallback(
    async (id: string, input: UpdateActionInput) => {
      const res = await apiClient.patch<AdminMutationResponse<AdminActionSummary>>(
        `/admin/actions/${encodeURIComponent(id)}`,
        input
      );
      return res.data;
    },
    [apiClient]
  );

  const generateAction = useCallback(
    async (input: GenerateActionInput) => {
      const res = await apiClient.post<AdminMutationResponse<Record<string, unknown>>>(
        '/admin/action-generator/generate',
        input
      );
      return res.data;
    },
    [apiClient]
  );

  const editActionJson = useCallback(
    async (input: EditActionJsonInput) => {
      const res = await apiClient.post<AdminMutationResponse<Record<string, unknown>>>(
        '/admin/action-generator/edit',
        input
      );
      return res.data;
    },
    [apiClient]
  );

  const validateAction = useCallback(
    async (input: ValidateActionInput) => {
      const res = await apiClient.post<AdminMutationResponse<Record<string, unknown>>>(
        '/admin/action-generator/validate',
        input
      );
      return res.data;
    },
    [apiClient]
  );

  const executeCurl = useCallback(
    async (input: ExecuteCurlInput, workspaceId?: string) => {
      const headers = workspaceId ? { 'X-Workspace-Id': workspaceId } : undefined;
      const res = await apiClient.post<AdminMutationResponse<Record<string, unknown>>>(
        '/admin/action-generator/execute-curl',
        input,
        { headers }
      );
      return res.data;
    },
    [apiClient]
  );

  const testAction = useCallback(
    async (input: TestActionInput, workspaceId?: string) => {
      const headers = workspaceId ? { 'X-Workspace-Id': workspaceId } : undefined;
      const res = await apiClient.post<AdminMutationResponse<Record<string, unknown>>>(
        '/admin/action-generator/test',
        input,
        { headers }
      );
      return res.data;
    },
    [apiClient]
  );

  const saveAction = useCallback(
    async (input: SaveActionInput) => {
      const res = await apiClient.post<AdminMutationResponse<AdminActionSummary>>(
        '/admin/action-generator/save',
        input
      );
      return res.data;
    },
    [apiClient]
  );

  const listWaterfallTemplates = useCallback(
    async (params?: { search?: string; page?: number; limit?: number }) => {
      const qs = buildQuery({
        search: params?.search,
        page: params?.page ?? 1,
        limit: params?.limit ?? 100,
      });
      const res = await apiClient.get<
        PaginatedAdminList<AdminWaterfallTemplateSummary>
      >(`/waterfall-templates${qs}`, { skipToast: true });
      return res.data;
    },
    [apiClient]
  );

  const createWaterfallTemplate = useCallback(
    async (input: CreateWaterfallTemplateInput) => {
      const res = await apiClient.post<AdminMutationResponse<Record<string, unknown>>>(
        '/admin/waterfall-templates',
        input
      );
      return res.data;
    },
    [apiClient]
  );

  const updateWaterfallTemplate = useCallback(
    async (id: string, input: UpdateWaterfallTemplateInput) => {
      const res = await apiClient.patch<AdminMutationResponse<Record<string, unknown>>>(
        `/admin/waterfall-templates/${encodeURIComponent(id)}`,
        input
      );
      return res.data;
    },
    [apiClient]
  );

  return useMemo(
    () => ({
      isAuthReady,
      getConfig,
      exportBundle,
      importBundle,
      listPackages,
      getPackageForAdmin,
      createPackage,
      updatePackage,
      listActions,
      getActionForAdmin,
      updateAction,
      generateAction,
      editActionJson,
      validateAction,
      executeCurl,
      testAction,
      saveAction,
      listWaterfallTemplates,
      createWaterfallTemplate,
      updateWaterfallTemplate,
    }),
    [
      isAuthReady,
      getConfig,
      exportBundle,
      importBundle,
      listPackages,
      getPackageForAdmin,
      createPackage,
      updatePackage,
      listActions,
      getActionForAdmin,
      updateAction,
      generateAction,
      editActionJson,
      validateAction,
      executeCurl,
      testAction,
      saveAction,
      listWaterfallTemplates,
      createWaterfallTemplate,
      updateWaterfallTemplate,
    ]
  );
}

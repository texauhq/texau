export interface UsageResponse {
  [key: string]: {
    used: number;
    total: number;
    percentage: number;
  };
}

export interface Execution {
  executionId: string;
  status: string;
  startedAt: string;
  completedAt: string;
  rowsProcessed: number;
  creditsUsed: number;
}

export interface Table {
  tableId: string;
  tableName: string;
  lastExecution: Execution;
  integrations: string[];
}

export interface TablesResponse {
  tables: Table[];
}

export interface Integration {
  id: string;
  name: string;
  logo: string;
  usageCount: number;
  percentage: number;
  lastUsed: string;
}

export interface TopPlatformRequest {
  limit: number;
  period: string;
}

export interface TopPlatformsResponse {
  success: boolean;
  integrations: Integration[];
  totalUsage: number;
}

export interface TeamSpotlightRequest {
  limit: number;
  basedOn: "usage" | "goals" | "popular";
}

export interface Workflow {
  id: string;
  name: string;
  description: string;
  thumbnail: string;
  tags: string[];
  analytics: Analytics;
}

export interface Analytics {
  rating: number;
  totalUsers: number;
  avgCredits: number;
  avgTime: number;
}

export interface TeamSpotlightResponse {
  success: boolean;
  workflows: Workflow[];
}

// Workspace Tables API Types
export interface TableColumn {
  id: string;
  tableInstanceId?: string;
  type: string;
  name: string;
  columnName?: string;
  displayName?: string;
  description: string | null;
  columnType?: string;
  dataType?: string;
  accountId?: string | null;
  columnOrder?: number;
  isVisible?: boolean;
  isCrm?: boolean;
  /** The column's action sends row data out of TexAu (CRM push, Slack, export). Set by the table GET. */
  isOutgoing?: boolean;
  isRequired?: boolean;
  isHiddenByDefault?: boolean;
  parentColumnId?: string | null;
  waterfallGroupId?: string | null;
  actionId?: string | null;
  promptId?: string | null;
  processorConfig?: any;
  derivedConfig?: any;
  outConfig?: any;
  datasourceConfig?: any;
  responseDataConfig?: any;
  accountSelectionConfig?: any;
  validationRules?: any;
  graphMetadata?: any;
  dependencies?: any[];
  parentColumn?: any;
  waterfallGroup?: any;
  action?: any;
  createdAt: string;
  updatedAt: string;
  dataSemanticType?: string;
  /** Options for select/dropdown column types */
  options?: string[];
  /** Webhook configuration ID for webhook columns */
  webhookConfigId?: string | null;
  /** Icon URL for processor columns (e.g., provider logos) */
  iconUrl?: string | null;
  /** Credit cost per row for processor columns */
  credits?: number;
}

export interface WorkspaceTable {
  id: string;
  workspaceId: string;
  name: string;
  description: string;
  tableSettings: Record<string, any>;
  rowCount: number;
  creditCostEstimate: number;
  createdAt: string;
  updatedAt: string;
  deletedAt: string | null;
  columns: TableColumn[];
  views?: TableView[];
}

// ===================== TABLE VIEWS API TYPES =====================

export interface AdvancedFilterCondition {
  columnId: string;
  operator:
    | "is"
    | "is_not"
    | "contains"
    | "not_contains"
    | "starts_with"
    | "ends_with"
    | "is_empty"
    | "is_not_empty"
    | "is_any_of"
    | "is_none_of"
    | "greater_than"
    | "less_than"
    | "greater_or_equal"
    | "less_or_equal"
    | "between"
    | "when"
    | "before"
    | "after"
    | "failed";
  value?: unknown;
  values?: unknown[];
}

export interface AdvancedFilter {
  operator: "and" | "or";
  conditions: AdvancedFilterCondition[];
  groups?: AdvancedFilter[];
}

/** Same object `GET /tables/:tableId/data` accepts as `filter`. */
export type ApiFilter = { advancedFilter: AdvancedFilter };

/**
 * Rows a bulk action applies to. `ids` is an explicit list. `all` is every
 * matching row at the time of the action, minus `excludedRowIds`.
 */
export type RowSelection =
  | { mode: "ids"; rowIds: string[] }
  | {
      mode: "all";
      filter?: ApiFilter;
      search?: string;
      excludedRowIds: string[];
      firstN?: number;
    };

export interface TableView {
  id: string;
  name: string;
  advancedFilter: AdvancedFilter;
  sortBy?: string;
  sortOrder?: "asc" | "desc";
  createdByUserId: string;
  createdAt: string;
  updatedAt: string;
}

export interface SaveTableViewRequest {
  name: string;
  advancedFilter: AdvancedFilter;
  sortBy?: string;
  sortOrder?: "asc" | "desc";
}

export interface TableViewsResponse {
  data: TableView[];
}

export interface TableViewResponse {
  message: string;
  data: TableView;
}

export interface WorkspaceTableResponse {
  message?: string;
  data: WorkspaceTable;
}

// Workspace Tables List API Types (GET /workspaces/:workspaceId/tables)
export interface TableUserInfo {
  id: string;
  firstName: string;
  lastName: string;
  email: string;
}

export interface WorkspaceTableItem {
  id: string;
  /** Workbook this table belongs to (required server-side) */
  workbookId?: string;
  /** Display name of the parent workbook */
  workbookName?: string;
  /** Order within the workbook (smaller = earlier) */
  workbookOrder?: number;
  name: string;
  description: string;
  defaultRowLimit: number;
  maxRowLimit: number;
  isActive: boolean;
  status: "draft" | "running" | "completed" | "error";
  hasScheduler: boolean;
  hasWebhook: boolean;
  creditCostEstimate: number;
  totalCreditConsumed: number | null;
  isFavorite?: boolean;
  columns: TableColumn[];
  createdBy: TableUserInfo;
  updatedBy: TableUserInfo;
  createdAt: string;
  updatedAt: string;
  /**
   * @deprecated Legacy field kept for backward compatibility.
   * This field may be omitted in responses; prefer using explicit configuration
   * from other properties or server-side defaults instead of relying on `settings`.
   */
  settings?: Record<string, any>;
  /**
   * @deprecated Legacy field kept for backward compatibility.
   * Do not rely on `rowCount` always being present; compute row counts from the
   * underlying data source when needed instead.
   */
  rowCount?: number;
  /**
   * Total number of columns in the table
   */
  columnCount?: number;
}

export interface WorkspaceTablesResponse {
  message: string;
  data: WorkspaceTableItem[];
  pagination?: {
    total: number;
    page: number;
    limit: number;
    totalPages: number;
  };
}

// Request params for workspace tables API
export interface WorkspaceTablesParams {
  page?: number;
  limit?: number;
  search?: string;
  workbookId?: string;
  sortBy?: "createdAt" | "updatedAt" | "name";
  sortOrder?: "asc" | "desc";
}

// ===================== WORKBOOK API TYPES =====================

export interface WorkbookUser {
  id: string;
  firstName: string;
  lastName: string;
  email: string;
}

export interface Workbook {
  id: string;
  workspaceId: string;
  name: string;
  description?: string;
  settings: Record<string, any>;
  isActive: boolean;
  isFavorite: boolean;
  tableCount: number;
  tables?: WorkspaceTableItem[];
  createdBy?: WorkbookUser;
  updatedBy?: WorkbookUser;
  createdAt: string;
  updatedAt: string;
}

export interface WorkbookListResponse {
  data: Workbook[];
  pagination: {
    limit: number;
    page: number;
    total: number;
    totalPages?: number;
  };
}

// export interface CrossTableRef {
//   tableInstanceId: string;
//   columnId: string;
// }
export type InputMappingValue = string
// export type InputMappingValue = string | CrossTableRef;

// Actual row data structure (a single row in the table)
export interface TableRowData {
  id: string;
  /** The row's current version, returned by GET /tables/:tableId/data. Absent on older backends. */
  rowVersion?: number;
  [key: string]: any; // Dynamic columns based on API
}

export interface TableRowsResponse {
  data: TableRowData[];
  pagination: {
    total: number;
    page: number;
    limit: number;
    totalPages: number;
  };
}

// Response type for updateCellValue API
export interface UpdateCellResponse {
  message: string;
  /** The updated row. `data.rowVersion` is the version this write produced (absent on older backends). */
  data: TableRowData;
}

export interface BulkCellEdit {
  rowId: string;
  columnId: string;
  value: unknown;
}

export interface BulkUpdateCellsRequest {
  clientRequestId: string;
  source: "paste" | "fill" | "clear" | "manual";
  atomic?: boolean;
  edits: BulkCellEdit[];
}

export interface BulkUpdateCellError {
  rowId: string;
  columnId: string;
  code: string;
  message: string;
}

export interface BulkUpdateCellsResponse {
  message: string;
  requestId?: string;
  tableId?: string;
  atomic?: boolean;
  summary?: {
    received?: number;
    deduplicated?: number;
    applied?: number;
    failed?: number;
  };
  updatedRows?: TableRowData[];
  /** Row version per row id after this request. Absent on older backends. */
  rowVersions?: Record<string, number>;
  errors?: BulkUpdateCellError[];
}

// Run Conditions Types
export interface RunConditionItem {
  columnId: string;
  operator: string;
  value: string;
}

export interface RunConditions {
  conditions: RunConditionItem[];
  operator: "and" | "or";
}

// Create Column Request/Response Types
export interface CreateColumnRequest {
  columnName?: string;
  displayName: string;
  columnType: string;
  dataType: string;
  dataSemanticType?: string;
  columnOrder?: number;
  actionId?: string;
  accountId?: string;
  promptId?: string;
  /** When creating a column from a waterfall template */
  waterfallTemplateId?: string;
  /** For derived/formula columns */
  derivedConfig?: { formula?: string };
  processorConfig?: {
    /** Backend supports both `actionId` and `action_id` depending on caller */
    action_id?: string;
    actionId?: string;
    input_mapping?: Record<string, InputMappingValue>;
    output_mapping?:
      | Record<string, boolean>
      | Record<string, string>
      | Record<string, { tableInstanceId: string; columnId: string }>;
    run_settings?: {
      depends_on: string[];
      trigger_columns: string[];
      auto_trigger: boolean;
      run_conditions: string | RunConditions;
    };
  };
  promptConfig?: {
    name: string;
    description: string;
    modelId: string;
    userPrompt: string;
    systemPrompt: string;
    outputType: string;
    temperature: string;
    maxInputCharacter: number;
    maxOutputTokens: number;
    outputColumnFormat: string;
    use_web_search?: boolean;
  };
  datasourceConfig?: any;
}

export interface CreateColumnResponse {
  message: string;
  data: TableColumn;
}

export interface UpdateColumnRequest {
  displayName?: string;
  description?: string | null;
  columnOrder?: number;
  isVisible?: boolean;
  isRequired?: boolean;
  options?: string[];
  accountId?: string | null;
  processorConfig?: CreateColumnRequest["processorConfig"];
  datasourceConfig?: any;
  // Add other updatable fields as needed
}

export interface DeleteColumnChildColumn {
  id: string;
  deletedAt: string;
}

export interface DeleteColumnData {
  id: string;
  name: string;
  type: string;
  deletedAt: string;
  childColumns: DeleteColumnChildColumn[];
  tableInstanceId: string;
}

export interface DeleteColumnResponse {
  message: string;
  data: DeleteColumnData;
}

export interface DependentColumn {
  columnId: string;
  columnName: string;
  displayName: string;
  dependencyType: string;
}

export interface DeleteColumnDependencyError {
  success: false;
  message: string;
  code: "COLUMN_HAS_DEPENDENCIES";
  columnId: string;
  columnName: string;
  dependentColumns: DependentColumn[];
}

export type DeleteMode = "cascade" | "parent-only";

export interface DeleteRowsData {
  deletedCount: number;
  rowIds: string[];
}

export interface DeleteRowsResponse {
  message: string;
  data: DeleteRowsData;
}

export interface CreateRowResponse {
  message: string;
  data: string[]; // Array of row IDs
}

// Import Upload Response Types
export interface ImportUploadResponse {
  fileId: string;
  s3Url: string;
  columns: string[];
  rowCount: number;
  /** Optional sample rows from the uploaded file (array of string arrays) */
  sampleRows?: string[][];
}

export interface ColumnMapping {
  csvColumn: string;
  tableColumnId?: string; // UUID of existing table column (if mapping to existing column)
  displayName?: string; // Name for the new column when creating one (defaults to the CSV header)
  dataType?: string; // Optional data type hint for the new column
}

export interface ImportCreateRequest {
  fileId: string;
  workspaceId: string;
  targetTableId?: string; // Required when mapping to existing table
  workbookId?: string; // Workbook to create the new table in (when targetTableId is omitted)
  tableName?: string; // Name for new table when targetTableId is omitted
  columnMappings: ColumnMapping[];
}

export interface ImportCreateResponse {
  message: string;
  tableId: string;
}

// Run Table Request/Response Types
export interface RunTableRequest {
  organizationId: string;
  userId: string;
  targetType: string;
  cellId?: string;
  rowIds?: string[];
  /** Resolved on the server. When set, `rowIds` must be empty and `targetType` is `row` or `column`. */
  selection?: RowSelection;
  columnIds?: string[];
  startRow?: number;
  endRow?: number;
  rowLimit?: number;
  startingRow?: number;
  jobType: string;
  priority: number;
  partialRun?: boolean;
  onlyEmpty?: boolean;
  statusIn?: Array<'failed'>;
}

export interface RunTableJobData {
  jobId: string;
  rowCount: number;
}

/** One entry per job batch the run was split into. */
export interface RunTableResponse {
  message: string;
  data: RunTableJobData[];
}

// Get Table Status Request/Response Types
export type TableStatusTargetType = "cell" | "row" | "column" | "jobColumn";

export interface GetTableStatusParams {
  targetType: TableStatusTargetType;
  rowIds?: string[];
  cellId?: string;
  columnId?: string;
  jobId?: string;
}

export interface TableStatusColumnData {
  value: string;
  status: string;
}

export interface GetTableStatusData {
  id: string;
  tableId: string;
  createdAt: string;
  updatedAt: string;
  [columnId: string]: string | TableStatusColumnData | undefined; // Dynamic column IDs with { value, status } objects
}

export interface GetTableStatusResponse {
  message: string;
  shouldPoll: boolean;
  data: GetTableStatusData[];
}

// SSE Event Types
export interface CellData {
  value: string | number | boolean | object | null;
  status:
    | "idle"
    | "processing"
    | "completed"
    | "failed"
    | "condition_not_met"
    | "skipped"
    | "not_found"
    | "validation_failed"
    | "queued";
  userErrorMessage: string | null;
  validationError: string | null;
  errorMessage?: string | null;
  waterfallSuccessfulProviderId: string | null;
  iconURL?: string;
  waitingOnColumnId?: string | null;
  isManualOverride?: boolean;
  isStale?: boolean;
  errorCode?:
    | "rate_limited"
    | "provider_down"
    | "key_revoked"
    | "key_missing"
    | "token_limit"
    | "out_of_balance"
    | "interrupted"
    | "RICHAPI_NOT_CONNECTED";
  providerId?: string | null;
  keyId?: string | null;
}

export type ActorType = "user" | "agent" | "workflow" | "webhook" | "scheduler" | "system";

export interface Actor {
  type: ActorType;
  id: string;
  label?: string;
}

/** One cell written by a backend request, with the row version that write produced. */
export interface CellChange {
  rowId: string;
  columnId: string;
  rowVersion: number;
  value: unknown;
  actor: Actor;
}

/** One recorded cell write on a row, newest first in `RowHistoryResponse.items`. */
export interface RowHistoryItem {
  id: string;
  columnId: string;
  rowVersion: number;
  oldValue: unknown;
  newValue: unknown;
  actor: Actor;
  source: string;
  createdAt: string;
}

/** Bare body of GET /tables/:tableId/rows/:rowId/history (no `data` wrapper). */
export interface RowHistoryResponse {
  items: RowHistoryItem[];
  page: number;
  limit: number;
  total: number;
}

export interface RowUpdatedEvent {
  eventType: "row_added" | "row_updated" | "row_deleted" | "cell_updated";
  tableId: string;
  rowIds: string[];
  timestamp: string;
  rows?: { [rowId: string]: { [columnId: string]: CellData } };
  /** Present on `cell_updated` from a backend that versions cells. Older backends omit it. */
  cells?: CellChange[];
}

export interface ExecutionStatusEvent {
  tableId: string;
  jobId: string;
  status: "completed" | "failed" | "cancelled";
  errorMessage?: string;
}

export interface JobProgressEvent {
  jobId: string;
  columnId: string;
  kind: "lookup" | "ai" | "verify";
  total: number;
  done: number;
  found: number;
  noMatch: number;
  failed: number;
  notRun: number;
  spent: number;
  reason?: "out_of_balance" | "interrupted" | "user_stopped" | "finished";
}

// Waterfall API Types
export interface WaterfallAction {
  iconUrl: string;
  id: string;
}

export interface WaterfallActionSequence {
  id: string;
  waterfallGroupId: string;
  actionKey: string;
  actionId: string;
  sequenceOrder: number;
  accountSelection: Record<string, any>;
  providerConfig: Record<string, any>;
  inputMapping: Record<string, any>;
  requiredInputColumnIds: string[];
  outputMapping: Record<string, any>;
  runConditions: Record<string, any> | null;
  creditsPerExecution: number | null;
  apiKeyId: string | null;
  isActive: boolean;
  createdAt: string;
  updatedAt: string;
  action: WaterfallAction;
  attributePath: string;
  attributeType: string;
}

export interface WaterfallData {
  id: string;
  tableInstanceId: string;
  actionId: string | null;
  name: string;
  description: string;
  stopOnFirstSuccess: boolean;
  maxProvidersToTry: number;
  aggregatedRequiredInputColumnIds: string[];
  aggregatedRequiredInputColumnNames: string[];
  aggregatedInputMapping: Record<string, any>;
  validationConfig: Record<string, any>;
  additionalSettings: Record<string, any>;
  runSettings: Record<string, any>;
  conditionConfig: Record<string, any> | null;
  createdAt: string;
  updatedAt: string;
  waterFallActionSequences: WaterfallActionSequence[];
  tableColumns: TableColumn[];
}
export interface WaterfallResponse {
  data: WaterfallData;
  message: string;
}

export interface CreateWaterfallAction {
  actionKey: string;
  actionId: string;
  attributePath: string;
  attributeType: string;
  sequenceOrder: number;
  accountSelection: Record<string, any>;
  providerConfig: Record<string, any>;
  inputMapping: Record<string, any>;
  requiredInputColumnIds: string[];
  outputMapping: Record<string, any>;
  runConditions: Record<string, any>;
  creditsPerExecution: number;
  isActive: boolean;
}

export interface CreateWaterfallRequest {
  tableId: string;
  name: string;
  description: string;
  stopOnFirstSuccess: boolean;
  maxProvidersToTry: number;
  aggregatedRequiredInputColumnIds: string[];
  aggregatedRequiredInputColumnNames: string[];
  validationConfig: Record<string, any>;
  additionalSettings: Record<string, any>;
  runSettings: Record<string, any>;
  conditionConfig: Record<string, any>;
  actions: CreateWaterfallAction[];
}
// ===================== ONBOARDING API TYPES =====================

/**
 * Question types supported by the onboarding system
 */
export type QuestionType = "text" | "email" | "multiple_choice" | "boolean" | "number";

/**
 * Onboarding question structure (stored in frontend)
 */
export interface OnboardingQuestion {
  /** Unique question identifier */
  id: string;
  /** Question type */
  type: QuestionType;
  /** Question text displayed to user */
  text: string;
  /** Optional description/subtitle */
  description?: string;
  /** Available options for multiple_choice type */
  options?: OnboardingQuestionOption[];
  /** Whether the question is required */
  required?: boolean;
}

/**
 * Question option for multiple choice questions
 */
export interface OnboardingQuestionOption {
  /** Option value to be submitted */
  value: string;
  /** Display label for the option */
  label: string;
  /** Optional description */
  description?: string;
  /** Optional icon name */
  icon?: string;
  /** Optional icon color class */
  iconColor?: string;
}

/**
 * Answer submission DTO matching backend schema
 */
export interface SubmitAnswerDto {
  /** User ID */
  userId: string;
  /** Frontend-defined question ID */
  questionId: string;
  /** Text answer (for text, email question types) */
  answerText?: string | null;
  /** Array of text answers (for multiple_choice) - max 50 items, each up to 500 chars */
  answerTextArray?: string[] | null;
  /** Boolean answer (for boolean question type) */
  answerBoolean?: boolean | null;
  /** Number answer (for number question type) */
  answerNumber?: number | null;
  /** JSON answer (for complex/structured data) */
  answerJson?: Record<string, any> | null;
}

/**
 * User onboarding answer from backend
 */
export interface UserOnboardingAnswer {
  id: string;
  userId: string;
  questionId: string;
  answerText?: string | null;
  answerTextArray?: string[];
  answerBoolean?: boolean | null;
  answerNumber?: number | null;
  answerJson?: Record<string, any> | null;
  createdAt: string;
  updatedAt: string;
}

/**
 * Response when submitting an answer
 */
export interface SubmitAnswerResponse {
  message: string;
  data: UserOnboardingAnswer;
}

export interface GetAnswersResponse {
  message: string;
  data: UserOnboardingAnswer[];
}

// Template API Types
export interface TemplateIntegration {
  name: string;
  icon: string;
  color: string;
}

export interface TemplateAuthor {
  name: string;
  avatar?: string;
}

export interface TemplateOrganization {
  id: string;
  name: string;
  // Add other organization fields as needed
}

export interface Template {
  id: string;
  templateKey: string;
  templateName: string;
  description: string;
  isSystemTemplate: boolean;
  isPublic: boolean;
  organizationId: string | null;
  category: string;
  subCategory: string;
  tags: string[];
  useCase: string;
  version: number;
  parentTemplateId: string | null;
  usageCount: number;
  lastUsedAt: string | null;
  iconUrl: string | null;
  previewImageUrl: string | null;
  videoDemoUrl: string | null;
  isPremium: boolean;
  creditCostEstimate: number;
  isActive: boolean;
  isFeatured: boolean;
  isFavorite?: boolean;
  createdAt: string;
  updatedAt: string;
  createdByUserId: string;
  organization: TemplateOrganization | null;
  createdBy: {
    id: string;
    email: string;
    firstName: string;
    lastName: string;
    avatarUrl: string | null;
  };
  metadata?: {
    integrations?: Array<{
      name: string;
      icon?: string;
      color?: string;
      displayName?: string;
    }>;
    workflowSteps?: string[];
    estimatedExecutionTime?: string;
  };
}

export interface TemplatesResponse {
  success: boolean;
  data: Template[];
  pagination: {
    page: number;
    limit: number;
    totalPages: number;
    total: number;
  };
}

export interface TemplatePreviewResponse {
  graphStructure: any;
  columns: TableColumn[];
  tableData: {
    data: TableRowData[];
    pagination: {
      total: number;
      page: number;
      limit: number;
      totalPages: number;
    };
  };
}

// Packages API Types
export interface Package {
  id: string;
  packageKey: string;
  displayName: string;
  description: string;
  iconUrl: string;
  categories: string[];
  isActive: boolean;
  isSystemPackage: boolean;
  createdAt: string;
  updatedAt: string;
  isTexauProvided?: boolean;
  testConfig?: Record<string, any>;
  authConfig?: Record<string, any>;
}

export interface GetPackagesParams {
  page?: number;
  limit?: number;
  search?: string;
  categories?: string[];
  isActive?: boolean;
  isSystemPackage?: boolean;
  sortBy?: string;
  sortOrder?: "asc" | "desc";
}

export interface PackagesPagination {
  total: number;
  page: number;
  limit: number;
  totalPages: number;
}

export interface PackagesResponse {
  packages: Package[];
  pagination: PackagesPagination;
}

// Actions API Types
export interface ActionInputParameter {
  name: string;
  type: string;
  optional: boolean;
  description: string;
  displayName: string;
  /** "direct": value is typed per column, may embed {{columnId}} placeholders */
  input_type?: "direct" | "column" | string;
  /** For type "select": options to show in the dropdown */
  choices?: { label: string; value: string }[];
  /** For type "select": initial value if user does not change it */
  defaultValue?: string;
  /** Recommended column mappings (e.g. for semantic type matching) */
  recommendedColumns?: Array<{
    columnId: string;
    columnName: string;
    currentSemanticType?: string;
    displayName: string;
    matchScore?: number;
    nameScore?: number;
    semanticTypeMatch?: boolean;
  }>;
  /** For type "dynamic_select": config for fetching choices via API */
  selectConfig?: {
    actionId: string;
    labelPath: string;
    valuePath: string;
  };
}

export interface ActionOutputParameter {
  name: string;
  type: string;
  outputPath: string;
  displayName: string;
  optional: boolean;
  disabled?: boolean;
}

export interface ActionPricingConfig {
  credits: {
    per_record?: number;
    basic: number;
    success_only: boolean;
  };
  rate_limit_per_minute: number;
  rate_limit_per_day: number;
}

export interface ActionLabels {
  type: string;
  tags: string[];
  categories: string[];
  isNew: boolean;
  isPopular: boolean;
  requiresApiKey: boolean;
  outgoingdirection?: 'one_way' | 'two_way';
}

export interface WaterfallGroup {
  id: string;
  tableInstanceId: string;
  actionId: string;
  name: string;
  description: string;
  stopOnFirstSuccess: boolean;
  maxProvidersToTry: number;
  aggregatedRequiredInputColumnIds: string[];
  aggregatedRequiredInputColumnNames: string[];
  validationConfig: Record<string, any>;
  additionalSettings: Record<string, any>;
  runSettings: Record<string, any>;
  conditionConfig: Record<string, any>;
  createdAt: string;
  updatedAt: string;
}

export interface WaterfallActionSequence {
  id: string;
  waterfallGroupId: string;
  actionKey: string;
  actionId: string;
  sequenceOrder: number;
  accountSelection: Record<string, any>;
  providerConfig: Record<string, any>;
  inputMapping: Record<string, any>;
  requiredInputColumnIds: string[];
  outputMapping: Record<string, any>;
  runConditions: Record<string, any> | null;
  creditsPerExecution: number | null;
  apiKeyId: string | null;
  isActive: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface Action {
  id: string;
  actionKey: string;
  actionName: string;
  displayName: string;
  description: string;
  packageId: string;
  version: number;
  iconUrl: string;
  documentationUrl: string | null;
  categories: string[];
  inputParameterSchema: ActionInputParameter[];
  outputParameterSchema: ActionOutputParameter[];
  pricingConfig: ActionPricingConfig;
  actionLabels: ActionLabels;
  isPublic: boolean;
  isActive: boolean;
  dataSemanticType?: string[];
  accountId?: string;
  /**
   * True for "source" actions that return multiple result rows (e.g. List Contacts,
   * Lead Search). These back a table's data source column, and a table may only have
   * one data source — see `isSourceAction` in the Actions panel's shared helpers.
   */
  outputsMultipleResults?: boolean;
  // Additional fields for single action response
  type?: string;
  waterfallGroupId?: string;
  organizationId?: string | null;
  lambdaArn?: string | null;
  executionTimeoutSeconds?: number;
  createdAt?: string;
  updatedAt?: string;
  waterfallGroup?: WaterfallGroup;
  waterfallActionSequence?: WaterfallActionSequence[];
  outputMappings?: Record<string, any>;
  package?: Package;
}

export interface GetActionsParams {
  search?: string;
  packageId?: string;
  categories?: string[];
  isPublic?: boolean;
  isActive?: boolean;
  page?: number;
  limit?: number;
  sortBy?: string;
  sortOrder?: "asc" | "desc";
  dataSemanticType?: string;
  outputsMultipleResults?: boolean;
  /** Filter actions by tag (e.g., 'find_email', 'find_number', 'tools', 'enrich_person', 'enrich_company') */
  tags?: string;
  /** Filter CRM actions by direction — matches actionLabels.direction ("incoming" | "outgoing") */
  crmDirection?: "incoming" | "outgoing";
}

export interface ActionsPagination {
  total: number;
  page: number;
  limit: number;
  totalPages: number;
}

export interface ActionsResponse {
  data: {
    all: Action[];
    suggested: Action[];
  };
  pagination: ActionsPagination;
}

export interface GetActionProvidersParams {
  dataSemanticType?: string;
}

export interface ActionProvidersPagination {
  total: number;
  limit: number;
  page: number;
  totalPages: number;
}

export interface ActionProvidersResponse {
  data: {
    all: Action[];
    suggested: Action[];
  };
  pagination: ActionProvidersPagination;
}

// Webhook API Types
export interface WebhookAuth {
  type: string;
  /** Optional custom HTTP header name carrying the signature or secret. */
  header?: string;
  hmac_key_name?: string;
  api_key_name?: string;
  /** Sent only when the user sets or replaces the secret; the server never returns it. */
  secret?: string;
  /** Returned by the server when a secret is stored. */
  secretSet?: boolean;
}

export interface WebhookPresetColumn {
  name: string;
  type: string;
  payloadPath: string;
}

export interface WebhookPreset {
  id: string;
  name: string;
  description?: string;
  authType: string;
  signatureHeader: string;
  instructions?: string;
  docsUrl?: string;
  examplePayload?: Record<string, unknown>;
  defaultColumns?: WebhookPresetColumn[];
}

export interface WebhookPresetsResponse {
  data: WebhookPreset[];
  message?: string;
}

export interface ReplayWebhookEventResponse {
  data?: WebhookEvent;
  message: string;
}

export interface WebhookEventType {
  event_type: string;
}

export interface CreateWebhookRequest {
  tableInstanceId: string;
  type: "INCOMING" | "OUTGOING";
  url?: string;
  /** Optional HTTP headers for OUTGOING webhooks */
  headers?: Record<string, string>;
  auth: WebhookAuth;
  event?: WebhookEventType;
  bodyMapping: Record<string, string>;
  examplePayload: Record<string, unknown>;
  isActive: boolean;
  method?: "POST" | "GET" | "PUT" | "PATCH" | "DELETE";
  columnOrder?: number;
  runConditions?: RunConditions | null;
}

export interface WebhookConfig {
  id: string;
  slug: string;
  tableInstanceId: string;
  columnId: string;
  workspaceId: string;
  tableName: string;
  columnName: string;
  type: "INCOMING" | "OUTGOING";
  url?: string; // For OUTGOING webhooks
  /** Optional HTTP headers for OUTGOING webhooks */
  headers?: Record<string, string>;
  auth: WebhookAuth;
  event?: WebhookEventType; // Optional for OUTGOING webhooks
  bodyMapping: Record<string, string>;
  examplePayload: Record<string, unknown>;
  isActive: boolean;
  createdAt: string;
  updatedAt: string;
  method: "POST" | "GET" | "PUT" | "PATCH" | "DELETE";
  runConditions?: RunConditions | null;
}

export interface WebhookConfigResponse {
  data: WebhookConfig;
  message: string;
}

export interface WebhookListItem {
  id: string;
  slug: string;
  tableInstanceId: string;
  columnId: string;
  tableName: string;
  columnName: string;
  type: "INCOMING" | "OUTGOING";
  isActive: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface WebhookListResponse {
  data: WebhookListItem[];
  message: string;
  pagination: {
    total: number;
    page: number;
    limit: number;
    totalPages: number;
  };
}

export interface WebhookEvent {
  id: string;
  webhookConfigId: string;
  payload: string; // Base64 encoded
  status: "SUCCESS" | "FAILED" | "PENDING";
  errorMessage?: string;
  createdAt: string;
  updatedAt: string;
}

export interface WebhookEventsResponse {
  data: WebhookEvent[];
  message: string;
  pagination: {
    total: number;
    page: number;
    limit: number;
    totalPages: number;
  };
}

// AI Models API Types
export interface AiModel {
  id: string;
  name: string;
  provider: string;
  modelKey: string;
  description: string;
  creditCostEstimate: number;
  maxTokens: number;
  maxInputCharacter: number;
  maxOutputTokens: number;
  isActive: boolean;
  isWebSearchAvailable: boolean;
}

export interface AiModelsResponse {
  data: AiModel[];
  message: string;
}

// Prompts API Types
export interface Prompt {
  id: string;
  name: string;
  description: string;
  modelId: string;
  model: AiModel;
  source: "user" | "system";
  tags: string[];
  usageCount: number;
  isPublic: boolean;
  isFavorite: boolean;
  workspaceId: string;
  createdAt: string;
  updatedAt: string;
  creditCostEstimate?: number;
  deletedAt?: string | null;
  // API returns use_web_search (snake_case)
  use_web_search?: boolean;
  // Deprecated: use use_web_search instead
  useWebSearch?: boolean;
  // Required variables for system prompts
  requiredVariables?: string[];
}

export interface PromptDetail extends Prompt {
  userPrompt: string;
  systemPrompt: string;
  outputType: string;
  temperature: string;
  maxInputCharacter: number;
  maxOutputTokens: number;
  outputColumnFormat: string;
  creditCostEstimate: number;
  createdByUserId: string;
  createdBy: {
    id: string;
    email: string;
    firstName: string;
    lastName: string;
  };
}

export interface PromptsResponse {
  data: Prompt[];
  message: string;
  pagination: {
    total: number;
    page: number;
    limit: number;
    totalPages: number;
  };
}

export interface PromptDetailResponse {
  data: PromptDetail;
  message: string;
}

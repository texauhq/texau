/**
 * Type definitions for AI Column Test Flow
 */

export type ModalStep = 'form' | 'test-run' | 'configure-output';

export type ContentType = 'json' | 'text';

export interface TestResult {
  rowId: string;
  content: string | object;
  contentType: ContentType;
  rawResponse: any;
}

export interface OutputConfig {
  format: ContentType;
  splitColumns: boolean;
  columnMappings: ColumnMapping[];
  autoRunOnNewRows: boolean;
  reRunOnInputChange: boolean;
  singleColumnName?: string; // for single JSON column option
}

export interface ColumnMapping {
  jsonKey: string;
  columnName: string;
  targetType: 'new' | 'existing';
  targetColumnId?: string; // if mapping to existing
  enabled: boolean;
}

export interface AIColumnFormData {
  displayName: string;
  description: string;
  systemPrompt: string;
  userPrompt: string;
  modelId: string;
  maxOutputTokens: number;
  temperature: string;
  maxInputCharacter: number;
  outputColumnFormat: string;
  outputType: string;
  jsonSchema?: Record<string, unknown> | null;
}

'use client';

import { useState, useEffect, useMemo } from 'react';
import { useParams } from 'next/navigation';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import { TableColumn, CreateColumnRequest } from '@/services/types';
import { Textarea } from '@repo/design-system/components/ui/textarea';
import { JSONTreeView } from './JSONTreeView';
import {
  calculateColumnOrder,
  detectValueType,
  generateColumnName,
  getValueAtPath,
} from './webhookMappingUtils';

export interface FieldMappingTabProps {
  initialBodyMapping?: Record<string, string>;
  initialExamplePayload?: Record<string, unknown>;
  onMappingsChange?: (mappings: Record<string, string>) => void;
  onExamplePayloadChange?: (payload: Record<string, unknown>) => void;
  onColumnCreated?: (column: TableColumn) => void;
  compact?: boolean;
}

export const FieldMappingTab = ({ initialBodyMapping, initialExamplePayload, onMappingsChange, onExamplePayloadChange, onColumnCreated, compact = false }: FieldMappingTabProps = {}) => {
  const { tableId } = useParams();
  const { getWorkspaceTable, createColumn, isAuthReady } = useWorkspaceTablesApi();

  // Initialize with example payload if provided
  const initialJsonInput = initialExamplePayload ? JSON.stringify(initialExamplePayload, null, 2) : '';

  const [jsonInput, setJsonInput] = useState<string>(initialJsonInput);
  const [jsonError, setJsonError] = useState<string | null>(null);
  const [tableColumns, setTableColumns] = useState<TableColumn[]>([]);
  const [isLoadingColumns, setIsLoadingColumns] = useState(false);
  const [isCreatingColumn, setIsCreatingColumn] = useState(false);
  const [fieldMappings, setFieldMappings] = useState<Record<string, string>>(initialBodyMapping || {});
  const [parsedJson, setParsedJson] = useState<any>(null);

  // Parse JSON when input changes
  useEffect(() => {
    if (!jsonInput.trim()) {
      setParsedJson(null);
      setJsonError(null);
      if (onExamplePayloadChange) {
        onExamplePayloadChange({});
      }
      return;
    }

    try {
      const parsed = JSON.parse(jsonInput);
      setParsedJson(parsed);
      setJsonError(null);
      if (onExamplePayloadChange) {
        onExamplePayloadChange(parsed);
      }
    } catch (error) {
      setParsedJson(null);
      setJsonError('Invalid JSON format');
    }
  }, [jsonInput, onExamplePayloadChange]);

  // Update field mappings when initialBodyMapping changes (for edit mode)
  useEffect(() => {
    if (initialBodyMapping && Object.keys(initialBodyMapping).length > 0) {
      setFieldMappings(initialBodyMapping);
    }
  }, [initialBodyMapping]);

  // Update jsonInput when initialExamplePayload changes (for edit mode)
  useEffect(() => {
    if (initialExamplePayload && Object.keys(initialExamplePayload).length > 0) {
      setJsonInput(JSON.stringify(initialExamplePayload, null, 2));
    }
  }, [initialExamplePayload]);

  // Fetch table columns
  useEffect(() => {
    const fetchColumns = async () => {
      if (!isAuthReady || !tableId || typeof tableId !== 'string') return;

      try {
        setIsLoadingColumns(true);
        const response = await getWorkspaceTable(tableId);
        setTableColumns(response.data.columns || []);
      } catch (error) {
        console.error('Error fetching table columns:', error);
      } finally {
        setIsLoadingColumns(false);
      }
    };

    fetchColumns();
  }, [isAuthReady, tableId]);

  // Handle JSON input change
  const handleJsonChange = (value: string) => {
    setJsonInput(value);
  };

  // Handle creating a new column
  const handleCreateColumn = async (jsonPath: string, columnName: string) => {
    if (!isAuthReady || !tableId || typeof tableId !== 'string' || !parsedJson) {
      console.error('Cannot create column: missing requirements');
      return;
    }

    try {
      setIsCreatingColumn(true);

      // Get the value at the JSON path to detect type
      const value = getValueAtPath(parsedJson, jsonPath);
      const dataType = detectValueType(value);

      // Generate unique column name
      const uniqueColumnName = generateColumnName(columnName, tableColumns);
      const displayName = columnName; // Use the provided name as display name

      // Calculate column order
      const columnOrder = calculateColumnOrder(tableColumns);

      // Create column data
      const columnData: CreateColumnRequest = {
        columnName: uniqueColumnName,
        displayName,
        columnType: 'static',
        dataType,
        columnOrder,
      };

      // Create column via API
      const response = await createColumn(tableId, columnData);

      // Update columns state
      setTableColumns(prev => [...prev, response.data]);

      // Notify parent about the new column
      if (onColumnCreated) {
        onColumnCreated(response.data);
      }

      // Update field mappings - format: jsonPath -> "{{columnId}}"
      const newColumnIdToMatch = `{{${response.data.id}}}`;
      const updatedMappings = { ...fieldMappings };

      // Remove any existing mappings for this column (defensive coding for edge cases)
      Object.keys(updatedMappings).forEach(key => {
        if (updatedMappings[key] === newColumnIdToMatch) {
          delete updatedMappings[key];
        }
      });

      // Add the new mapping
      updatedMappings[jsonPath] = newColumnIdToMatch;

      setFieldMappings(updatedMappings);
      if (onMappingsChange) {
        onMappingsChange(updatedMappings);
      }
    } catch (error) {
      console.error('Failed to create column:', error);
      throw error;
    } finally {
      setIsCreatingColumn(false);
    }
  };

  // Handle mapping to existing column
  const handleMapToExisting = (jsonPath: string, columnName: string) => {
    // Find the column by name to get its ID
    const column = tableColumns.find(
      col => col.columnName === columnName || col.name === columnName || col.displayName === columnName
    );

    if (!column) {
      console.error('Column not found:', columnName);
      return;
    }

    // Remove any existing mappings for this column first
    const updatedMappings = { ...fieldMappings };
    const columnIdToMatch = `{{${column.id}}}`;
    
    // Remove all entries that map to this columnId
    Object.keys(updatedMappings).forEach(key => {
      if (updatedMappings[key] === columnIdToMatch) {
        delete updatedMappings[key];
      }
    });

    // Add the new mapping
    updatedMappings[jsonPath] = columnIdToMatch;

    setFieldMappings(updatedMappings);
    if (onMappingsChange) {
      onMappingsChange(updatedMappings);
    }
  };

  // Filter to show only static type columns
  const staticColumns = useMemo(() => {
    return tableColumns.filter(column => column.columnType === 'static');
  }, [tableColumns]);

  // Format columns for JSONTreeView
  const formattedColumns = useMemo(() => {
    return staticColumns.map(column => ({
      id: column.id,
      name: column.name,
      displayName: column.displayName,
      columnName: column.columnName,
    }));
  }, [staticColumns]);

  const labelClass = compact
    ? 'text-xs font-semibold uppercase tracking-wide text-muted-foreground'
    : 'text-base font-semibold leading-[145%] text-foreground';
  
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col gap-2">
        <label className={labelClass}>
          Sample JSON (for auto-mapping)
        </label>
        <div className="flex flex-col rounded-lg border shadow-sm border-border bg-background">
          <Textarea
            value={jsonInput}
            onChange={(e) => handleJsonChange(e.target.value)}
            placeholder='{"firstName": "John", "lastName": "Doe", "email": "john@example.com"}'
            aria-label="Sample JSON"
            className="font-mono text-sm resize-none border-0 text-foreground"
            style={{ height: '120px' }}
          />
        </div>
        {jsonError && (
          <div className="text-sm text-destructive">{jsonError}</div>
        )}
      </div>

      {parsedJson && (
        <div className="flex flex-col gap-2">
          <label className={labelClass}>
            JSON Structure
          </label>
          <JSONTreeView
            jsonData={parsedJson}
            onAddColumn={handleCreateColumn}
            onMapToExisting={handleMapToExisting}
            existingColumns={formattedColumns}
            tableId={typeof tableId === 'string' ? tableId : undefined}
          />
        </div>
      )}

      {isLoadingColumns && (
        <div className="text-sm text-muted-foreground">Loading columns...</div>
      )}
    </div>
  );
};


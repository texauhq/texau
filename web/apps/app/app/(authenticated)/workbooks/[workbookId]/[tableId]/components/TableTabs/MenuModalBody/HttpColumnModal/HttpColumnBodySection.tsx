'use client';

import { useCallback } from 'react';
import { Button } from '@repo/design-system/components/ui/button';
import { Label } from '@repo/design-system/components/ui/label';
import { SlateColumnBadgeEditor } from '../EditColumnModal/ColumnBadgeEditor';
import { insertJsonFieldAtEnd } from '../EditColumnModal/ColumnBadgeEditor/plugins';
import { serialize } from '../EditColumnModal/ColumnBadgeEditor/serialization';
import { Plus } from 'lucide-react';
import { ReactEditor } from 'slate-react';
import type { TableColumn } from '@/services/types';
import type { WebhookHttpMethod } from '../WebhooksModal/utils/curlParser';

interface HttpColumnBodySectionProps {
  method: WebhookHttpMethod;
  bodyJson: string;
  errors: { body?: string };
  tableColumns: TableColumn[];
  isLoadingColumns: boolean;
  editorKey: number;
  bodyEditorRef: React.RefObject<any>;
  onBodyJsonChange: (body: string) => void;
}

export const HttpColumnBodySection = ({
  method,
  bodyJson,
  errors,
  tableColumns,
  isLoadingColumns,
  editorKey,
  bodyEditorRef,
  onBodyJsonChange,
}: HttpColumnBodySectionProps) => {
  const handleInsertColumnToken = useCallback(
    (columnId: string, columnName: string) => {
      const editor = bodyEditorRef.current;
      if (!editor) return;

      insertJsonFieldAtEnd(editor, columnName, columnId, tableColumns);
      onBodyJsonChange(serialize(editor.children));
    },
    [bodyEditorRef, onBodyJsonChange, tableColumns],
  );

  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between">
        <Label className="text-xs" htmlFor="http-column-body">
          Request body (use {'{{column_name}}'} for dynamic values)
        </Label>
      </div>
      {!['POST', 'PUT', 'PATCH'].includes(method) && (
        <p className="text-xs text-muted-foreground">
          Optional for {method} requests.
        </p>
      )}

      <div className="space-y-4">
        <div className="space-y-2">
          <SlateColumnBadgeEditor
            id="http-column-body"
            key={editorKey}
            value={bodyJson}
            onChange={onBodyJsonChange}
            columns={tableColumns}
            editorRef={bodyEditorRef as any}
            placeholder='{\n  "name": "{{column_display_name}}"\n}'
            className={`font-mono text-sm ${errors.body ? 'border-destructive' : ''} ${!['POST', 'PUT', 'PATCH'].includes(method) && !errors.body ? 'opacity-70' : ''}`}
          />
          {errors.body && (
            <p className="mt-1 text-xs text-destructive">{errors.body}</p>
          )}
        </div>

        {/* Available Columns */}
        <div className="flex flex-col gap-2">
          <Label className="text-xs">Available columns</Label>
          <div className="flex flex-wrap gap-1">
            {isLoadingColumns ? (
              <span className="text-xs text-muted-foreground">
                Loading columns...
              </span>
            ) : tableColumns.length > 0 ? (
              tableColumns.map((col) => (
                <button
                  key={col.id}
                  type="button"
                  onClick={() =>
                    handleInsertColumnToken(
                      col.id,
                      col.displayName || col.columnName || col.name,
                    )
                  }
                  className="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded-md bg-muted transition-colors hover:bg-border"
                >
                  <Plus className="h-4 w-4 text-muted-foreground" />
                  <span className="text-xs font-medium text-foreground">
                    {col.displayName || col.columnName || col.name}
                  </span>
                </button>
              ))
            ) : (
              <span className="text-xs text-muted-foreground">
                No columns available
              </span>
            )}
          </div>
        </div>
      </div>
    </div>
  );
};

'use client';

import type { TableColumn } from '@/services/types';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import { Button } from '@repo/design-system/components/ui/button';
import { toast } from '@repo/design-system/components/ui/sonner';
import { Loader2 } from 'lucide-react';
import type React from 'react';
import { useState } from 'react';
import { StaticColumnForm } from './StaticColumnForm';

interface StaticColumnPanelContentProps {
  column: TableColumn;
  tableId: string;
  onClose: () => void;
  onSuccess?: () => void;
}

/**
 * Side-panel content for editing a static (plain data) column's display name
 * and data type — the side-panel equivalent of StaticColumnForm inside the
 * legacy EditColumnModal dialog.
 */
export const StaticColumnPanelContent: React.FC<StaticColumnPanelContentProps> = ({
  column,
  tableId,
  onClose,
  onSuccess,
}) => {
  const { updateColumn, isAuthReady } = useWorkspaceTablesApi();
  const initial = {
    displayName: column.displayName || column.name || '',
    dataType: column.dataType || 'text',
  };
  const [formData, setFormData] = useState(initial);
  const [isSaving, setIsSaving] = useState(false);

  const isDirty =
    formData.displayName !== initial.displayName ||
    formData.dataType !== initial.dataType;
  const isSaveDisabled = isSaving || !isDirty || !formData.displayName.trim();

  const handleSave = async () => {
    if (!isAuthReady) return;
    setIsSaving(true);
    try {
      await updateColumn(tableId, column.id, {
        displayName: formData.displayName,
        dataType: formData.dataType,
      } as any);
      toast.success('Column updated successfully');
      onSuccess?.();
      onClose();
    } catch (error) {
      console.error('Failed to update column:', error);
      // Error is automatically toasted by API client
    } finally {
      setIsSaving(false);
    }
  };

  return (
    <div className="flex h-full flex-col">
      <div className="min-h-0 flex-1 overflow-y-auto px-4">
        <StaticColumnForm
          formData={formData}
          onChange={setFormData}
          column={column}
          tableId={tableId}
        />
      </div>
      <div className="flex items-center justify-end gap-2 border-t px-4 py-3">
        <Button variant="outline" onClick={onClose} disabled={isSaving}>
          Cancel
        </Button>
        <Button onClick={handleSave} disabled={isSaveDisabled}>
          {isSaving ? (
            <>
              <Loader2 className="mr-2 h-4 w-4 animate-spin" />
              Saving...
            </>
          ) : (
            'Save changes'
          )}
        </Button>
      </div>
    </div>
  );
};

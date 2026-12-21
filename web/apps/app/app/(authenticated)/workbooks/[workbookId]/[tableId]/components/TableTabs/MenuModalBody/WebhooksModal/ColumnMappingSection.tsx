'use client';

import { X } from 'lucide-react';
import { Button } from '@repo/design-system/components/ui/button';
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@repo/design-system/components/ui/tooltip';

export interface ColumnMapping {
  columnId: string;
  columnName: string;
  displayName: string;
  jsonPath: string;
  dataType: string;
}

export interface ColumnMappingSectionProps {
  mappings: ColumnMapping[];
  onRemoveMapping: (columnId: string) => void;
  isReadOnly?: boolean;
  compact?: boolean;
}

export const ColumnMappingSection = ({ mappings, onRemoveMapping, isReadOnly = false, compact = false }: ColumnMappingSectionProps) => {
  const labelClass = compact
    ? 'text-xs font-semibold uppercase tracking-wide text-muted-foreground'
    : 'text-base font-semibold leading-[145%] text-foreground';
    const containerClass = compact ? 'flex flex-col gap-2' : 'flex flex-col gap-2 pb-4 bg-background';

  if (mappings.length === 0) {
    return (
      <div className={compact ? 'flex flex-col gap-2' : 'flex flex-col gap-2 px-4 pb-4 bg-background'}>
        <label className={labelClass}>
          Column Mappings
        </label>
        <div className="text-sm text-muted-foreground py-4 px-4 rounded-lg border border-border bg-muted">
          No column mappings configured yet. Paste sample JSON, then use Add as column on a key to add one.
        </div>
      </div>
    );
  }

  return (
    <div className={containerClass}>
      <label className={labelClass}>
        Column Mappings
      </label>
      <div className="rounded-lg border overflow-hidden border-border">
        <div className="overflow-x-auto">
          <table className="w-full">
            <thead>
              <tr className="border-b border-border bg-muted">
                <th className="text-left px-4 py-2 text-sm font-semibold whitespace-nowrap text-foreground">
                  Column name
                </th>
                <th className="text-left px-4 py-2 text-sm font-semibold whitespace-nowrap text-foreground">
                  JSON path
                </th>
                <th className="text-left px-4 py-2 text-sm font-semibold whitespace-nowrap text-foreground">
                  Data type
                </th>
                {!isReadOnly && (
                  <th className="text-right px-4 py-2 text-sm font-semibold whitespace-nowrap text-foreground">
                    Actions
                  </th>
                )}
              </tr>
            </thead>
            <tbody>
              {mappings.map((mapping) => (
                <tr key={mapping.columnId} className="border-b border-border">
                  <td className="px-4 py-3 text-sm text-foreground">
                    {mapping.displayName || mapping.columnName}
                  </td>
                  <td className="px-4 py-3 text-sm font-mono text-muted-foreground">
                    {mapping.jsonPath}
                  </td>
                  <td className="px-4 py-3 text-sm text-muted-foreground">
                    {mapping.dataType}
                  </td>
                  {!isReadOnly && (
                    <td className="px-4 py-3 text-right">
                      <TooltipProvider>
                        <Tooltip>
                          <TooltipTrigger asChild>
                            <Button
                              variant="ghost"
                              size="sm"
                              onClick={() => onRemoveMapping(mapping.columnId)}
                              className="h-8 w-8 p-0"
                              aria-label="Remove column mapping"
                            >
                              <X className="h-4 w-4 text-destructive" />
                            </Button>
                          </TooltipTrigger>
                          <TooltipContent>
                            <p>Remove this column mapping</p>
                          </TooltipContent>
                        </Tooltip>
                      </TooltipProvider>
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
};


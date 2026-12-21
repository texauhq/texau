'use client';

import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import { AutoComplete, type ColumnOption } from '@repo/design-system/components/ui/AutoComplete';
import { Plus, X } from 'lucide-react';

interface ParamRow {
  id: string;
  key: string;
  columnId: string;
  rawValue: string;
}

interface HttpColumnParamsSectionProps {
  pathParams: ParamRow[];
  queryParams: ParamRow[];
  columnOptions: ColumnOption[];
  onAddQueryParam: () => void;
  onRemovePathParam: (id: string) => void;
  onRemoveQueryParam: (id: string) => void;
  onPathParamValueChange: (id: string, value: string) => void;
  onQueryParamKeyChange: (id: string, key: string) => void;
  onQueryParamValueChange: (id: string, value: string) => void;
}

export const HttpColumnParamsSection = ({
  pathParams,
  queryParams,
  columnOptions,
  onAddQueryParam,
  onRemovePathParam,
  onRemoveQueryParam,
  onPathParamValueChange,
  onQueryParamKeyChange,
  onQueryParamValueChange,
}: HttpColumnParamsSectionProps) => {
  return (
    <>
      {/* Path Params Section */}
      <div className="space-y-2">
        <Label className="text-xs">Path params</Label>
        <div className="space-y-2">
          {pathParams.length > 0 ? (
            pathParams.map((param) => (
              <div
                key={param.id}
                className="grid grid-cols-[1fr_1fr_auto] gap-2 items-center"
              >
                <div className="rounded-md border bg-card px-3 py-2">
                  <div className="text-xs font-medium text-muted-foreground">{param.key}</div>
                </div>
                <div className="rounded-md border bg-card">
                  <AutoComplete
                    placeholder="Select a column or type a value..."
                    value={param.columnId || param.rawValue}
                    onChange={(value) => onPathParamValueChange(param.id, value)}
                    options={columnOptions}
                    freeSolo={true}
                    className="w-full [&_input]:border-0 [&_input]:shadow-none"
                  />
                </div>
                <button
                  type="button"
                  className="text-xs text-destructive"
                  onClick={() => onRemovePathParam(param.id)}
                  aria-label="Remove path param"
                >
                  <X className="h-5 w-5" />
                </button>
              </div>
            ))
          ) : (
            <p className="text-xs text-muted-foreground">
              No path params found. Add tokens like <span className="font-mono">:user_id</span> to
              your URL.
            </p>
          )}
        </div>
      </div>

      {/* Query Params Section */}
      <div className="space-y-2">
        <div className="flex items-center justify-between">
          <Label className="text-xs">Query params</Label>
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="text-xs"
            onClick={onAddQueryParam}
          >
            <Plus className="h-3 w-3" />
            <span>Add query param</span>
          </Button>
        </div>
        <div className="space-y-2">
          {queryParams.map((param) => (
            <div
              key={param.id}
              className="grid grid-cols-[minmax(0,1.5fr)_minmax(0,2fr)_auto] gap-2 items-center"
            >
              <Input
                placeholder="Key"
                value={param.key}
                onChange={(e) => onQueryParamKeyChange(param.id, e.target.value)}
              />
              <div className="rounded-md border bg-card">
                <AutoComplete
                  placeholder="Select a column or type a value..."
                  value={param.columnId || param.rawValue}
                  onChange={(value) => onQueryParamValueChange(param.id, value)}
                  options={columnOptions}
                  freeSolo={true}
                  className="w-full [&_input]:border-0 [&_input]:shadow-none"
                />
              </div>
              <button
                type="button"
                className="text-xs text-destructive"
                onClick={() => onRemoveQueryParam(param.id)}
                aria-label="Remove query param"
              >
                <X className="h-5 w-5" />
              </button>
            </div>
          ))}
          {queryParams.length === 0 && (
            <p className="text-xs text-muted-foreground">
              Optional. Add query params or type them directly in the URL.
            </p>
          )}
        </div>
      </div>
    </>
  );
};

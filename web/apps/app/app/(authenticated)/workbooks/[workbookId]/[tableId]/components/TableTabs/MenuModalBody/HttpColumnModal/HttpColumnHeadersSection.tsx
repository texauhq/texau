'use client';

import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import { Plus, X } from 'lucide-react';

interface HeaderRow {
  id: string;
  key: string;
  value: string;
}

interface HttpColumnHeadersSectionProps {
  headers: HeaderRow[];
  onAddHeader: () => void;
  onRemoveHeader: (id: string) => void;
  onKeyChange: (id: string, key: string) => void;
  onValueChange: (id: string, value: string) => void;
}

export const HttpColumnHeadersSection = ({
  headers,
  onAddHeader,
  onRemoveHeader,
  onKeyChange,
  onValueChange,
}: HttpColumnHeadersSectionProps) => {
  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between">
        <Label className="text-xs">Headers</Label>
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="text-xs"
          onClick={onAddHeader}
        >
          <Plus className="h-3 w-3" />
          <span>Add header</span>
        </Button>
      </div>
      <div className="space-y-2">
        {headers.map((header) => (
          <div
            key={header.id}
            className="grid grid-cols-[1fr_1fr_auto] gap-2 items-center"
          >
            <Input
              placeholder="Header name"
              value={header.key}
              onChange={(e) => onKeyChange(header.id, e.target.value)}
            />
            <Input
              placeholder="Header value"
              value={header.value}
              onChange={(e) => onValueChange(header.id, e.target.value)}
            />
            <button
              type="button"
              className="flex size-7 items-center justify-center text-xs text-destructive"
              onClick={() => onRemoveHeader(header.id)}
              aria-label="Remove header"
            >
              <X className="h-5 w-5" />
            </button>
          </div>
        ))}
      </div>
    </div>
  );
};

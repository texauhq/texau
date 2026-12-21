'use client';

import { useEffect, useState } from "react";
import { Button } from "@repo/design-system/components/ui/button";
import { Input } from "@repo/design-system/components/ui/input";
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@repo/design-system/components/ui/dialog";

export interface SaveViewDialogProps {
  open: boolean;
  mode: 'create' | 'rename';
  initialName: string;
  isSaving: boolean;
  onOpenChange: (open: boolean) => void;
  onSave: (name: string) => void;
}

export const SaveViewDialog = ({
  open,
  mode,
  initialName,
  isSaving,
  onOpenChange,
  onSave,
}: SaveViewDialogProps) => {
  const [name, setName] = useState(initialName);

  useEffect(() => {
    if (open) setName(initialName);
  }, [open, initialName]);

  const trimmed = name.trim();
  const canSave = trimmed.length > 0 && trimmed.length <= 255 && !isSaving;

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-[420px]">
        <DialogHeader>
          <DialogTitle>{mode === 'rename' ? 'Rename view' : 'Save current view'}</DialogTitle>
        </DialogHeader>
        <Input
          autoFocus
          value={name}
          maxLength={255}
          placeholder="e.g. Hot leads"
          onChange={(e) => setName(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && canSave) onSave(trimmed);
          }}
        />
        <DialogFooter>
          <Button variant="outline" size="sm" onClick={() => onOpenChange(false)} disabled={isSaving}>
            Cancel
          </Button>
          <Button size="sm" onClick={() => onSave(trimmed)} disabled={!canSave}>
            {isSaving ? 'Saving…' : mode === 'rename' ? 'Rename' : 'Save view'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
};

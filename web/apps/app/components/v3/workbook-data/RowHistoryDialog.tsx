'use client';

import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@repo/design-system/components/ui/dialog';
import { useEffect, useRef, useState } from 'react';
import { RowHistory } from './RowHistory';
import { ROW_HISTORY_EVENT, type RowHistoryTarget } from './openRowHistory';

/** Mount once next to the grid. */
export function RowHistoryDialog({ tableId }: { readonly tableId: string }) {
  const [target, setTarget] = useState<RowHistoryTarget | null>(null);
  const restoreFocus = useRef<RowHistoryTarget['restoreFocus']>(null);
  useEffect(() => {
    const on = (event: Event) => {
      const detail = (event as CustomEvent<RowHistoryTarget>).detail;
      if (detail.tableId && detail.tableId !== tableId) return;
      restoreFocus.current = detail.restoreFocus;
      setTarget(detail);
    };
    window.addEventListener(ROW_HISTORY_EVENT, on);
    return () => window.removeEventListener(ROW_HISTORY_EVENT, on);
  }, [tableId]);
  return (
    <Dialog open={target !== null} onOpenChange={(open) => !open && setTarget(null)}>
      <DialogContent
        escapeClose
        className="max-h-[min(80dvh,var(--dialog-available-height))] sm:max-w-xl"
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          restoreFocus.current?.();
          restoreFocus.current = null;
        }}
      >
        <DialogHeader>
          <DialogTitle>Row history</DialogTitle>
          <DialogDescription className="break-all">
            {target?.rowNumber ? `Row ${target.rowNumber}` : `Row ID ${target?.rowId ?? ''}`}
          </DialogDescription>
        </DialogHeader>
        {target && <RowHistory rowId={target.rowId} tableId={tableId} />}
      </DialogContent>
    </Dialog>
  );
}

import type { TableColumn } from "@/services/types";
import { Button } from "@repo/design-system/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@repo/design-system/components/ui/dialog";
import { Loader2 } from "lucide-react";

export function DeleteColumnDialog(props: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  column: TableColumn | null;
  isProcessing: boolean;
  onConfirm: () => void;
}) {
  const { open, onOpenChange, column, isProcessing, onConfirm } = props;

  const name = column?.displayName || column?.columnName || column?.name;

  return (
    <Dialog open={open} onOpenChange={(next) => { if (!isProcessing) onOpenChange(next); }}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Delete the column {name}?</DialogTitle>
          <DialogDescription>This cannot be undone.</DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)} disabled={isProcessing}>
            Cancel
          </Button>
          <Button type="button" variant="destructive" onClick={onConfirm} disabled={isProcessing}>
            {isProcessing ? (
              <>
                <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                Deleting…
              </>
            ) : (
              "Delete column"
            )}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

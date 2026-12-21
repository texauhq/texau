import type { DeleteColumnDependencyError } from "@/services/types";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@repo/design-system/components/ui/alert-dialog";
import { Loader2 } from "lucide-react";

export function ColumnDependencyDialog(props: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  dependencyError: DeleteColumnDependencyError | null;
  isProcessing: boolean;
  onConfirmParentOnly: () => void;
  onConfirmCascade: () => void;
}) {
  const { open, onOpenChange, dependencyError, isProcessing, onConfirmParentOnly, onConfirmCascade } = props;

  return (
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      <AlertDialogContent className="max-w-lg max-h-[min(90dvh,var(--dialog-available-height))]">
        <AlertDialogHeader>
          <AlertDialogTitle>Confirm delete column</AlertDialogTitle>
          <AlertDialogDescription className="pt-2">
            <div className="space-y-4">
              <p className="text-sm">
                Are you sure you want to delete <strong>{dependencyError?.columnName}</strong>? The following downstream
                enrichment columns may stop working. You can&apos;t undo this.
              </p>
              <div className="space-y-3 py-3 px-4 bg-muted rounded-lg">
                <div className="flex items-start gap-2">
                  <div className="flex-1">
                    <div className="font-semibold line-through text-destructive">{dependencyError?.columnName}</div>
                  </div>
                </div>
                <div className="ml-6 pt-2 border-l-2 border-muted-foreground/30 pl-4 space-y-2 max-h-[50vh] overflow-auto pr-2">
                  <p className="text-xs font-medium text-muted-foreground">Dependent columns that may be affected</p>
                  {dependencyError?.dependentColumns.map((col) => (
                    <div key={col.columnId} className="flex items-start gap-2">
                      <span className="text-muted-foreground text-sm font-light">–</span>
                      <div className="flex-1">
                        <div className="font-medium text-sm">{col.displayName}</div>
                        <div className="text-xs text-muted-foreground">{col.columnName}</div>
                      </div>
                    </div>
                  ))}
                </div>
              </div>
            </div>
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter className="flex gap-2 pt-4">
          <AlertDialogCancel disabled={isProcessing} className="h-10 px-4">Cancel</AlertDialogCancel>
          <button
            type="button"
            onClick={onConfirmParentOnly}
            disabled={isProcessing}
            className="inline-flex items-center justify-center rounded-md text-sm font-medium transition-colors focus-visible:outline-none disabled:pointer-events-none disabled:opacity-50 bg-primary text-primary-foreground hover:bg-primary/90 h-10 px-4"
          >
            {isProcessing ? (
              <>
                <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                Processing...
              </>
            ) : (
              "Delete Parent Only"
            )}
          </button>
          <button
            type="button"
            onClick={onConfirmCascade}
            disabled={isProcessing}
            className="inline-flex items-center justify-center rounded-md text-sm font-medium transition-colors focus-visible:outline-none disabled:pointer-events-none disabled:opacity-50 bg-destructive text-white hover:bg-destructive/90 h-10 px-4"
          >
            {isProcessing ? (
              <>
                <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                Processing...
              </>
            ) : (
              "Delete Both Parent & Child"
            )}
          </button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

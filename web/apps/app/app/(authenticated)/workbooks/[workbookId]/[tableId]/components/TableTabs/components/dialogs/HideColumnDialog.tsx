import type { TableColumn } from "@/services/types";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@repo/design-system/components/ui/alert-dialog";
import { Loader2 } from "lucide-react";

export function HideColumnDialog(props: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  column: TableColumn | null;
  isHiding: boolean;
  onConfirm: () => void;
}) {
  const { open, onOpenChange, column, isHiding, onConfirm } = props;

  const name = column?.displayName || column?.columnName || column?.name;

  return (
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Hide column</AlertDialogTitle>
          <AlertDialogDescription>
            Are you sure you want to hide <strong>{name}</strong>? You can show it again later.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel disabled={isHiding}>Cancel</AlertDialogCancel>
          <AlertDialogAction
            onClick={(e) => {
              e.preventDefault();
              onConfirm();
            }}
            disabled={isHiding}
            className="bg-primary text-primary-foreground hover:bg-primary/90"
          >
            {isHiding ? (
              <>
                <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                Hiding...
              </>
            ) : (
              "Hide column"
            )}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}


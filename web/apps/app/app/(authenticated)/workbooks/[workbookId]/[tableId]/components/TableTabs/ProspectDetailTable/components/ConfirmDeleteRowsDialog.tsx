import { deleteRowsLabel } from "@/lib/runPlan";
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

interface ConfirmDeleteRowsDialogProps {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    selectedRowCount: number;
    isDeletingRows: boolean;
    allMatching?: boolean;
    tableName?: string;
    onConfirm: () => void;
}

export const ConfirmDeleteRowsDialog = ({
    open,
    onOpenChange,
    selectedRowCount,
    isDeletingRows,
    allMatching = false,
    tableName,
    onConfirm,
}: ConfirmDeleteRowsDialogProps) => {
    const action = deleteRowsLabel(selectedRowCount);
    return (
        <AlertDialog open={open} onOpenChange={(o) => { if (!isDeletingRows) onOpenChange(o); }}>
            <AlertDialogContent>
                <AlertDialogHeader>
                    <AlertDialogTitle>{action}?</AlertDialogTitle>
                    <AlertDialogDescription>
                        Delete the {allMatching ? 'selected matching' : 'selected'} {selectedRowCount === 1 ? 'row' : 'rows'} from {tableName ?? 'this table'}. Deleted rows cannot be restored.
                    </AlertDialogDescription>
                </AlertDialogHeader>
                <AlertDialogFooter>
                    <AlertDialogCancel disabled={isDeletingRows}>Cancel</AlertDialogCancel>
                    <AlertDialogAction
                        onClick={(event) => {
                            event.preventDefault();
                            onConfirm();
                        }}
                        disabled={isDeletingRows || selectedRowCount === 0}
                        className="bg-destructive text-white hover:bg-destructive/90"
                    >
                        {isDeletingRows ? (<><Loader2 className='mr-2 h-4 w-4 animate-spin' />Deleting...</>) : action}
                    </AlertDialogAction>
                </AlertDialogFooter>
            </AlertDialogContent>
        </AlertDialog>
    );
};

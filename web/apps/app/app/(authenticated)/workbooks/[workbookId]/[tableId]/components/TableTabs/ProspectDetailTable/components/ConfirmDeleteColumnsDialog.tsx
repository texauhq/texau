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

interface ConfirmDeleteColumnsDialogProps {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    selectedCount: number;
    includesWaterfall?: boolean;
    isDeletingColumns: boolean;
    onConfirm: () => void;
}

export const ConfirmDeleteColumnsDialog = ({
    open,
    onOpenChange,
    selectedCount,
    includesWaterfall,
    isDeletingColumns,
    onConfirm,
}: ConfirmDeleteColumnsDialogProps) => {
    return (
        <AlertDialog
            open={open}
            onOpenChange={(o) => {
                if (!isDeletingColumns) {
                    onOpenChange(o);
                }
            }}
        >
            <AlertDialogContent>
                <AlertDialogHeader>
                    <AlertDialogTitle>Delete columns?</AlertDialogTitle>
                    <AlertDialogDescription>
                        Are you sure you want to delete {selectedCount}{' '}
                        {selectedCount === 1 ? 'column' : 'columns'}?{' '}
                        {includesWaterfall && 'This also deletes every column in the selected waterfalls. '}
                        You can't undo this.
                    </AlertDialogDescription>
                </AlertDialogHeader>
                <AlertDialogFooter>
                    <AlertDialogCancel disabled={isDeletingColumns}>Cancel</AlertDialogCancel>
                    <AlertDialogAction
                        onClick={event => {
                            event.preventDefault();
                            onConfirm();
                        }}
                        disabled={isDeletingColumns}
                        className='bg-destructive text-white hover:bg-destructive/90'
                    >
                        {isDeletingColumns ? (
                            <>
                                <Loader2 className='mr-2 h-4 w-4 animate-spin' />
                                Deleting...
                            </>
                        ) : (
                            `Delete ${selectedCount} ${selectedCount === 1 ? 'column' : 'columns'}`
                        )}
                    </AlertDialogAction>
                </AlertDialogFooter>
            </AlertDialogContent>
        </AlertDialog>
    );
};

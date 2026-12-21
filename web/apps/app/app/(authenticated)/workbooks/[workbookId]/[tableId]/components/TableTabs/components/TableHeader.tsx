import { NotificationBell } from "@/app/(authenticated)/components/notifications/NotificationBell";
import { Button } from "@repo/design-system/components/ui/button";
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from "@repo/design-system/components/ui/dialog";
import { Input } from "@repo/design-system/components/ui/input";
import { Textarea } from "@repo/design-system/components/ui/textarea";
import { Loader2 } from "lucide-react";
import { type FC, type ReactNode, memo, useState } from "react";
import { TableBreadcrumb } from "./TableBreadcrumb";

/** Max length for the workbook name (mirrors the workbooks page). */
const MAX_NAME_LENGTH = 15;
/** Max length for the optional workbook description (mirrors the workbooks page). */
const MAX_DESCRIPTION_LENGTH = 150;

export interface TableHeaderProps {
    /** Current table name (last breadcrumb segment). */
    tableName: string | undefined;
    /** Parent workbook id, used by the breadcrumb's workbook picker. */
    workbookId?: string;
    /** Parent workbook name (middle breadcrumb segment, editable via the pencil). */
    workbookName?: string;
    /** Parent workbook description (editable via the pencil). */
    workbookDescription?: string | null;
    /** Updates the parent workbook name and description. */
    onUpdateTable?: (name: string, description: string) => Promise<void>;
    creditsDisplay?: ReactNode;
}

const TableHeaderComponent: FC<TableHeaderProps> = ({
    tableName,
    workbookId,
    workbookName,
    workbookDescription,
    onUpdateTable,
    creditsDisplay,
}) => {
    const [isEditDialogOpen, setIsEditDialogOpen] = useState(false);
    const [editName, setEditName] = useState(workbookName || '');
    const [editDescription, setEditDescription] = useState(workbookDescription || '');
    const [isUpdating, setIsUpdating] = useState(false);

    const handleEditClick = () => {
        setEditName(workbookName || '');
        setEditDescription(workbookDescription || '');
        setIsEditDialogOpen(true);
    };

    const handleSave = async () => {
        if (!onUpdateTable || !editName.trim()) {
            return;
        }
        setIsUpdating(true);
        try {
            await onUpdateTable(editName.trim(), editDescription.trim());
            setIsEditDialogOpen(false);
        } finally {
            setIsUpdating(false);
        }
    };

    return (
        <>
            <header className='sticky top-0 z-30 flex h-16 w-full items-center justify-between border-b border-l bg-background px-4'>
                <TableBreadcrumb
                    workbookId={workbookId}
                    workbookName={workbookName}
                    tableName={tableName}
                    onEditWorkbook={onUpdateTable ? handleEditClick : undefined}
                />
                <div className="flex items-center gap-2">
                    {creditsDisplay}
                    <NotificationBell />
                </div>
            </header>

            <Dialog open={isEditDialogOpen} onOpenChange={setIsEditDialogOpen}>
                <DialogContent className="sm:max-w-[425px]">
                    <DialogHeader>
                        <DialogTitle>Edit Workbook</DialogTitle>
                        <DialogDescription>
                            Update the workbook name and description.
                        </DialogDescription>
                    </DialogHeader>
                    <div className="grid gap-4 py-4">
                        <div className="grid gap-2">
                            <label htmlFor="edit-name" className="font-medium text-sm">
                                Name
                            </label>
                            <Input
                                id="edit-name"
                                value={editName}
                                maxLength={MAX_NAME_LENGTH}
                                onChange={(e) => setEditName(e.target.value.slice(0, MAX_NAME_LENGTH))}
                                placeholder="Enter workbook name"
                            />
                            <div className="flex justify-end">
                                <span className="text-muted-foreground text-xs">{editName.length}/{MAX_NAME_LENGTH}</span>
                            </div>
                        </div>
                        <div className="grid gap-2">
                            <label htmlFor="edit-description" className="font-medium text-sm">
                                Description
                            </label>
                            <Textarea
                                id="edit-description"
                                value={editDescription}
                                maxLength={MAX_DESCRIPTION_LENGTH}
                                onChange={(e) => setEditDescription(e.target.value.slice(0, MAX_DESCRIPTION_LENGTH))}
                                placeholder="Enter workbook description"
                                rows={3}
                            />
                            <div className="flex justify-end">
                                <span className="text-muted-foreground text-xs">{editDescription.length}/{MAX_DESCRIPTION_LENGTH}</span>
                            </div>
                        </div>
                    </div>
                    <DialogFooter>
                        <Button
                            variant="outline"
                            onClick={() => setIsEditDialogOpen(false)}
                            disabled={isUpdating}
                        >
                            Cancel
                        </Button>
                        <Button
                            onClick={handleSave}
                            disabled={isUpdating || !editName.trim()}
                        >
                            {isUpdating ? (
                                <>
                                    <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                                    Saving...
                                </>
                            ) : (
                                'Save changes'
                            )}
                        </Button>
                    </DialogFooter>
                </DialogContent>
            </Dialog>
        </>
    );
};

export const TableHeader = memo(TableHeaderComponent);

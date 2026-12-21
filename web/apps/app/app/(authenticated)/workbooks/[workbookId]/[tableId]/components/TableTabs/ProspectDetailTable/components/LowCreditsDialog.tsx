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
import { Button } from "@repo/design-system/components/ui/button";
import Link from "next/link";
import { ASK_OWNER_FOR_CREDITS, CREDITS_EXIT_LINK } from "@/billing/creditsExit";
import { useCreditsExit } from "@/billing/useCreditsExit";

interface LowCreditsDialogInfo {
    estimatedCost: number;
    availableCredits: number;
    rowCount: number;
    perRowEstimate: number;
}

interface LowCreditsDialogProps {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    lowCreditsDialogInfo: LowCreditsDialogInfo | null;
    onConfirmPartialRun: () => void;
}

export const LowCreditsDialog = ({
    open,
    onOpenChange,
    lowCreditsDialogInfo,
    onConfirmPartialRun,
}: LowCreditsDialogProps) => {
    const exit = useCreditsExit();
    return (
        <AlertDialog open={open} onOpenChange={onOpenChange}>
            <AlertDialogContent>
                <AlertDialogHeader>
                    <AlertDialogTitle>Running low on credits</AlertDialogTitle>
                    <AlertDialogDescription>
                        This run is estimated to use ~{lowCreditsDialogInfo?.estimatedCost ?? 0} credits for{' '}
                        {lowCreditsDialogInfo?.rowCount ?? 0} rows
                        {lowCreditsDialogInfo?.perRowEstimate != null
                            ? ` (${lowCreditsDialogInfo.perRowEstimate} credits/row)`
                            : ''}
                        , but you only have {lowCreditsDialogInfo?.availableCredits ?? 0} credits available. If you continue,
                        we'll do a partial run and process as many rows as your credits allow.
                    </AlertDialogDescription>
                    {exit === 'ask_owner' ? <p className="text-sm">{ASK_OWNER_FOR_CREDITS}</p> : null}
                </AlertDialogHeader>
                <AlertDialogFooter>
                    <AlertDialogCancel>Cancel</AlertDialogCancel>
                    {exit && exit !== 'ask_owner' && (
                        <Button asChild variant="outline">
                            <Link href={CREDITS_EXIT_LINK[exit].href} onClick={() => onOpenChange(false)}>
                                {CREDITS_EXIT_LINK[exit].label}
                            </Link>
                        </Button>
                    )}
                    <AlertDialogAction onClick={onConfirmPartialRun}>Run Anyway</AlertDialogAction>
                </AlertDialogFooter>
            </AlertDialogContent>
        </AlertDialog>
    );
};

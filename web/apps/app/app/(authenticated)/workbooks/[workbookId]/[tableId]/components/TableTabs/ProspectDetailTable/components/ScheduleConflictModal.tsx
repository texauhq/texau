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
import { Calendar, Clock } from "lucide-react";
import { cronFields } from "@/utils/cronUtils";

/**
 * Scenario types for schedule conflict handling
 */
export type ScheduleConflictScenario =
    | "once-full-table"
    | "once-partial-run"
    | "recurring-any-run";

interface ScheduleConflictModalProps {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    scenario: ScheduleConflictScenario;
    scheduleDetails: {
        scheduledAt?: string;
        nextExecutionAt?: string;
        cronExpression?: string;
        interval?: string;
    };
    onRunNow: () => void;
    onRunNowAndCancelSchedule?: () => void;
    onCancelRun?: () => void;
}

/**
 * Format a date/time for display in user's local timezone
 */
const formatDateTime = (isoString: string): string => {
    const date = new Date(isoString);
    return date.toLocaleString("en-US", {
        weekday: "long",
        year: "numeric",
        month: "long",
        day: "numeric",
        hour: "numeric",
        minute: "2-digit",
        hour12: true,
    });
};

/**
 * Extract interval from cron expression for display
 */
const formatInterval = (cronExpression: string): string => {
    // Simple parsing of common cron patterns
    // Format: "0 */2 * * *" means every 2 hours
    const parts = cronFields(cronExpression);
    if (parts.length < 5) return cronExpression;

    const [, hourPart] = parts;
    // Check if it's an interval pattern (e.g., "*/2" for every 2 hours)
    const intervalMatch = hourPart.match(/\*\/(\d+)/);
    if (intervalMatch) {
        const hours = parseInt(intervalMatch[1], 10);
        return `every ${hours} hour${hours > 1 ? 's' : ''}`;
    }

    return cronExpression;
};

export const ScheduleConflictModal = ({
    open,
    onOpenChange,
    scenario,
    scheduleDetails,
    onRunNow,
    onRunNowAndCancelSchedule,
    onCancelRun,  // Renamed from onCancelSchedule for clarity - cancels the run and closes modal
}: ScheduleConflictModalProps) => {
    const scheduledTime = scheduleDetails.scheduledAt
        ? formatDateTime(scheduleDetails.scheduledAt)
        : (scheduleDetails.nextExecutionAt ? formatDateTime(scheduleDetails.nextExecutionAt) : '');

    // For recurring schedules, we already have the formatted interval from cronExpression
    // No need to store it separately in the modal
    const interval = scheduleDetails.cronExpression
        ? formatInterval(scheduleDetails.cronExpression)
        : '';

    const getModalContent = () => {
        switch (scenario) {
            case "once-full-table":
                return {
                    title: "This table is already scheduled",
                    description: (
                        <>
                            This table is scheduled to run on <strong>{scheduledTime}</strong>.
                            {" "}
                            If you run it now, your scheduled run will be <strong>permanently cancelled</strong>.
                        </>
                    ),
                    primaryAction: "Run Now & Cancel Schedule",
                    primaryActionVariant: "destructive" as const,
                    secondaryAction: "Wait for Schedule",
                };
            case "once-partial-run":
                return {
                    title: "Your table also has a scheduled run",
                    description: (
                        <>
                            This table is scheduled to run on <strong>{scheduledTime}</strong>.
                            {" "}
                            When that time arrives, all rows will run again. Do you still want to run selected rows now?
                        </>
                    ),
                    primaryAction: "Run Now",
                    primaryActionVariant: "default" as const,
                    secondaryAction: "Cancel",
                };
            case "recurring-any-run":
                return {
                    title: "Your table has a recurring schedule",
                    description: (
                        <>
                            This table is set to run <strong>{interval}</strong>. When the next scheduled time arrives,
                            {" "}
                            it will run all rows again automatically. Do you want to run now?
                        </>
                    ),
                    primaryAction: "Run Now",
                    primaryActionVariant: "default" as const,
                    secondaryAction: "Cancel",
                };
            default:
                return {
                    title: "Schedule Conflict",
                    description: "This table has an active schedule.",
                    primaryAction: "Run Now",
                    primaryActionVariant: "default" as const,
                    secondaryAction: "Cancel",
                };
        }
    };

    const modalContent = getModalContent();

    const handlePrimaryAction = () => {
        if (scenario === "once-full-table" && onRunNowAndCancelSchedule) {
            onRunNowAndCancelSchedule();
        } else {
            onRunNow();
        }
    };

    return (
        <AlertDialog open={open} onOpenChange={onOpenChange}>
            <AlertDialogContent>
                <AlertDialogHeader>
                    <div className="flex items-center gap-2 mb-2">
                        {scenario === "once-full-table" || scenario === "once-partial-run" ? (
                            <Calendar className="h-5 w-5 text-primary" />
                        ) : (
                            <Clock className="h-5 w-5 text-primary" />
                        )}
                        <AlertDialogTitle className="text-base font-semibold">
                            {modalContent.title}
                        </AlertDialogTitle>
                    </div>
                    <AlertDialogDescription className="text-sm">
                        {modalContent.description}
                    </AlertDialogDescription>
                </AlertDialogHeader>
                <AlertDialogFooter>
                    <AlertDialogCancel
                        onClick={() => {
                            if (scenario === "once-full-table" && onCancelRun) {
                                onCancelRun();
                            }
                            onOpenChange(false);
                        }}
                    >
                        {modalContent.secondaryAction}
                    </AlertDialogCancel>
                    <AlertDialogAction
                        onClick={handlePrimaryAction}
                        className={
                            modalContent.primaryActionVariant === "destructive"
                                ? "bg-destructive text-white hover:bg-destructive/90"
                                : ""
                        }
                    >
                        {modalContent.primaryAction}
                    </AlertDialogAction>
                </AlertDialogFooter>
            </AlertDialogContent>
        </AlertDialog>
    );
};

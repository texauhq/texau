import { useCallback, useState } from "react";
import type { Schedule } from "@/services/schedulersApi";
import { cronFields } from "@/utils/cronUtils";
import { type ScheduleConflictScenario } from "../components/ScheduleConflictModal";

export interface ScheduleConflictState {
    hasConflict: boolean;
    scenario: ScheduleConflictScenario | null;
    scheduleDetails: {
        scheduledAt?: string;
        nextExecutionAt?: string;
        cronExpression?: string;
        interval?: string;
    } | null;
}

export interface ScheduleConflictOptions {
    /**
     * Trigger method: 'run-table' for Actions → Run Table
     * 'run-rows' for Actions → Run X rows or play button
     * 'run-column' for column runs (excluded from conflict check)
     * 'run-cell' for cell runs (excluded from conflict check)
     */
    triggerMethod: 'run-table' | 'run-rows' | 'run-column' | 'run-cell';
    /**
     * Number of selected rows for this run
     */
    selectedRowCount: number;
    /**
     * Total number of rows in the table
     */
    totalRowCount: number;
}

/**
 * Hook to detect schedule conflicts and determine the appropriate scenario
 *
 * Rules:
 * - Only check for conflicts on bulk row runs (run-table and run-rows)
 * - Exclude column and cell runs from conflict checking
 * - Scenario 1: Schedule Once + Full Table Run → Cancellation warning
 * - Scenario 2: Schedule Once + Partial Run → Info warning
 * - Scenario 3: Recurring Schedule + Any Run → Info warning
 *
 * Full Table Run Definition:
 * - triggerMethod is 'run-table' OR
 * - triggerMethod is 'run-rows' AND selectedRowCount === totalRowCount
 *   (all rows selected, regardless of how - checkbox or manual)
 *
 * Partial Run Definition:
 * - triggerMethod is 'run-rows' AND selectedRowCount < totalRowCount
 *   (not all rows are selected)
 */
export function useScheduleConflict(currentSchedule: Schedule | null, tableRowCount?: number) {
    const [conflictState, setConflictState] = useState<ScheduleConflictState>({
        hasConflict: false,
        scenario: null,
        scheduleDetails: null,
    });

    const [pendingRun, setPendingRun] = useState<{
        triggerMethod: ScheduleConflictOptions['triggerMethod'];
        selectedRowCount: number;
        onExecute: () => void;
    } | null>(null);

    /**
     * Check if a run should trigger a schedule conflict modal
     */
    const checkConflict = useCallback((options: ScheduleConflictOptions) => {
        const { triggerMethod, selectedRowCount, totalRowCount: userTotalRowCount } = options;

        // Exclude column and cell runs from conflict checking
        if (triggerMethod === 'run-column' || triggerMethod === 'run-cell') {
            return { shouldShowModal: false };
        }

        // No schedule exists, no conflict
        if (!currentSchedule) {
            return { shouldShowModal: false };
        }

        // Schedule is not active (inactive, completed, paused, failed)
        if (currentSchedule.status !== 'active') {
            return { shouldShowModal: false };
        }

        const total = userTotalRowCount ?? tableRowCount ?? 0;

        // Determine if this is a full table run or partial run
        // A full table run is when:
        // 1. triggerMethod is 'run-table', OR
        // 2. triggerMethod is 'run-rows' AND selectedRowCount === total
        //    (all rows selected, regardless of how - checkbox or manual)
        const isFullTableRun =
            triggerMethod === 'run-table' ||
            (triggerMethod === 'run-rows' && selectedRowCount === total);

        // Determine scenario based on schedule type and run scope
        let scenario: ScheduleConflictScenario | null = null;
        let scheduleDetails: ScheduleConflictState['scheduleDetails'] = null;

        if (currentSchedule.mode === 'once') {
            if (isFullTableRun) {
                // Scenario 1: Schedule Once + Full Table Run
                scenario = 'once-full-table';
                scheduleDetails = {
                    scheduledAt: currentSchedule.scheduledAt,
                    nextExecutionAt: currentSchedule.nextExecutionAt,
                };
            } else {
                // Scenario 2: Schedule Once + Partial Run
                scenario = 'once-partial-run';
                scheduleDetails = {
                    scheduledAt: currentSchedule.scheduledAt,
                    nextExecutionAt: currentSchedule.nextExecutionAt,
                };
            }
        } else {
            // Schedule is recurring (interval)
            // Scenario 3: Recurring Schedule + Any Run
            scenario = 'recurring-any-run';
            scheduleDetails = {
                interval: currentSchedule.cronExpression
                    ? formatInterval(currentSchedule.cronExpression)
                    : undefined,
                nextExecutionAt: currentSchedule.nextExecutionAt,
            };
        }

        return {
            shouldShowModal: true,
            scenario,
            scheduleDetails,
            isFullTableRun,
        };
    }, [currentSchedule, tableRowCount]);

    /**
     * Prepare to run with conflict check
     * If there's a conflict, this will show the modal
     * If no conflict, this will execute immediately
     */
    const prepareRun = useCallback((options: ScheduleConflictOptions, onExecute: () => void) => {
        const { shouldShowModal, scenario, scheduleDetails, isFullTableRun } = checkConflict(options);

        if (shouldShowModal && scenario && scheduleDetails) {
            // Show conflict modal
            setConflictState({
                hasConflict: true,
                scenario,
                scheduleDetails,
            });
            setPendingRun({
                triggerMethod: options.triggerMethod,
                selectedRowCount: options.selectedRowCount,
                onExecute,
            });
        } else {
            // No conflict, execute immediately
            onExecute();
        }
    }, [checkConflict]);

    /**
     * Handle user clicking "Run Now" or "Run Now & Cancel Schedule"
     */
    const handleRunNow = useCallback(async () => {
        setConflictState({
            hasConflict: false,
            scenario: null,
            scheduleDetails: null,
        });

        try {
            await pendingRun?.onExecute();
        } catch (error) {
            console.error('Failed to execute run:', error);
        } finally {
            setPendingRun(null);
        }
    }, [pendingRun]);

    /**
     * Handle user clicking "Keep Schedule" (cancel run)
     */
    const handleCancelRun = useCallback(() => {
        setConflictState({
            hasConflict: false,
            scenario: null,
            scheduleDetails: null,
        });
        setPendingRun(null);
    }, []);

    /**
     * Close the modal without taking any action
     */
    const handleCloseModal = useCallback(() => {
        setConflictState({
            hasConflict: false,
            scenario: null,
            scheduleDetails: null,
        });
        setPendingRun(null);
    }, []);

    return {
        conflictState,
        prepareRun,
        handleRunNow,
        handleCancelRun,
        handleCloseModal,
    };
}

/**
 * Helper function to format interval from cron expression
 */
function formatInterval(cronExpression: string): string {
    const parts = cronFields(cronExpression);
    if (parts.length < 5) return cronExpression;

    const [, hourPart] = parts;
    const intervalMatch = hourPart.match(/\*\/(\d+)/);
    if (intervalMatch) {
        const hours = parseInt(intervalMatch[1], 10);
        return `every ${hours} hour${hours > 1 ? 's' : ''}`;
    }

    return cronExpression;
}

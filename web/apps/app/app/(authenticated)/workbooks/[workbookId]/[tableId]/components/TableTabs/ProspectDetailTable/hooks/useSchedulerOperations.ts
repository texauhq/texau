import { useCallback, useEffect, useState } from "react";
import type { Schedule } from "@/services/schedulersApi";
import { handleError, toast } from "@repo/design-system/lib/utils";
import * as Sentry from "@sentry/nextjs";

export function useSchedulerOperations(args: {
    isAuthReady: boolean;
    tableId: string | null;
    getSchedulesByTableId: (tableId: string) => Promise<Schedule[]>;
    getSchedule: (scheduleId: string) => Promise<{ data: Schedule }>;
}) {
    const { isAuthReady, tableId, getSchedulesByTableId, getSchedule } = args;

    const [isSchedulerModalOpen, setIsSchedulerModalOpen] = useState(false);
    const [hasExistingSchedule, setHasExistingSchedule] = useState(false);
    const [isScheduleSidebarOpen, setIsScheduleSidebarOpen] = useState(false);
    const [currentSchedule, setCurrentSchedule] = useState<Schedule | null>(null);
    const [isEditScheduleModalOpen, setIsEditScheduleModalOpen] = useState(false);
    const [scheduleToEdit, setScheduleToEdit] = useState<Schedule | null>(null);

    useEffect(() => {
        const checkExistingSchedules = async () => {
            if (!isAuthReady || !tableId) return;
            try {
                const schedules = await getSchedulesByTableId(tableId);
                setHasExistingSchedule(schedules.length > 0);
                setCurrentSchedule(schedules[0] || null);
            } catch (error) {
                Sentry.captureException(error);
            }
        };
        checkExistingSchedules();
    }, [tableId, isAuthReady, getSchedulesByTableId]);

    const handleSetupScheduler = useCallback(() => {
        setIsSchedulerModalOpen(true);
    }, []);

    const handleViewSchedule = useCallback(async () => {
        if (!tableId) return;
        try {
            let schedule: Schedule;

            if (currentSchedule) {
                const response = await getSchedule(currentSchedule.id);
                schedule = response.data;
            } else {
                const schedules = await getSchedulesByTableId(tableId);
                if (schedules.length === 0) {
                    toast.error('No schedule found for this table');
                    return;
                }
                schedule = schedules[0];
            }

            setCurrentSchedule(schedule);
            setIsScheduleSidebarOpen(true);
        } catch (error) {
            handleError(error);
        }
    }, [currentSchedule, getSchedule, getSchedulesByTableId, tableId]);

    const handleEditSchedule = useCallback(async () => {
        if (!currentSchedule) return;

        try {
            const response = await getSchedule(currentSchedule.id);
            const apiSchedule = response.data;

            setScheduleToEdit(apiSchedule);
            setIsEditScheduleModalOpen(true);
            setIsScheduleSidebarOpen(false);
        } catch (error) {
            handleError(error);
        }
    }, [currentSchedule, getSchedule]);

    return {
        isSchedulerModalOpen,
        setIsSchedulerModalOpen,
        hasExistingSchedule,
        setHasExistingSchedule,
        isScheduleSidebarOpen,
        setIsScheduleSidebarOpen,
        currentSchedule,
        setCurrentSchedule,
        isEditScheduleModalOpen,
        setIsEditScheduleModalOpen,
        scheduleToEdit,
        setScheduleToEdit,
        handleSetupScheduler,
        handleViewSchedule,
        handleEditSchedule,
    };
}


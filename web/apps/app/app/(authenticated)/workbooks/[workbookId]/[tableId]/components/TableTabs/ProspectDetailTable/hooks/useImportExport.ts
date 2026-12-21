import { useCallback, useRef, useState } from "react";
import { handleError, toast } from "@repo/design-system/lib/utils";
import type { FilterCondition } from "@/components/FilterBuilder";
import { usePolling } from "../../hooks/usePolling";

const maxExportAttempts = 60;

type ExportStatus =
    | {
        status?: string;
        downloadUrl?: string | null;
        errorMessage?: string | null;
        totalRecordsInViewCount?: number;
        recordsExportedCount?: number;
    }
    | undefined
    | null;

export function useImportExport(args: {
    isAuthReady: boolean;
    tableId: string | null;
    filterConditions: FilterCondition[];
    filterOperator: 'and' | 'or';
    transformFilterToApiFormat: (conditions: FilterCondition[], operator: 'and' | 'or') => any;
    createExport: (tableId: string, body?: any) => Promise<{ id: string }>;
    getExportStatus: (exportId: string) => Promise<ExportStatus>;
    onExported?: () => void;
}) {
    const {
        isAuthReady,
        tableId,
        filterConditions,
        filterOperator,
        transformFilterToApiFormat,
        createExport,
        getExportStatus,
        onExported,
    } = args;

    const [isImportModalOpen, setIsImportModalOpen] = useState(false);

    const [csvExportProgress, setCsvExportProgress] = useState<number | null>(null);
    const csvExportIdRef = useRef<string | null>(null);

    const { start: startCsvExportPolling, stop: stopCsvExportPolling, isPolling: isCsvExporting } = usePolling(
        useCallback(async (attempt: number) => {
            const finish = (error?: string) => {
                csvExportIdRef.current = null;
                setCsvExportProgress(null);
                if (error) toast.error(error);
                return false;
            };
            const exportId = csvExportIdRef.current;
            if (!exportId || !isAuthReady) return finish('Check your sign-in and start a new export.');

            let result: ExportStatus;
            try {
                result = await getExportStatus(exportId);
            } catch (error) {
                const status = (error as { status?: number } | null)?.status;
                if (status === 401 || status === 403 || status === 404 || status === 410) {
                    return finish('Export unavailable. Check your table access and start a new export.');
                }
            }

            if (result?.status === 'EXPIRED') return finish('This export expired. Start a new export.');
            if (result?.status === 'FAILED') return finish(result.errorMessage || 'CSV export failed. Please try again.');

            if ((result?.status === 'COMPLETED' || result?.status === 'FINISHED') && result.downloadUrl) {
                const link = document.createElement('a');
                link.href = result.downloadUrl;
                link.download = '';
                document.body.appendChild(link);
                link.click();
                link.remove();
                toast.success('CSV exported successfully!');
                onExported?.();
                return finish();
            }

            if (attempt >= maxExportAttempts) {
                return finish('CSV export timed out. Try again or filter the table into smaller batches.');
            }
            const total = result?.totalRecordsInViewCount ?? 0;
            if (total > 0) {
                setCsvExportProgress(Math.floor(((result?.recordsExportedCount ?? 0) / total) * 100));
            }
            return true;
        }, [isAuthReady, getExportStatus, onExported]),
        { interval: 3000, maxAttempts: maxExportAttempts }
    );

    const handleImportFromCsv = useCallback(() => {
        setIsImportModalOpen(true);
    }, []);

    const handleExportCsv = useCallback(async () => {
        if (!isAuthReady || !tableId) return;
        try {
            const filter = transformFilterToApiFormat(filterConditions, filterOperator);
            const exportJob = await createExport(tableId, filter ? { filter } : undefined);
            csvExportIdRef.current = exportJob.id;
            setCsvExportProgress(0);
            toast.info('CSV export started. Do not refresh or go back.', { duration: 5000 });

            startCsvExportPolling();
        } catch (error) {
            stopCsvExportPolling();
            handleError(error);
        }
    }, [
        isAuthReady,
        tableId,
        createExport,
        filterConditions,
        filterOperator,
        transformFilterToApiFormat,
        startCsvExportPolling,
        stopCsvExportPolling,
    ]);

    return {
        isImportModalOpen,
        setIsImportModalOpen,
        handleImportFromCsv,

        isCsvExporting,
        csvExportProgress,
        handleExportCsv,
    };
}


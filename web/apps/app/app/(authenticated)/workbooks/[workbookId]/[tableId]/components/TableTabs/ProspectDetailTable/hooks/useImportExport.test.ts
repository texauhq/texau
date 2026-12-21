import { act, cleanup, renderHook } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { useImportExport } from './useImportExport';

const toast = vi.hoisted(() => ({ error: vi.fn(), info: vi.fn(), success: vi.fn() }));
vi.mock('@repo/design-system/lib/utils', () => ({ toast, handleError: vi.fn() }));

afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.clearAllMocks();
});

test.each([
    ['expired', async () => ({ status: 'EXPIRED' }), 1],
    ['missing', async () => { throw { status: 404 }; }, 1],
    ['pending', async () => ({ status: 'PENDING' }), 60],
    ['network failure', async () => { throw { status: 0 }; }, 60],
] as const)('a %s export stops polling, reports once and allows retry', async (_, poll, attempts) => {
    vi.useFakeTimers();
    const getExportStatus = vi.fn(poll);
    const createExport = vi.fn(async () => ({ id: 'job' }));
    const filter = { advancedFilter: { conditions: [{ columnId: 'company' }] } };
    const { result } = renderHook(() => useImportExport({
        tableId: 'table', isAuthReady: true, createExport, getExportStatus,
        filterConditions: [], filterOperator: 'and', transformFilterToApiFormat: () => filter,
    }));
    await act(async () => { await result.current.handleExportCsv(); });
    expect(createExport).toHaveBeenCalledWith('table', { filter });
    expect(result.current.isCsvExporting).toBe(true);
    await act(async () => { await vi.advanceTimersByTimeAsync(attempts * 3000); });
    expect(result.current.isCsvExporting).toBe(false);
    expect(result.current.csvExportProgress).toBeNull();
    await act(async () => { await vi.advanceTimersByTimeAsync(6000); });
    expect(getExportStatus).toHaveBeenCalledTimes(attempts);
    expect(toast.error).toHaveBeenCalledTimes(1);
    await act(async () => { await result.current.handleExportCsv(); });
    expect(result.current.isCsvExporting).toBe(true);
});

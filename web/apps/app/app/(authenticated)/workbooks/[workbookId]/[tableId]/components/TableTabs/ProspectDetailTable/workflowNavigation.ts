import type { GridApi } from 'ag-grid-community';
import { useCallback, useLayoutEffect, useRef, useState, type PointerEvent } from 'react';
import type { WorkflowMapProps } from '@/components/workflow-map/WorkflowMap';
import type { TableColumn } from '@/services/types';
import { getWorkflowSettingsAction, type WorkflowSettingsAction } from '../hooks/useAgColumnDefs';

interface WorkflowNavigationOptions {
    enabled: boolean;
    tableId: string;
    columns: readonly TableColumn[];
    canEditCells: boolean;
    canEditWebhook: boolean;
    scrollColumnIntoView: (columnId: string) => void;
    prepareGridColumn: (columnId: string) => boolean;
    openSettings: (columnId: string, action: WorkflowSettingsAction) => void;
    notifyHiddenColumn: () => void;
    notifyUnavailableColumn: () => void;
    hasEditingGridCell?: () => boolean;
    notifyInlineEdit?: () => void;
}

/** Reveal display groups for a grid column without changing its saved visibility. */
export function prepareWorkflowColumn(
    api: Pick<GridApi, 'getColumn' | 'getAllDisplayedColumns' | 'setColumnGroupOpened'> | null,
    columnId: string,
): boolean {
    const column = api?.getColumn(columnId);
    if (!api || !column?.isVisible()) return false;
    const displayed = () => api.getAllDisplayedColumns().includes(column);
    if (displayed()) return true;

    // A collapsed group has no displayed column parent for some leaves.
    // The original column tree retains their parent chain.
    let child: Pick<typeof column, 'getColumnGroupShow'> = column;
    const changes: { groupId: string; expanded: boolean }[] = [];
    let parent = column.getOriginalParent();
    while (parent) {
        if (!parent.isPadding()) {
            const show = child.getColumnGroupShow();
            if (show && parent.isExpandable() && parent.isExpanded() !== (show === 'open')) {
                changes.push({ groupId: parent.getGroupId(), expanded: show === 'open' });
            }
            child = parent;
        }
        parent = parent.getOriginalParent();
    }
    for (const { groupId, expanded } of changes.reverse()) {
        api.setColumnGroupOpened(groupId, expanded);
    }
    return displayed();
}

export function useWorkflowNavigation({
    enabled, tableId, columns, canEditCells, canEditWebhook,
    scrollColumnIntoView, openSettings, notifyHiddenColumn, prepareGridColumn, notifyUnavailableColumn,
    hasEditingGridCell, notifyInlineEdit,
}: WorkflowNavigationOptions) {
    const [session, setSession] = useState<{ tableId: string; open: boolean; initialColumnId?: string }>();
    const gridRef = useRef<HTMLDivElement>(null);
    const mapRef = useRef<HTMLDivElement>(null);
    const workflowTabRef = useRef<HTMLButtonElement>(null);
    const opener = useRef<HTMLElement | null>(null);
    const restoreFocus = useRef(false);
    const active = enabled && session?.tableId === tableId && session.open;

    useLayoutEffect(() => {
        if (session?.open && (!enabled || session.tableId !== tableId)) {
            setSession({ tableId, open: false });
        }
        if (!active && restoreFocus.current) {
            restoreFocus.current = false;
            const target = opener.current?.isConnected ? opener.current : workflowTabRef.current ?? gridRef.current?.querySelector<HTMLElement>('[data-workflow-opener]');
            target?.focus({ preventScroll: true });
        }
    }, [active, enabled, session, tableId]);

    useLayoutEffect(() => {
        if (!active) return;
        const frame = requestAnimationFrame(() => {
            const map = mapRef.current;
            if (map && !map.contains(document.activeElement)) map.focus({ preventScroll: true });
        });
        return () => cancelAnimationFrame(frame);
    }, [active]);

    const findColumn = useCallback((id: string) => columns.find(column => column.id === id), [columns]);
    const settingsFor = (id: string) => {
        const column = findColumn(id);
        return canEditCells && column ? getWorkflowSettingsAction(column, canEditWebhook) : undefined;
    };
    const close = (returnFocus = true) => {
        restoreFocus.current = returnFocus;
        setSession({ tableId, open: false });
    };
    const hasInlineEdit = useCallback(() => {
        const editor = document.activeElement;
        return Boolean(hasEditingGridCell?.() ||
            (editor?.matches('[data-workflow-inline-edit]') && gridRef.current?.contains(editor)));
    }, [hasEditingGridCell]);

    function preserveInlineEdit(event: PointerEvent<HTMLButtonElement>) {
        // The button would otherwise take focus before click and commit the edit on blur.
        if (event.button === 0 && hasInlineEdit()) event.preventDefault();
    }

    const openWorkflow = useCallback((initialColumnId?: string) => {
        if (!enabled || (initialColumnId && !findColumn(initialColumnId))) return;
        if (hasInlineEdit()) {
            notifyInlineEdit?.();
            return;
        }
        const grid = gridRef.current;
        opener.current = initialColumnId
            ? grid?.querySelector<HTMLElement>(`.ag-header-cell[col-id="${CSS.escape(initialColumnId)}"] [aria-label^="Column options"]`) ?? null
            : workflowTabRef.current ?? grid?.querySelector<HTMLElement>('[data-workflow-opener]') ?? null;
        setSession({ tableId, open: true, initialColumnId });
    }, [enabled, findColumn, hasInlineEdit, notifyInlineEdit, tableId]);

    const mapProps: WorkflowMapProps | null = session ? {
        open: active,
        columns,
        tableId,
        initialColumnId: active ? session.initialColumnId : undefined,
        isColumnVisible: id => {
            const column = findColumn(id);
            return Boolean(column && column.isVisible !== false);
        },
        canOpenSettings: id => Boolean(settingsFor(id)),
        onClose: () => close(),
        onShowColumn: id => {
            const column = findColumn(id);
            if (column?.isVisible === false) {
                notifyHiddenColumn();
                return;
            }
            if (!column || !prepareGridColumn(id)) {
                notifyUnavailableColumn();
                return;
            }
            close();
            scrollColumnIntoView(id);
        },
        onOpenSettings: id => {
            const action = settingsFor(id);
            if (!action) return;
            setSession({ tableId, open: false });
            openSettings(id, action);
        },
    } : null;

    return { active, gridProps: { ref: gridRef, inert: active }, mapRef, mapProps, workflowTabRef, openWorkflow, closeWorkflow: close, preserveInlineEdit };
}

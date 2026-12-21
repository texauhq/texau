import type { DeleteColumnDependencyError, DeleteMode, TableColumn } from "@/services/types";
import { toast } from "@repo/design-system/components/ui/sonner";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

type CreateColumnFn = (
  tableId: string,
  newColumn: {
    columnName: string;
    displayName: string;
    dataType: string;
    columnType: string;
    columnOrder: number;
  }
) => Promise<{ data?: TableColumn } | undefined>;

type DeleteColumnFn = (tableId: string, columnId: string, mode?: DeleteMode) => Promise<unknown>;
type DeleteWaterfallGroupFn = (tableId: string, waterfallGroupId: string, force?: boolean) => Promise<unknown>;
type UpdateColumnFn = (tableId: string, columnId: string, patch: Partial<TableColumn>) => Promise<unknown>;

function getColumnTypeFromDataType(dataType: string): string {
  if (dataType === "message") return "processor";
  return "static";
}

export function useColumnMutations(args: {
  tableId: string;
  apiColumns: TableColumn[];
  isAuthReady: boolean;
  createColumn: CreateColumnFn;
  deleteColumnApi: DeleteColumnFn;
  deleteWaterfallGroup: DeleteWaterfallGroupFn;
  updateColumn: UpdateColumnFn;
  onColumnsRefetch?: () => void;
  _onColumnsChange?: (columns: TableColumn[]) => void;
}) {
  const {
    tableId,
    apiColumns,
    isAuthReady,
    createColumn,
    deleteColumnApi,
    deleteWaterfallGroup,
    updateColumn,
    onColumnsRefetch,
    _onColumnsChange,
  } = args;

  const [pendingColumnNames, setPendingColumnNames] = useState<string[]>([]);

  const [isDeleteColumnModalOpen, setIsDeleteColumnModalOpen] = useState(false);
  const [columnToDelete, setColumnToDelete] = useState<TableColumn | null>(null);
  const columnToDeleteRef = useRef<TableColumn | null>(null);
  const [isDependencyModalOpen, setIsDependencyModalOpen] = useState(false);
  const [dependencyError, setDependencyError] = useState<DeleteColumnDependencyError | null>(null);
  const [processingMode, setProcessingMode] = useState<DeleteMode | null>(null);
  const [isWaterfallDependencyModalOpen, setIsWaterfallDependencyModalOpen] = useState(false);
  const [waterfallDependencyError, setWaterfallDependencyError] = useState<DeleteColumnDependencyError | null>(null);
  const [isForceDeleting, setIsForceDeleting] = useState(false);
  const [isDeleting, setIsDeleting] = useState(false);
  const [isStaticDependencyModalOpen, setIsStaticDependencyModalOpen] = useState(false);
  const [staticDependencyError, setStaticDependencyError] = useState<DeleteColumnDependencyError | null>(null);

  const [isHideColumnModalOpen, setIsHideColumnModalOpen] = useState(false);
  const [columnToHide, setColumnToHide] = useState<TableColumn | null>(null);
  const [isHidingColumn, setIsHidingColumn] = useState(false);

  const generateColumnName = useCallback(
    (baseName = "New column"): string => {
      const existingNames = [
        ...apiColumns
          .map((col) => col.displayName || col.columnName || col.name)
          .filter((name): name is string => !!name),
        ...pendingColumnNames,
      ];

      if (!existingNames.includes(baseName)) {
        return baseName;
      }

      let counter = 1;
      while (existingNames.includes(`${baseName} ${counter}`)) {
        counter++;
      }

      return `${baseName} ${counter}`;
    },
    [apiColumns, pendingColumnNames]
  );

  /**
   * Clear pending names that have appeared in latest apiColumns
   */
  useEffect(() => {
    if (!pendingColumnNames.length) {
      return;
    }
    const currentNames = new Set(
      apiColumns.map((col) => col.columnName || col.name).filter(Boolean) as string[]
    );
    setPendingColumnNames((prev) => {
      const filtered = prev.filter((name) => !currentNames.has(name));
      if (filtered.length === prev.length) {
        return prev;
      }
      return filtered;
    });
  }, [apiColumns, pendingColumnNames]);

  /**
   * Calculate next columnOrder, honoring insert left/right intents
   */
  const calculateColumnOrder = useCallback(
    (referenceColumnId?: string | null, parentAction?: string): number => {
      if (apiColumns.length === 0) {
        return 1;
      }

      const sortedOrders = apiColumns
        .map((col) => col.columnOrder)
        .filter((order): order is number => typeof order === "number")
        .sort((a, b) => b - a);

      const latestOrder = sortedOrders.length > 0 ? sortedOrders[0] : 0;

      if (!referenceColumnId) {
        return latestOrder + 1;
      }

      const referenceColumn = apiColumns.find((col) => col.id === referenceColumnId);
      if (!referenceColumn || typeof referenceColumn.columnOrder !== "number") {
        return latestOrder + 1;
      }

      if (parentAction === "insertColumnLeft") {
        return referenceColumn.columnOrder;
      }

      if (parentAction === "insertColumnRight") {
        return referenceColumn.columnOrder + 1;
      }

      return latestOrder + 1;
    },
    [apiColumns]
  );

  const createColumnHandler = useCallback(
    async (type: string, referenceColumnId?: string | null, parentAction?: string) => {
      if (!isAuthReady || !tableId) {
        console.error("Cannot create column: auth not ready or tableId missing");
        return null;
      }

      const columnName = generateColumnName();
      try {
        setPendingColumnNames((prev) => Array.from(new Set([...prev, columnName])));
        const columnOrder = calculateColumnOrder(referenceColumnId, parentAction);
        const newColumn = {
          columnName,
          displayName: columnName,
          dataType: type,
          columnType: getColumnTypeFromDataType(type),
          columnOrder,
        };

        const response = await createColumn(tableId, newColumn);

        if (onColumnsRefetch) {
          await onColumnsRefetch();
        }

        const created = response?.data ?? null;
        if (!created) {
          setPendingColumnNames((prev) => prev.filter((name) => name !== columnName));
        }

        return created;
      } catch (error) {
        console.error("Failed to create column:", error);
        setPendingColumnNames((prev) => prev.filter((name) => name !== columnName));
        return null;
      }
    },
    [calculateColumnOrder, createColumn, generateColumnName, isAuthReady, onColumnsRefetch, tableId]
  );

  const confirmDeleteColumn = useCallback(
    async (mode?: DeleteMode) => {
      const columnToDelete = columnToDeleteRef.current;
      console.log("confirmDeleteColumn", columnToDelete)
      if (!columnToDelete) return;


      setProcessingMode(mode || null);
      setIsDeleting(true);
      try {
        if (!isAuthReady || !tableId) {
          toast.error("Cannot delete column: authentication not ready");
          return;
        }

        const isWaterfallColumn = Boolean(columnToDelete.waterfallGroupId || columnToDelete.waterfallGroup?.id);

        if (isWaterfallColumn) {
          const waterfallGroupId = columnToDelete.waterfallGroupId || columnToDelete.waterfallGroup?.id;
          if (!waterfallGroupId) {
            toast.error("Cannot delete waterfall column: waterfall group ID not found");
            return;
          }
          await deleteWaterfallGroup(tableId, waterfallGroupId);
          toast.success("Waterfall column deleted successfully");
          setIsWaterfallDependencyModalOpen(false);
          setWaterfallDependencyError(null);
        } else {
          await deleteColumnApi(tableId, columnToDelete.id, mode);
          toast.success("Column deleted successfully");
        }

        setIsDeleteColumnModalOpen(false);
        columnToDeleteRef.current = null;
        setColumnToDelete(null);
        setIsDependencyModalOpen(false);
        setDependencyError(null);
        setIsStaticDependencyModalOpen(false);
        setStaticDependencyError(null);
        setProcessingMode(null);

        if (onColumnsRefetch) {
          onColumnsRefetch();
        }
      } catch (error: unknown) {
        console.error("Failed to delete column:", error);

        const isWaterfallColumn = Boolean(columnToDelete.waterfallGroupId || columnToDelete.waterfallGroup?.id);
        const maybe = error as { data?: DeleteColumnDependencyError };
        const errorData = maybe?.data;

        if (isWaterfallColumn) {
          if (errorData?.code === "COLUMN_HAS_DEPENDENCIES" && errorData.dependentColumns) {
            setWaterfallDependencyError(errorData);
            setIsDeleteColumnModalOpen(false);
            setIsWaterfallDependencyModalOpen(true);
            setProcessingMode(null);
            return;
          }
        } else {
          if (errorData?.code === "COLUMN_HAS_DEPENDENCIES" && errorData.dependentColumns && !mode) {
            setIsDeleteColumnModalOpen(false);
            setProcessingMode(null);
            if (columnToDelete.columnType === "static") {
              setStaticDependencyError(errorData);
              setIsStaticDependencyModalOpen(true);
            } else {
              setDependencyError(errorData);
              setIsDependencyModalOpen(true);
            }
            return;
          }
        }

        toast.error("Failed to delete column");
      } finally {
        setProcessingMode(null);
        setIsDeleting(false);
      }
    },
    [deleteColumnApi, deleteWaterfallGroup, isAuthReady, onColumnsRefetch, tableId]
  );

  const confirmForceDeleteWaterfall = useCallback(async () => {
    const columnToDelete = columnToDeleteRef.current;
    if (!columnToDelete) return;

    const waterfallGroupId = columnToDelete.waterfallGroupId || columnToDelete.waterfallGroup?.id;
    if (!waterfallGroupId) return;

    setIsForceDeleting(true);
    try {
      if (!isAuthReady || !tableId) {
        toast.error("Cannot delete waterfall column: authentication not ready");
        return;
      }
      await deleteWaterfallGroup(tableId, waterfallGroupId, true);
      toast.success("Waterfall column deleted successfully");
      setIsWaterfallDependencyModalOpen(false);
      setWaterfallDependencyError(null);
      columnToDeleteRef.current = null;
      setColumnToDelete(null);
      if (onColumnsRefetch) {
        onColumnsRefetch();
      }
    } catch (error) {
      console.error("Failed to force delete waterfall group:", error);
      toast.error("Failed to delete waterfall column");
    } finally {
      setIsForceDeleting(false);
    }
  }, [deleteWaterfallGroup, isAuthReady, onColumnsRefetch, tableId]);

  const confirmHideColumn = useCallback(async () => {
    if (!columnToHide) return;

    setIsHidingColumn(true);
    try {
      if (!isAuthReady || !tableId) {
        toast.error("Cannot hide column: authentication not ready");
        return;
      }

      await updateColumn(tableId, columnToHide.id, { isVisible: false });
      toast.success("Column hidden successfully");

      // Update local state directly instead of calling onColumnsRefetch
      if (_onColumnsChange) {
        const updatedColumns = apiColumns.map((col) => (col.id === columnToHide.id ? { ...col, isVisible: false } : col));
        _onColumnsChange(updatedColumns);
      }

      setIsHideColumnModalOpen(false);
      setColumnToHide(null);
    } catch (error) {
      console.error("Failed to hide column:", error);
      toast.error("Failed to hide column");
    } finally {
      setIsHidingColumn(false);
    }
  }, [apiColumns, columnToHide, isAuthReady, tableId, updateColumn, _onColumnsChange]);

  const deleteDialog = useMemo(
    () => ({
      isOpen: isDeleteColumnModalOpen,
      column: columnToDelete,
      isProcessing: processingMode !== null || isDeleting,
      mode: processingMode,
      dependencyError,
      onConfirm: confirmDeleteColumn,
      onOpenChange: (open: boolean) => {
        if (!processingMode) {
          setIsDeleteColumnModalOpen(open);
          if (!open) {
            setColumnToDelete(null);
          }
        }
      },
      isDependencyOpen: isDependencyModalOpen,
      onDependencyOpenChange: (open: boolean) => {
        if (!processingMode) {
          setIsDependencyModalOpen(open);
          if (!open) {
            setDependencyError(null);
            columnToDeleteRef.current = null;
            setColumnToDelete(null);
          }
        }
      },
      onConfirmParentOnly: () => confirmDeleteColumn("parent-only"),
      onConfirmCascade: () => confirmDeleteColumn("cascade"),
      isStaticDependencyOpen: isStaticDependencyModalOpen,
      staticDependencyError,
      onStaticDependencyOpenChange: (open: boolean) => {
        if (!processingMode) {
          setIsStaticDependencyModalOpen(open);
          if (!open) {
            setStaticDependencyError(null);
            columnToDeleteRef.current = null;
            setColumnToDelete(null);
          }
        }
      },
      onConfirmStaticDependency: () => confirmDeleteColumn("parent-only"),
      isWaterfallDependencyOpen: isWaterfallDependencyModalOpen,
      waterfallDependencyError,
      isForceDeleting,
      onWaterfallDependencyOpenChange: (open: boolean) => {
        if (!isForceDeleting) {
          setIsWaterfallDependencyModalOpen(open);
          if (!open) {
            setWaterfallDependencyError(null);
            columnToDeleteRef.current = null;
            setColumnToDelete(null);
          }
        }
      },
      onConfirmForceDeleteWaterfall: confirmForceDeleteWaterfall,
      openForColumn: (col: TableColumn) => {
        columnToDeleteRef.current = col;
        setColumnToDelete(col);
        setIsDeleteColumnModalOpen(true);
      },
    }),
    [
      columnToDelete,
      confirmDeleteColumn,
      confirmForceDeleteWaterfall,
      dependencyError,
      isDeleting,
      isDeleteColumnModalOpen,
      isDependencyModalOpen,
      isForceDeleting,
      isStaticDependencyModalOpen,
      isWaterfallDependencyModalOpen,
      processingMode,
      staticDependencyError,
      waterfallDependencyError,
    ]
  );

  const hideDialog = useMemo(
    () => ({
      isOpen: isHideColumnModalOpen,
      column: columnToHide,
      isHiding: isHidingColumn,
      onConfirm: confirmHideColumn,
      onOpenChange: (open: boolean) => {
        if (!isHidingColumn) {
          setIsHideColumnModalOpen(open);
          if (!open) setColumnToHide(null);
        }
      },
      openForColumn: (col: TableColumn) => {
        setColumnToHide(col);
        setIsHideColumnModalOpen(true);
      },
    }),
    [columnToHide, confirmHideColumn, isHideColumnModalOpen, isHidingColumn]
  );

  return {
    createColumn: createColumnHandler,
    deleteDialog,
    hideDialog,
    generateColumnName,
    calculateColumnOrder,
    pendingColumnNames,
  };
}


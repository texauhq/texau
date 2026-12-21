import {
  ChevronDown,
  ChevronRight,
  Copy,
  Download,
  FolderInput,
  Pencil,
  Plus,
  Table2,
  Trash,
} from "lucide-react";
import { useRef, useState, useEffect, useCallback, type CSSProperties } from "react";
import {
  DndContext,
  KeyboardSensor,
  PointerSensor,
  closestCenter,
  useSensor,
  useSensors,
  type DragEndEvent,
} from "@dnd-kit/core";
import {
  SortableContext,
  arrayMove,
  horizontalListSortingStrategy,
  sortableKeyboardCoordinates,
  useSortable,
} from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { Button } from "@repo/design-system/components/ui/button";
import { useV3 } from "@/providers/V3Provider";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@repo/design-system/components/ui/dropdown-menu";
import { Tooltip, TooltipContent, TooltipTrigger } from "@repo/design-system/components/ui/tooltip";

type WorkbookTableChip = {
  id: string;
  name: string;
  isActive?: boolean;
};

function SortableWorkbookTableChip({
  table,
  onSelectTable,
  onRenameTable,
  onDuplicateTable,
  onMoveTable,
  onExportTemplate,
  onDeleteTable,
}: {
  table: WorkbookTableChip;
  onSelectTable?: (id: string) => void;
  onRenameTable?: (id: string) => void;
  onDuplicateTable?: (id: string) => void;
  onMoveTable?: (id: string) => void;
  onExportTemplate?: (id: string) => void;
  onDeleteTable?: (id: string) => void;
}) {
  const { attributes, listeners, setNodeRef, setActivatorNodeRef, transform, transition, isDragging } = useSortable({
    id: table.id,
  });

  const style: CSSProperties = {
    transform: CSS.Transform.toString(transform),
    transition,
    opacity: isDragging ? 0.65 : 1,
  };

  return (
    <div ref={setNodeRef} style={style} className="h-full shrink-0" {...attributes} role="tab" data-table-id={table.id} aria-selected={!!table.isActive}>
      <div
        className={[
          "group relative flex h-full max-w-[260px] items-center gap-2 border-r border-border px-3 text-sm font-medium whitespace-nowrap transition-colors",
          table.isActive
            ? "bg-background text-foreground shadow-[inset_0_2px_0_0_var(--primary)]"
            : "bg-transparent text-muted-foreground hover:bg-accent hover:text-foreground",
        ].join(" ")}
        onClick={(e) => {
          e.stopPropagation();
          onSelectTable?.(table.id);
        }}
      >
        <span
          className="inline-flex h-5 w-5 shrink-0 items-center justify-center rounded text-muted-foreground"
          aria-hidden="true"
          title="Table"
        >
          <Table2 className="h-4 w-4" />
        </span>

        {/* Select + drag anywhere on the table name */}
        <button
          type="button"
          ref={setActivatorNodeRef}
          {...listeners}
          
          title={table.name}
          className="min-w-0 flex-1 text-left touch-none cursor-pointer active:cursor-grabbing"
        >
          <span className="block min-w-0 truncate text-sm">{table.name}</span>
        </button>

        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <button
              type="button"
              className={[
                "ml-1 inline-flex h-7 w-7 items-center justify-center rounded",
                "text-muted-foreground transition-colors hover:bg-black/5 hover:text-foreground",
              ].join(" ")}
              aria-label={`Sheet options for ${table.name}`}
              onClick={(e) => e.stopPropagation()}
              onPointerDown={(e) => e.stopPropagation()}
            >
              <ChevronDown className="h-4 w-4" />
            </button>
          </DropdownMenuTrigger>
          <DropdownMenuContent
            align="end"
            onClick={(e) => e.stopPropagation()}
            onPointerDown={(e) => e.stopPropagation()}
          >
            <DropdownMenuItem onSelect={() => onRenameTable?.(table.id)} disabled={!onRenameTable}>
              <Pencil className="mr-2 h-4 w-4" />
              Rename
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => onDuplicateTable?.(table.id)} disabled={!onDuplicateTable}>
              <Copy className="mr-2 h-4 w-4" />
              Duplicate
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => onMoveTable?.(table.id)} disabled={!onMoveTable}>
              <FolderInput className="mr-2 h-4 w-4" />
              Move to workbook
            </DropdownMenuItem>
            {onExportTemplate ? (
              <DropdownMenuItem onSelect={() => onExportTemplate(table.id)}>
                <Download className="mr-2 h-4 w-4" />
                Export as template
              </DropdownMenuItem>
            ) : null}
            <DropdownMenuSeparator />
            <DropdownMenuItem variant="destructive" onSelect={() => onDeleteTable?.(table.id)} disabled={!onDeleteTable}>
              <Trash className="mr-2 h-4 w-4" />
              Delete table
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </div>
  );
}

export function WorkbookTablesStrip({
  tables,
  onAddTable,
  onSelectTable,
  onRenameTable,
  onDuplicateTable,
  onMoveTable,
  onExportTemplate,
  onDeleteTable,
  onReorder,
}: {
  tables: WorkbookTableChip[];
  onAddTable?: () => void;
  onSelectTable?: (id: string) => void;
  onRenameTable?: (id: string) => void;
  onDuplicateTable?: (id: string) => void;
  onMoveTable?: (id: string) => void;
  onExportTemplate?: (id: string) => void;
  onDeleteTable?: (id: string) => void;
  onReorder?: (newOrderIds: string[]) => void;
}) {
  const v3 = useV3();
  const scrollRef = useRef<HTMLDivElement>(null);
  const [canScrollLeft, setCanScrollLeft] = useState(false);
  const [canScrollRight, setCanScrollRight] = useState(false);

  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 6 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );

  const checkScroll = useCallback(() => {
    const el = scrollRef.current;
    if (!el) return;
    setCanScrollLeft(el.scrollLeft > 0);
    setCanScrollRight(el.scrollLeft + el.clientWidth < el.scrollWidth - 1);
  }, []);

  useEffect(() => {
    const el = scrollRef.current;
    if (!el) return;
    checkScroll();
    el.addEventListener("scroll", checkScroll, { passive: true });
    const ro = new ResizeObserver(checkScroll);
    ro.observe(el);
    return () => {
      el.removeEventListener("scroll", checkScroll);
      ro.disconnect();
    };
  }, [checkScroll, tables]);

  const scroll = (dir: "left" | "right") => {
    const el = scrollRef.current;
    if (!el) return;
    el.scrollBy({ left: dir === "left" ? -160 : 160, behavior: "smooth" });
  };

  const handleDragEnd = useCallback(
    (event: DragEndEvent) => {
      const { active, over } = event;
      if (!over) return;
      if (active.id === over.id) return;

      const oldIndex = tables.findIndex((t) => t.id === active.id);
      const newIndex = tables.findIndex((t) => t.id === over.id);
      if (oldIndex === -1 || newIndex === -1) return;

      const next = arrayMove(tables, oldIndex, newIndex);
      onReorder?.(next.map((t) => t.id));
    },
    [onReorder, tables],
  );

  return (
    <div className="flex h-10 items-stretch border-t border-border bg-muted select-none">
      {/* Scroll left */}
      {/* <button
        type="button"
        onClick={() => scroll("left")}
        disabled={!canScrollLeft}
        className="flex shrink-0 items-center justify-center px-2 text-muted-foreground transition-colors hover:bg-accent hover:text-foreground disabled:pointer-events-none disabled:opacity-30"
        aria-label="Scroll tabs left"
      >
        <ChevronLeft className="h-4 w-4" />
      </button> */}

      {/* Tab list */}
      <div
        ref={scrollRef}
        role="tablist"
        className="flex min-w-0 flex-1 items-stretch overflow-x-auto scrollbar-none"
        style={{ scrollbarWidth: "none" }}
      >
        <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={handleDragEnd}>
          <SortableContext items={tables.map((t) => t.id)} strategy={horizontalListSortingStrategy}>
            {tables.map((t) => (
              <SortableWorkbookTableChip
                key={t.id}
                table={t}
                onSelectTable={onSelectTable}
                onRenameTable={onRenameTable}
                onDuplicateTable={onDuplicateTable}
                onMoveTable={onMoveTable}
                onExportTemplate={onExportTemplate}
                onDeleteTable={onDeleteTable}
              />
            ))}
          </SortableContext>
        </DndContext>

        {/* Add table (always last item in the scroll strip) */}
        {onAddTable ? (
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                onClick={onAddTable}
                className="shrink-0 self-center"
                aria-label="Add table"
              >
                <Plus />
              </Button>
            </TooltipTrigger>
            <TooltipContent side="top">Add table</TooltipContent>
          </Tooltip>
        ) : null}
      </div>

      {/* Scroll right (only when the strip overflows) */}
      {canScrollLeft || canScrollRight ? (
      <button
        type="button"
        onClick={() => scroll("right")}
        disabled={!canScrollRight}
        className="flex shrink-0 items-center justify-center px-2 text-muted-foreground transition-colors hover:bg-accent hover:text-foreground disabled:pointer-events-none disabled:opacity-30"
        aria-label="Scroll tabs right"
      >
        <ChevronRight className="h-4 w-4" />
      </button>
      ) : null}
    </div>
  );
}

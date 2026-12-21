import { useState } from "react";
import { Button } from '@repo/design-system/components/ui/button';
import { closestCenter, DndContext, type DragEndEvent, KeyboardSensor, PointerSensor, useSensor, useSensors } from "@dnd-kit/core";
import { SortableContext, sortableKeyboardCoordinates, useSortable, verticalListSortingStrategy } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { GripVertical, X } from "lucide-react";
import type { TableColumn } from "@/services/types";
import { cn } from "@repo/design-system/lib/utils";
import { Input } from "@repo/design-system/components/ui/input";
import { Switch } from "@repo/design-system/components/ui/switch";

interface ColumnsPanelProps {
    columns: TableColumn[];
    selection?: {
        ids: ReadonlySet<string>;
        onChange: (ids: Set<string>) => void;
        onDelete: () => void;
    };
    onToggle: (column: TableColumn) => void;
    onShowAll: () => void;
    onHideAll: () => void;
    onReorder: (activeId: string, overId: string) => void;
    onClose: () => void;
    /** Row height in px; the Row height control shows only when onDensityChange is set. */
    density?: number;
    onDensityChange?: (px: number) => void;
    /** v3 only: fit column widths to content. */
    onFitColumns?: () => void;
}

const nameOf = (c: TableColumn) => c.displayName ?? c.columnName ?? c.name ?? "Untitled";
const byOrder = (a: TableColumn, b: TableColumn) => (a.columnOrder ?? 0) - (b.columnOrder ?? 0);

// Waterfall children are removed with their group, never on their own.
const selectable = (column: TableColumn) => !(column.parentColumnId && (column.waterfallGroupId || column.waterfallGroup?.id));

function ColumnRow({ column, dragDisabled, onToggle, selection }: {
    column: TableColumn;
    dragDisabled: boolean;
    onToggle: () => void;
    selection?: ColumnsPanelProps["selection"];
}) {
    const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({ id: column.id, disabled: dragDisabled });
    const visible = column.isVisible !== false;
    return (
        <li
            ref={setNodeRef}
            style={{ transform: CSS.Transform.toString(transform), transition }}
            className={cn("flex items-center gap-2 rounded-md px-2 py-1.5 hover:bg-accent", isDragging && "relative z-10 bg-accent shadow-md")}
        >
            {selection && selectable(column) && (
                <input type="checkbox" aria-label={`Select ${nameOf(column)}`} checked={selection.ids.has(column.id)}
                    className="size-4 shrink-0 accent-primary"
                    onChange={event => {
                        const next = new Set(selection.ids);
                        if (event.target.checked) next.add(column.id);
                        else next.delete(column.id);
                        selection.onChange(next);
                    }} />
            )}
            <Button type="button" variant="ghost" size="icon-sm"
                aria-label="Drag to reorder"
                {...attributes}
                {...listeners} className={cn(dragDisabled ? "cursor-not-allowed opacity-40" : "cursor-grab")}>
                <GripVertical className="h-4 w-4" />
            </Button>
            <span className={cn("min-w-0 flex-1 truncate text-sm", !visible && "text-muted-foreground line-through")}>{nameOf(column)}</span>
            <Switch checked={visible} onCheckedChange={onToggle} aria-label={`${visible ? "Hide" : "Show"} ${nameOf(column)}`} />
        </li>
    );
}

/** Docked Columns panel: search, show/hide switches, drag or keyboard reorder. */
export function ColumnsPanel({ columns, selection, onToggle, onShowAll, onHideAll, onReorder, onClose, density, onDensityChange, onFitColumns }: ColumnsPanelProps) {
    const [search, setSearch] = useState("");
    const sorted = [...columns].sort(byOrder);
    const q = search.trim().toLowerCase();
    const shown = q ? sorted.filter((c) => nameOf(c).toLowerCase().includes(q)) : sorted;
    const choices = shown.filter(selectable);
    const selectedCount = selection?.ids.size ?? 0;
    const checkedCount = choices.filter(column => selection?.ids.has(column.id)).length;
    const sensors = useSensors(
        useSensor(PointerSensor, { activationConstraint: { distance: 4 } }),
        useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
    );
    const onDragEnd = ({ active, over }: DragEndEvent) => {
        if (over && active.id !== over.id) onReorder(String(active.id), String(over.id));
    };

    return (
        <div className="flex h-full flex-col border-l border-border bg-background">
            <div className="flex items-center justify-between border-b border-border px-4 py-3">
                <span className="text-sm font-semibold text-foreground">Columns</span>
                <Button type="button" variant="ghost" size="icon-sm" aria-label="Close columns panel" onClick={onClose}>
                    <X className="h-4 w-4" />
                </Button>
            </div>
            <div className="space-y-2 border-b border-border px-4 py-3">
                <Input value={search} onChange={(e) => {
                    setSearch(e.target.value);
                    if (selectedCount) selection?.onChange(new Set());
                }} placeholder="Search columns" aria-label="Search columns" className="h-8" />
                {onDensityChange && (
                    <div role="group" aria-label="Row height" className="flex items-center gap-1 text-xs">
                        <span className="mr-1 text-muted-foreground">Row height</span>
                        {([['Compact', 30], ['Default', 34], ['Comfortable', 44]] as const).map(([label, px]) => (
                            <button key={px} type="button" aria-pressed={density === px} onClick={() => onDensityChange(px)}
                                className={`rounded px-2 py-1 ${density === px ? 'bg-accent text-primary' : 'text-muted-foreground hover:bg-accent/80'}`}>{label}</button>
                        ))}
                    </div>
                )}
                <div className="flex gap-3 text-xs">
                    <Button type="button" variant="link" onClick={onShowAll} className="h-auto p-0">Show all</Button>
                    <Button type="button" variant="link" onClick={onHideAll} className="h-auto p-0">Hide all</Button>
                    {onFitColumns && (
                        <Button type="button" variant="link" onClick={onFitColumns} className="h-auto p-0">Fit columns</Button>
                    )}
                </div>
                {selection && (
                    <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                        <label className="flex items-center gap-2">
                            <input type="checkbox" className="size-4 accent-primary"
                                aria-label={q ? "Select all matching columns" : "Select all columns"}
                                disabled={!choices.length}
                                checked={choices.length > 0 && checkedCount === choices.length}
                                ref={el => { if (el) el.indeterminate = checkedCount > 0 && checkedCount < choices.length; }}
                                onChange={event => selection.onChange(new Set(event.target.checked ? choices.map(c => c.id) : []))} />
                            {q ? "Select matches" : "Select all"}
                        </label>
                        <Button type="button" variant="destructive-outline" size="sm" disabled={!selectedCount} onClick={selection.onDelete}>
                            {selectedCount ? `Delete ${selectedCount} ${selectedCount === 1 ? "column" : "columns"}` : "Delete selected"}
                        </Button>
                    </div>
                )}
            </div>
            <div className="min-h-0 flex-1 overflow-y-auto p-2">
                {shown.length === 0 ? (
                    <p className="px-3 py-6 text-center text-sm text-muted-foreground">No columns match</p>
                ) : (
                    <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={onDragEnd}>
                        <SortableContext items={shown.map((c) => c.id)} strategy={verticalListSortingStrategy}>
                            <ul>
                                {shown.map((c) => (
                                    <ColumnRow key={c.id} column={c} selection={selection} dragDisabled={q !== ""} onToggle={() => onToggle(c)} />
                                ))}
                            </ul>
                        </SortableContext>
                    </DndContext>
                )}
            </div>
        </div>
    );
}

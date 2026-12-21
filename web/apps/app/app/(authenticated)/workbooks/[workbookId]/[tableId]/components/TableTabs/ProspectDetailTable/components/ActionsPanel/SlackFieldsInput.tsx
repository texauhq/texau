"use client";

import { createContext, useContext, useState, type FC } from "react";
import { MultiSelect } from "@repo/design-system/components/ui/multi-select";
import { Switch } from "@repo/design-system/components/ui/switch";
import type { TableColumn } from "@/services/types";

export type PreviewRow = Record<string, { value?: unknown }>;

/** First table row with data, handed down from the table so the Slack preview shows real values. */
export const ActionPreviewRowContext = createContext<PreviewRow | undefined>(undefined);
export const useActionPreviewRow = () => useContext(ActionPreviewRowContext);

const label = (c: TableColumn) => c.displayName || c.name;
const ordered = (cols: TableColumn[]) =>
    [...cols].sort((a, b) => (a.columnOrder ?? 0) - (b.columnOrder ?? 0));

/** Output columns and columns that send data out (Slack, CRM push, export) hold delivery status, not lead data. */
export const isSlackPickable = (c: TableColumn, selfColumnId?: string) =>
    c.id !== selfColumnId && c.columnType !== "out" && !c.isOutgoing;

/** Saved `fields` value: label copied now, optional ref so an empty cell never blocks the send. */
export function encodeSlackFields(columns: TableColumn[], selectedIds: string[]): string {
    const picked = new Set(selectedIds);
    return JSON.stringify(
        ordered(columns).filter(c => picked.has(c.id)).map(c => ({ label: label(c), value: `{{${c.id}?}}` })),
    );
}

/** Column ids behind a saved `fields` value; [] when it is empty or not valid JSON. */
export function decodeSlackFields(raw: string | undefined): string[] {
    try {
        const list = JSON.parse(raw || "[]");
        if (!Array.isArray(list)) return [];
        return list.flatMap(f => {
            const m = /^\{\{(.+?)\??\}\}$/.exec(typeof f?.value === "string" ? f.value : "");
            return m ? [m[1]] : [];
        });
    } catch {
        return [];
    }
}

/**
 * depends_on without the columns the old `fields` value or the old Blocks mapping used and the new
 * mapping does not, unless another input (for example the title `text`) still references them.
 * Without this a dropped column stays a dependency and the alert stops with condition_not_met on
 * empty cells.
 */
export function dropUnpickedSlackDeps(dependsOn: string[], oldMapping: Record<string, string> | undefined, inputMapping: Record<string, string>): string[] {
    const kept = new Set(decodeSlackFields(inputMapping.fields));
    const others = Object.entries(inputMapping).filter(([k]) => k !== "fields").map(([, v]) => String(v ?? "")).join("\n");
    const oldBlocks = String(oldMapping?.blocks ?? "").replace(/^\{\{|\??\}\}$/g, "");
    const dropped = new Set(
        [...decodeSlackFields(oldMapping?.fields), oldBlocks].filter(id => id && !kept.has(id) && !others.includes(id)),
    );
    return dependsOn.filter(id => !dropped.has(id));
}

// Mirrors formatSlackValue in the workflow service: arrays join with ", ", objects become compact JSON (300 chars).
function previewText(v: unknown): string {
    if (v === null || v === undefined) return "";
    if (Array.isArray(v) && v.every(x => x === null || typeof x !== "object")) return v.filter(x => x !== null).join(", ");
    if (typeof v === "object") return JSON.stringify(v).slice(0, 300);
    return String(v);
}

export const SlackFieldsInput: FC<{
    columns: TableColumn[];
    selfColumnId?: string;
    value: string;
    onChange: (v: string) => void;
    title: string;
    previewRow?: PreviewRow;
    /** The user mapped Blocks, so the workflow ignores these fields. */
    hasBlocks?: boolean;
}> = ({ columns, selfColumnId, value, onChange, title, previewRow, hasBlocks }) => {
    const options = ordered(columns.filter(c => isSlackPickable(c, selfColumnId)));
    const selected = decodeSlackFields(value);
    const [allExcept, setAllExcept] = useState(false);
    const [hidden, setHidden] = useState<string[]>([]);

    const emitExcept = (excluded: string[]) => {
        setHidden(excluded);
        onChange(encodeSlackFields(options, options.map(c => c.id).filter(id => !excluded.includes(id))));
    };
    const toggleAllExcept = (on: boolean) => {
        setAllExcept(on);
        if (on) emitExcept([]);
    };

    // The workflow substitutes column refs in the title before building the message.
    const titleText = title.replace(/\{\{([^}]+?)\??\}\}/g, (_m, id: string) => previewText(previewRow?.[id]?.value));

    const rows = options
        .filter(c => selected.includes(c.id))
        .map(c => ({ id: c.id, label: label(c), text: previewText(previewRow?.[c.id]?.value) }))
        .filter(r => r.text !== "");

    return (
        <div className="flex flex-col gap-2">
            <MultiSelect
                options={options.map(c => ({ value: c.id, label: label(c) }))}
                value={allExcept ? hidden : selected}
                onChange={ids => (allExcept ? emitExcept(ids) : onChange(encodeSlackFields(options, ids)))}
                placeholder={allExcept ? "Columns to leave out" : "Pick columns to include"}
            />
            <label className="flex items-center gap-2 text-xs text-muted-foreground">
                <Switch checked={allExcept} onCheckedChange={toggleAllExcept} aria-label="All columns except" />
                All columns except
            </label>
            {hasBlocks && (
                <p className="text-xs text-warning">Custom Blocks are set, so these fields are not sent.</p>
            )}
            {(titleText.trim() !== "" || rows.length > 0) && (
                <div className="rounded-md border bg-muted/30 p-3 text-xs" aria-label="Slack message preview">
                    {titleText.trim() !== "" && <p className="mb-2 font-semibold">{titleText}</p>}
                    <div className="grid grid-cols-2 gap-x-4 gap-y-2">
                        {rows.map(r => (
                            <div key={r.id} className="min-w-0">
                                <p className="font-semibold">{r.label}</p>
                                <p className="break-words">{r.text}</p>
                            </div>
                        ))}
                    </div>
                    <p className="mt-2 text-muted-foreground">Open in TexAu</p>
                </div>
            )}
        </div>
    );
};

/** First of the top 10 rows holding a value in any of the given columns, else the first row. */
export function pickPreviewRow(data: unknown, columnIds: Set<string>): PreviewRow | undefined {
    if (!Array.isArray(data) || data.length === 0) return undefined;
    const hasValue = (row: PreviewRow) =>
        Object.entries(row).some(([k, cell]) => columnIds.has(k) && cell?.value !== null && cell?.value !== undefined && cell.value !== "");
    return (data.slice(0, 10).find(hasValue) ?? data[0]) as PreviewRow;
}

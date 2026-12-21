import { EmptyState } from "@repo/design-system/components/ui/empty-state";
import { Rows3, Search, Table2, Upload } from "lucide-react";
import type { ReactNode } from "react";

interface TableEmptyStateProps {
    onImportCsv: () => void;
    onAddBlankRows: () => void;
    onFindPeople?: () => void;
}

const LIFT = "flex max-sm:w-full max-sm:p-2 sm:flex-col items-center sm:items-start gap-2 rounded-lg border bg-card p-4 text-left transition-transform duration-200 motion-safe:hover:-translate-y-0.5";

function ActionTile({ tint, label, onClick, children }: { tint: string; label: string; onClick: () => void; children: ReactNode }) {
    return (
        <button type="button" onClick={onClick} className={LIFT}>
            <span aria-hidden="true" className={`grid size-8 place-items-center rounded-md ${tint}`}>
                {children}
            </span>
            <span className="text-sm font-medium">{label}</span>
        </button>
    );
}

export const TableEmptyState = ({ onImportCsv, onAddBlankRows, onFindPeople }: TableEmptyStateProps) => (
    <div className="flex flex-col items-center gap-4">
        <EmptyState
            variant="panel"
            icon={Table2}
            title="Add your first rows"
            description="Import a list or enter data by hand."
            className="mb-0 max-sm:border-0 max-sm:p-2 rounded-lg border-solid bg-card"
        />
        <div className="flex max-sm:w-full max-sm:flex-col items-center gap-2">
            <ActionTile tint="bg-soft-yellow/40" label="Import CSV" onClick={onImportCsv}>
                <Upload className="size-4" />
            </ActionTile>
            <ActionTile tint="bg-soft-blue/40" label="Add blank rows" onClick={onAddBlankRows}>
                <Rows3 className="size-4" />
            </ActionTile>
            {onFindPeople ? (
                <ActionTile tint="bg-soft-pink/40" label="More sources" onClick={onFindPeople}>
                    <Search className="size-4" />
                </ActionTile>
            ) : null}
        </div>
    </div>
);

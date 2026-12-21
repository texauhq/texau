import { Plus, X } from "lucide-react";
import { Button } from "@repo/design-system/components/ui/button";
import { Input } from "@repo/design-system/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@repo/design-system/components/ui/select";
import { FilterValues, MULTI_VALUE_OPERATORS, NO_VALUE_OPERATORS, operatorsFor, type ConditionOperator, type FilterCondition } from "@/components/FilterBuilder";
import { useProspectDetailTableContext } from "../context/ProspectDetailTableContext";
import { isConditionComplete, rowCountLabel } from "../toolbarLogic";

/** Docked Filters panel: one rule per block, same slot and style as ColumnsPanel. */
export function FiltersPanel({ onSaveAsView, onClose }: { onSaveAsView: () => void; onClose: () => void }) {
    const { state, actions } = useProspectDetailTableContext();
    const { tableColumns, pendingFilterConditions: rules, pendingFilterOperator: op, filterConditions } = state;

    const change = (next: FilterCondition[]) => actions.onFilterChange(next, op);
    const update = (id: string, patch: Partial<FilterCondition>) =>
        change(rules.map((r) => (r.id === id ? { ...r, ...patch } : r)));
    const typeOf = (columnId: string) => tableColumns.find((c) => c.id === columnId)?.dataType;
    const nameOf = (c: (typeof tableColumns)[number]) => c.displayName || c.columnName || c.name;
    const addRule = () => {
        const first = tableColumns[0];
        if (!first) return;
        change([
            ...rules,
            { id: `${Date.now()}${Math.random().toString(36).slice(2, 9)}`, columnId: first.id, operator: operatorsFor(first.dataType)[0].value, value: "" },
        ]);
    };
    const hasActive = filterConditions.some(isConditionComplete);

    return (
        <div className="flex h-full flex-col border-l border-border bg-background">
            <div className="flex items-center justify-between border-b border-border px-4 py-3">
                <span className="text-sm font-semibold text-foreground">Filters</span>
                <span className="ml-auto mr-3 text-sm text-muted-foreground tabular-nums">{rowCountLabel(state.filteredTotal ?? state.unfilteredTotal ?? 0, state.unfilteredTotal)}</span>
                <Button type="button" variant="ghost" size="icon-sm" aria-label="Close filters panel" onClick={onClose}>
                    <X className="h-4 w-4" />
                </Button>
            </div>
            <div className="min-h-0 flex-1 space-y-3 overflow-y-auto p-4">
            {rules.map((rule) => {
                const operators = operatorsFor(typeOf(rule.columnId));
                const dataType = typeOf(rule.columnId);
                return (
                    <div key={rule.id} className="space-y-2 rounded-lg border border-border p-2">
                        <div className="flex items-center gap-2">
                        <Select
                            value={rule.columnId}
                            onValueChange={(columnId) => {
                                const ops = operatorsFor(typeOf(columnId));
                                const keep = ops.some((o) => o.value === rule.operator);
                                update(rule.id, { columnId, operator: keep ? rule.operator : ops[0].value, value: "", values: undefined });
                            }}
                        >
                            <SelectTrigger size="sm" className="w-full" aria-label="Column"><SelectValue /></SelectTrigger>
                            <SelectContent>
                                {tableColumns.map((c) => (
                                    <SelectItem key={c.id} value={c.id}>{nameOf(c)}</SelectItem>
                                ))}
                            </SelectContent>
                        </Select>
                        <Select
                            value={rule.operator}
                            onValueChange={(v) => {
                                const operator = v as ConditionOperator;
                                update(rule.id, NO_VALUE_OPERATORS.has(operator) ? { operator, value: "", values: undefined } : { operator, values: undefined });
                            }}
                        >
                            <SelectTrigger size="sm" className="w-full" aria-label="Operator"><SelectValue /></SelectTrigger>
                            <SelectContent>
                                {operators.map((o) => (
                                    <SelectItem key={o.value} value={o.value}>{o.label}</SelectItem>
                                ))}
                            </SelectContent>
                        </Select>
                        <Button type="button" variant="ghost" size="icon-sm" aria-label="Remove rule" onClick={() => change(rules.filter((r) => r.id !== rule.id))}>
                            <X />
                        </Button>
                        </div>
                        {!NO_VALUE_OPERATORS.has(rule.operator) && (dataType === "boolean" ? (
                            <Select value={rule.value || ""} onValueChange={(value) => update(rule.id, { value })}>
                                <SelectTrigger size="sm" className="w-full" aria-label="Value"><SelectValue placeholder="Select" /></SelectTrigger>
                                <SelectContent>
                                    <SelectItem value="true">True</SelectItem>
                                    <SelectItem value="false">False</SelectItem>
                                </SelectContent>
                            </Select>
                        ) : MULTI_VALUE_OPERATORS.has(rule.operator) ? (
                            <FilterValues key={`${rule.columnId}:${rule.operator}`} condition={rule} onChange={(patch) => update(rule.id, patch)} />
                        ) : (
                            <Input
                                type={dataType === "number" ? "number" : dataType === "date" ? "date" : "text"}
                                aria-label="Value"
                                className="w-full"
                                inputClassName="h-8"
                                value={rule.value || ""}
                                onChange={(e) => update(rule.id, { value: e.target.value })}
                            />
                        ))}
                    </div>
                );
            })}
            <Button type="button" variant="outline" size="sm" onClick={addRule}><Plus />Add rule</Button>
            </div>
            <div className="flex items-center gap-2 border-t border-border px-4 py-3">
                <Button type="button" variant="ghost" size="sm" onClick={actions.onClearFilter}>Clear</Button>
                {state.canManageViews && state.canSaveNewView && hasActive && (
                    <Button type="button" variant="outline" size="sm" className="ml-auto" onClick={onSaveAsView}>Save as view</Button>
                )}
            </div>
        </div>
    );
}

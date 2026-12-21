const COUNT = new Intl.NumberFormat("en-US");

export const leadText = "Rerun a table on a timer.";

export const EMPTY_HEADING = "No schedules yet";

export const EMPTY_BODY = "A schedule reruns a table on a timer. Pick a table to start.";

export const ERROR_HEADING = "Could not load schedules";

export const ERROR_BODY =
  "The scheduler service did not answer. Your schedules are unchanged and keep running on time. Nothing was charged.";

export const TRY_AGAIN = "Try again";

export const SAVE_TOAST = "Schedule saved.";

export const MISSING = "\u2014";

export function footText(count: number): string {
  const noun = count === 1 ? "schedule" : "schedules";
  return `${COUNT.format(count)} ${noun}. Times show in each schedule's own timezone and follow daylight saving.`;
}

export function namedTable(schedule: {
  tableName?: string | null;
  tableInstance?: { name?: string | null } | null;
}): string | null {
  const primary = schedule.tableName?.trim();
  if (primary) return primary;
  const nested = schedule.tableInstance?.name?.trim();
  return nested || null;
}

export function tableLabel(schedule: {
  tableName?: string | null;
  tableInstance?: { name?: string | null } | null;
}): string {
  return namedTable(schedule) ?? MISSING;
}

export function deleteTitle(name: string): string {
  return `Delete ${name}?`;
}

export function deleteBody(table: string | null): string {
  if (!table) return "It stops running. Rows it already added stay in the table.";
  return `It stops running. Rows it already added stay in ${table}.`;
}

export function switchOnToast(name: string, label: string, zone: string): string {
  if (!label) return `${name} is on.`;
  return `${name} is on. Next run ${label}, ${zone}.`;
}

export function switchOffToast(name: string): string {
  return `Paused ${name}. It does not run until you switch it on.`;
}

export function deleteToast(name: string): string {
  return `Deleted ${name}.`;
}

export function actionsLabel(name: string): string {
  return `Actions for ${name}`;
}

export function switchName(name: string, on: boolean): string {
  return on ? `Schedule ${name} is on` : `Schedule ${name} is off`;
}

export function pageCount(totalPages: number | undefined, total: number, limit: number): number {
  if (typeof totalPages === "number" && Number.isFinite(totalPages) && totalPages > 0) {
    return totalPages;
  }
  if (limit <= 0) return 1;
  return Math.max(1, Math.ceil(total / limit));
}

export function visiblePages(page: number, totalPages: number): Array<number | "ellipsis"> {
  const last = Math.max(1, totalPages);
  if (last <= 7) return Array.from({ length: last }, (_, index) => index + 1);
  const windowStart = Math.max(2, page - 1);
  const windowEnd = Math.min(last - 1, page + 1);
  const result: Array<number | "ellipsis"> = [1];
  if (windowStart > 2) result.push("ellipsis");
  for (let number = windowStart; number <= windowEnd; number += 1) result.push(number);
  if (windowEnd < last - 1) result.push("ellipsis");
  result.push(last);
  return result;
}

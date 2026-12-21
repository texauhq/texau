const COUNT = new Intl.NumberFormat("en-US");

export const leadText =
  "Incoming URLs add rows to a table. Outgoing webhooks send a request when something happens in a table.";

export const EMPTY_HEADING = "No webhooks yet";

export const EMPTY_BODY =
  "Make a URL, point a form or a tool at it, and every request adds a row. Or send rows to your own tools after a column fills or a row is added. Pick a table to start.";

export const ERROR_HEADING = "Could not load webhooks";

export const ERROR_BODY =
  "The list did not load. Your URLs still accept requests and add rows. Webhooks that are on keep sending.";

export const TRY_AGAIN = "Try again";

export const MISSING = "\u2014";

export const INCOMING_DELETE_TITLE = "Delete this incoming URL?";

export const INCOMING_DELETE_BODY =
  "Requests sent to it fail from now on. Rows it already added stay in the table.";

export const OUTGOING_DELETE_BODY = "It stops sending. Deliveries already sent are not undone.";

function clean(value?: string | null): string | null {
  if (typeof value !== "string") return null;
  const trimmed = value.trim();
  return trimmed.length > 0 ? trimmed : null;
}

export function footText(count: number): string {
  const noun = count === 1 ? "webhook" : "webhooks";
  return `${COUNT.format(count)} ${noun}.`;
}

export function rowName(row: {
  type?: string | null;
  tableName?: string | null;
  columnName?: string | null;
}): string {
  const tableName = clean(row.tableName);
  const columnName = clean(row.columnName);
  if (row.type === "INCOMING" && tableName) return `Incoming URL for ${tableName}`;
  return columnName ?? tableName ?? MISSING;
}

export function subline(row: { tableName?: string | null; columnName?: string | null }): string | null {
  const tableName = clean(row.tableName);
  const columnName = clean(row.columnName);
  if (tableName && columnName && tableName !== columnName) return tableName;
  return null;
}

export function typeLabel(type: string): string {
  if (type === "INCOMING") return "Incoming";
  if (type === "OUTGOING") return "Outgoing";
  return type;
}

export function tableText(tableName?: string | null): string {
  return clean(tableName) ?? MISSING;
}

export function deleteTitle(type: string, name: string): string {
  if (type === "INCOMING") return INCOMING_DELETE_TITLE;
  return `Delete ${name}?`;
}

export function deleteBody(type: string): string {
  if (type === "INCOMING") return INCOMING_DELETE_BODY;
  return OUTGOING_DELETE_BODY;
}

export function switchOnToast(name: string): string {
  return `${name} is on.`;
}

export function switchOffToast(type: string, name: string): string {
  if (type === "INCOMING") return `${name} is off. It adds no rows until you switch it on.`;
  return `${name} is off. Nothing is sent until you switch it on.`;
}

export function deleteToast(name: string): string {
  return `Deleted ${name}.`;
}

export function actionsLabel(name: string): string {
  return `Actions for ${name}`;
}

export function switchName(name: string, on: boolean): string {
  return on ? `Webhook ${name} is on` : `Webhook ${name} is off`;
}

export function editHref(tableInstanceId: string, id: string): string {
  return `/workbooks/open/${tableInstanceId}?editWebhook=${id}`;
}

export function openHref(tableInstanceId: string): string {
  return `/workbooks/open/${tableInstanceId}`;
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

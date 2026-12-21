const COUNT = new Intl.NumberFormat("en-US");

export function formatCount(value: number): string {
  return COUNT.format(value);
}

export function leadText(count: number, workspaceName: string): string {
  const noun = count === 1 ? "workbook" : "workbooks";
  const amount = formatCount(count);
  const name = workspaceName.trim();
  if (!name) {
    return `${amount} ${noun}, shared with everyone in this workspace.`;
  }
  return `${amount} ${noun} in ${name}, shared with everyone in it.`;
}

export function tablesPhrase(count: number): string {
  if (count === 1) return "1 table";
  return `${formatCount(count)} tables`;
}

export function footText(shown: number, total: number): string {
  return `${formatCount(shown)} of ${formatCount(total)} shown`;
}

export function ownerName(user?: { firstName?: string; lastName?: string } | null): string {
  if (!user) return "\u2014";
  return [user.firstName, user.lastName].filter(Boolean).join(" ") || "\u2014";
}

export const DUPLICATE_NAME = "A workbook with this name already exists";

export const EMPTY_ALL_BODY =
  "A workbook holds tables of leads and the columns that enrich them. The first table takes about two minutes.";

export const DELETE_REFUND =
  "Credits already spent on it are not refunded. Export first if you want the data.";

export function deleteOneTitle(name: string): string {
  return `Delete the workbook ${name}?`;
}

export function deleteOneBody(tableCount: number, workspaceName: string): string {
  const where = workspaceName.trim() ? workspaceName.trim() : "this workspace";
  return `This deletes ${tablesPhrase(tableCount)} for everyone in ${where}. This cannot be undone.`;
}

export function bulkDeleteTitle(count: number): string {
  return `Delete ${formatCount(count)} workbooks?`;
}

export function bulkDeleteButton(count: number): string {
  return `Delete ${formatCount(count)} workbooks`;
}

export function bulkDeleteToast(count: number): string {
  return `Deleted ${formatCount(count)} workbooks`;
}

export function bulkDeleteBody(rows: Array<{ name: string; tableCount: number }>): string {
  const named = rows.map((item) => `${item.name} (${tablesPhrase(item.tableCount)})`).join(", ");
  return `${named}. This cannot be undone.`;
}

export function searchMissHeading(query: string): string {
  return `No workbooks match "${query}"`;
}

export function renameTitle(name: string): string {
  return `Edit ${name}`;
}

export function createVisibility(workspaceName: string): string {
  if (!workspaceName.trim()) return "Everyone in this workspace can see it.";
  return `Everyone in ${workspaceName.trim()} can see it.`;
}

export function loadErrorBody(status: number | undefined): string {
  if (status === 503) {
    return "The server answered 503. Running tables keep running and nothing was charged.";
  }
  return "Running tables keep running and nothing was charged.";
}

export function errorDetails(status: number | undefined, message: string): string {
  return [typeof status === "number" ? String(status) : "", message]
    .filter((part) => part !== "")
    .join(" ");
}

export function greeting(firstName?: string): string {
  const name = firstName?.trim();
  return `${name ? `Welcome, ${name}.` : "Welcome."} Start with a template or a blank workbook.`;
}

export const STARTERS = [
  { key: "emails", templateId: "019e0021-0000-7000-8000-000000000003", title: "Find work emails", body: "Starts a workbook and opens CSV upload. Add the email finder column after.", name: "Work emails" },
  { key: "companies", templateId: "019e0021-0000-7000-8000-000000000013", title: "Enrich companies", body: "Starts a workbook and opens CSV upload. Add company enrichment after.", name: "Company enrichment" },
  { key: "linkedin", templateId: "019e0021-0000-7000-8000-000000000001", title: "Find LinkedIn profiles", body: "Starts a workbook and opens CSV upload. Add the LinkedIn finder after.", name: "LinkedIn profiles" },
  { key: "score", templateId: "019e0021-0000-7000-8000-000000000012", title: "Score leads with AI", body: "Starts a workbook and opens CSV upload. Add an AI scoring column after.", name: "Lead scoring" },
] as const;

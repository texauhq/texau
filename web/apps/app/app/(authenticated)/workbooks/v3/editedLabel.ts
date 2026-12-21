const MISSING = "\u2014";

function sameDay(left: Date, right: Date): boolean {
  return (
    left.getFullYear() === right.getFullYear() &&
    left.getMonth() === right.getMonth() &&
    left.getDate() === right.getDate()
  );
}

export function editedLabel(
  value: string | number | Date | null | undefined,
  now: Date,
): string {
  if (value == null || value === "") return MISSING;
  const date = value instanceof Date ? new Date(value.getTime()) : new Date(value);
  if (Number.isNaN(date.getTime())) return MISSING;
  const time = date.toTimeString().slice(0, 5);
  if (sameDay(date, now)) return `Today ${time}`;
  const yesterday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);
  if (sameDay(date, yesterday)) return `Yesterday ${time}`;
  const month = date.toLocaleString("en-US", { month: "short" });
  return `${date.getDate()} ${month} ${time}`;
}

// Undefined means the edit is invalid. Null is an explicit clear.
export function parseGridNumber(value: unknown): number | null | undefined {
  if (value === null || (typeof value === "string" && value.trim() === "")) {
    return null;
  }
  if (typeof value === "string") {
    const text = value.trim();
    if (!/^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:e[+-]?\d+)?$/i.test(text)) {
      return undefined;
    }
    const integer = /^[+-]?0*(\d+)$/.exec(text)?.[1];
    const max = String(Number.MAX_SAFE_INTEGER);
    if (integer && (integer.length > max.length || (integer.length === max.length && integer > max))) {
      return undefined;
    }
    value = Number(text);
  }
  if (typeof value !== "number" || !Number.isFinite(value)) {
    return undefined;
  }
  return Math.abs(value) <= Number.MAX_SAFE_INTEGER ? value : undefined;
}

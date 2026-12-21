import { describe, expect, it } from "vitest";
import type { TableColumn } from "@/services/types";
import { columnLinks } from "./columnLinks";

const A = "11111111-1111-4111-8111-111111111111";
const B = "22222222-2222-4222-8222-222222222222";
const C = "33333333-3333-4333-8333-333333333333";
const D = "44444444-4444-4444-8444-444444444444";

const col = (id: string, extra: Partial<TableColumn> = {}) =>
  ({ id, name: id, ...extra }) as TableColumn;

describe("columnLinks", () => {
  it("finds the parent column", () => {
    const cols = [col(A), col(B, { parentColumnId: A })];
    expect(columnLinks(B, cols).parent?.id).toBe(A);
    expect(columnLinks(B, cols).usedIn).toEqual([]);
  });

  it("lists every column that references it", () => {
    const cols = [
      col(A),
      col(B, { processorConfig: { input_mapping: { email: A } } }),
      col(C, { derivedConfig: { formula: `{{${A}}} + 1` } }),
      col(D, { processorConfig: { prompt: "hi" } }),
    ];
    expect(columnLinks(A, cols).usedIn.map((c) => c.id)).toEqual([B, C]);
  });

  it("returns nothing for an unlinked column", () => {
    expect(columnLinks(A, [col(A), col(B)])).toEqual({ parent: undefined, usedIn: [] });
  });
});

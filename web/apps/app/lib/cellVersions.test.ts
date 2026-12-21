import { expect, it } from 'vitest';
import { type CellKey, recordLocalWrite, seedRowVersions, shouldApply, supersededColumns } from './cellVersions';

it('applies a newer version and drops an older or equal one', () => {
  const seen = new Map<CellKey, number>();
  expect(shouldApply(seen, { rowId: 'r', columnId: 'c', rowVersion: 5 })).toBe(true);
  expect(shouldApply(seen, { rowId: 'r', columnId: 'c', rowVersion: 4 })).toBe(false);
  expect(shouldApply(seen, { rowId: 'r', columnId: 'c', rowVersion: 5 })).toBe(false);
  expect(shouldApply(seen, { rowId: 'r', columnId: 'd', rowVersion: 1 })).toBe(true);
});

it('treats version 0 as newer than never seen', () => {
  const seen = new Map<CellKey, number>();
  expect(shouldApply(seen, { rowId: 'r', columnId: 'c', rowVersion: 0 })).toBe(true);
});

it('recordLocalWrite never lowers a recorded version', () => {
  const seen = new Map<CellKey, number>();
  recordLocalWrite(seen, 'r', 'c', 9);
  recordLocalWrite(seen, 'r', 'c', 3);
  expect(seen.get('r:c')).toBe(9);
  expect(shouldApply(seen, { rowId: 'r', columnId: 'c', rowVersion: 9 })).toBe(false);
  expect(shouldApply(seen, { rowId: 'r', columnId: 'c', rowVersion: 10 })).toBe(true);
});

it('supersededColumns keeps cells strictly newer than the written version, not equal ones', () => {
  const seen = new Map<CellKey, number>();
  recordLocalWrite(seen, 'r', 'a', 5);
  recordLocalWrite(seen, 'r', 'b', 6);
  expect(supersededColumns(seen, 'r', ['a', 'b', 'c'], 5)).toEqual(['b']);
});

it('supersededColumns treats a loaded row version above the written one as newer for every column', () => {
  const seen = new Map<CellKey, number>();
  seedRowVersions(seen, [{ id: 'r', rowVersion: 9 }]);
  expect(supersededColumns(seen, 'r', ['a', 'b'], 5)).toEqual(['a', 'b']);
  expect(supersededColumns(seen, 'r', ['a', 'b'], 9)).toEqual([]);
});

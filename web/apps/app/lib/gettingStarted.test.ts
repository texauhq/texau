import { beforeEach, expect, test, vi } from 'vitest';
import {
  clearHref,
  dismiss,
  markStep,
  nextStep,
  readProgress,
} from './gettingStarted';

const store = new Map<string, string>();
vi.stubGlobal('localStorage', {
  getItem: (k: string) => store.get(k) ?? null,
  setItem: (k: string, v: string) => void store.set(k, v),
  removeItem: (k: string) => void store.delete(k),
  clear: () => store.clear(),
});

beforeEach(() => {
  localStorage.clear();
});

test('marks steps once and reads them back in order', () => {
  markStep('w1', 'run');
  markStep('w1', 'import');
  markStep('w1', 'import');
  expect(readProgress('w1').done).toEqual(['import', 'run']);
  expect(readProgress('w2').done).toEqual([]);
});

test('next step follows the fixed order, null when all done', () => {
  expect(nextStep(readProgress('w1'))).toBe('import');
  markStep('w1', 'run');
  expect(nextStep(readProgress('w1'))).toBe('import');
  markStep('w1', 'import');
  expect(nextStep(readProgress('w1'))).toBe('enrich');
  markStep('w1', 'enrich');
  markStep('w1', 'export');
  expect(nextStep(readProgress('w1'))).toBeNull();
});

test('dismiss persists and bad storage reads as empty', () => {
  dismiss('w1');
  expect(readProgress('w1').dismissed).toBe(true);
  window.localStorage.setItem('texau.gs.w3', '{nope');
  expect(readProgress('w3')).toEqual({ done: [], dismissed: false });
});

test('markStep stores the href of the step', () => {
  markStep('w1', 'run', '/workbooks/a/b');
  expect(readProgress('w1').href).toBe('/workbooks/a/b');
});

test('clearHref drops the link only when it points at the missing id', () => {
  markStep('w1', 'run', '/workbooks/a/b');
  clearHref('w1', 'zzz');
  expect(readProgress('w1').href).toBe('/workbooks/a/b');
  clearHref('w1', 'b');
  expect(readProgress('w1').href).toBeUndefined();
  expect(readProgress('w1').done).toEqual(['run']);
});

test('deleting another table with a similar id or the same id in another workspace preserves the destination', () => {
  markStep('w1', 'import', '/workbooks/book-abc/table-xyz');
  clearHref('w1', 'table');
  clearHref('w2', 'table-xyz');
  expect(readProgress('w1').href).toBe('/workbooks/book-abc/table-xyz');
});

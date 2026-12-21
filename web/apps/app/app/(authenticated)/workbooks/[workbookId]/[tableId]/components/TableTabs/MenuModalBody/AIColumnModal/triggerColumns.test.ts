import type { TableColumn } from '@/services/types';
import { expect, test } from 'vitest';
import { getReferencedColumnIds } from './triggerColumns';

const A = '11111111-aaaa-4bbb-8ccc-111111111111';
const B = '22222222-aaaa-4bbb-8ccc-222222222222';
const GONE = '33333333-aaaa-4bbb-8ccc-333333333333';
const columns = [{ id: A }, { id: B }] as unknown as TableColumn[];

test('unique ids in order of first use', () => {
  expect(
    getReferencedColumnIds(`{{${B}}} x {{${A}}} y {{${B}}}`, columns)
  ).toEqual([B, A]);
});
test('drops unknown ids', () => {
  expect(getReferencedColumnIds(`{{${A}}} {{${GONE}}}`, columns)).toEqual([A]);
});
test('optional marker counts', () => {
  expect(getReferencedColumnIds(`{{${A}?}}`, columns)).toEqual([A]);
});
test('no references', () => {
  expect(getReferencedColumnIds('', columns)).toEqual([]);
  expect(getReferencedColumnIds('hello {{name}}', columns)).toEqual([]);
});
test('system prompt mapping keeps existing ids only', () => {
  expect(
    getReferencedColumnIds('', columns, { email: A, other: GONE, blank: '' })
  ).toEqual([A]);
});
test('upper-case uuid matches the column', () => {
  expect(getReferencedColumnIds(`{{${A.toUpperCase()}}}`, columns)).toEqual([A]);
});
test('returns the column id as stored when its case differs from the prompt', () => {
  const upper = [{ id: A.toUpperCase() }] as unknown as TableColumn[];
  expect(getReferencedColumnIds(`{{${A}}}`, upper)).toEqual([A.toUpperCase()]);
});

import { expect, test } from 'vitest';
import { matchColumn } from './columnMatch';

const col = (id: string, name: string) => ({ id, name, columnName: name, displayName: name });

test('exact match ignores case, spaces and underscores', () => {
  expect(matchColumn('First Name', [col('a', 'first_name')])).toEqual({ id: 'a', exact: true });
});
test('contains match is loose', () => {
  expect(matchColumn('Email', [col('a', 'Work Email')])).toEqual({ id: 'a', exact: false });
});
test('First Name against Name is a suspect match', () => {
  expect(matchColumn('First Name', [col('a', 'Name')])).toEqual({ id: 'a', exact: false });
});
test('used columns are skipped', () => {
  expect(matchColumn('Email', [col('a', 'Email')], new Set(['a']))).toBeNull();
});
test('no match returns null', () => {
  expect(matchColumn('Phone', [col('a', 'Company')])).toBeNull();
});

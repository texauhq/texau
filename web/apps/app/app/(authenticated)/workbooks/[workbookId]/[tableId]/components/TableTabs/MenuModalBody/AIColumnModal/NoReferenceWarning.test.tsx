import type { TableColumn } from '@/services/types';
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, expect, test } from 'vitest';
import { NoReferenceWarning } from './NoReferenceWarning';
import { getReferencedColumnIds } from './triggerColumns';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
afterEach(cleanup);

const A = '11111111-aaaa-4bbb-8ccc-111111111111';
const columns = [{ id: A }] as unknown as TableColumn[];
const text = /doesn't reference any other columns/;

test('empty custom prompt shows the warning', () => {
  render(<NoReferenceWarning ids={getReferencedColumnIds('', columns)} />);
  expect(screen.getByText(text)).toBeTruthy();
});
test('prompt with a real column uuid hides it', () => {
  render(
    <NoReferenceWarning ids={getReferencedColumnIds(`hi {{${A}}}`, columns)} />
  );
  expect(screen.queryByText(text)).toBeNull();
});
test('mapped system prompt hides it', () => {
  render(
    <NoReferenceWarning
      ids={getReferencedColumnIds('', columns, { email: A })}
    />
  );
  expect(screen.queryByText(text)).toBeNull();
});

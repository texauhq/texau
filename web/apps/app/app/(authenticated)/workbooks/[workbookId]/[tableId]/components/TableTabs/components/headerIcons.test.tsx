import { render } from '@testing-library/react';
import { expect, test } from 'vitest';
import type { TableColumn } from '@/services/types';
import { getIconForTextColumn } from './headerIcons';

const col = (name: string, extra: Partial<TableColumn> = {}) => ({ id: name, name, displayName: name, ...extra }) as TableColumn;
const cls = (c: TableColumn) => render(<>{getIconForTextColumn(c)}</>).container.querySelector('svg')?.getAttribute('class') ?? '';

test('static text columns pick an icon from their name', () => {
  expect(cls(col('Email'))).toContain('lucide-mail');
  expect(cls(col('LinkedIn URL'))).toContain('lucide-link');
  expect(cls(col('Notes'))).toContain('lucide-type');
  expect(cls(col('Mobile'))).toContain('lucide-phone');
});

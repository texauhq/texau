import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import type { TableColumn } from '@/services/types';
import { WorkflowMap } from './WorkflowMap';

const tableId = 'table';
const column = (id: string, name: string, extra: Partial<TableColumn> = {}): TableColumn => ({
  id, name, type: 'static', description: null, createdAt: '', updatedAt: '', ...extra,
});
const columns = [
  column('email', 'Work Email'),
  column('linkedin', 'LinkedIn Profile URL', { type: 'processor', processorConfig: { input_mapping: { email: '{{email}}' } } }),
  column('verify', 'Email Verification', { type: 'processor', processorConfig: { input_mapping: { email: '{{email}}' } } }),
  column('profile', 'Profile Enrichment', { type: 'processor', processorConfig: {
    input_mapping: { profile_linkedin_url: '{{linkedin}}', second_key: '{{linkedin}}' },
    run_settings: { run_conditions: { conditions: [{ columnId: 'linkedin' }] } },
  } }),
  column('first', 'Same name', { parentColumnId: 'profile' }),
  column('second', 'Same name', { parentColumnId: 'profile' }),
  column('independent', 'Independent input'),
];

const props = { open: true, tableId, columns, onClose: vi.fn(), onShowColumn: vi.fn(), isColumnVisible: () => true };
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

test('shows every mapping on the selected connection with its destination and reason', () => {
  render(<WorkflowMap {...props} />);
  fireEvent.click(screen.getByRole('button', { name: /LinkedIn Profile URL to Profile Enrichment/ }));
  const detail = screen.getByRole('complementary', { name: 'Workflow details' });
  expect(within(detail).getByText('profile_linkedin_url')).toBeTruthy();
  expect(within(detail).getByText('second_key')).toBeTruthy();
  expect(within(detail).getByText('Condition')).toBeTruthy();
});

test('search reveals exact same-name children and Escape restores keyboard focus', () => {
  render(<WorkflowMap {...props} />);
  const search = screen.getByRole('searchbox');
  fireEvent.change(search, { target: { value: 'Same name' } });
  const result = screen.getAllByRole('button', { name: /Same name/ })[1];
  result.focus();
  fireEvent.click(result);
  expect(props.onShowColumn).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole('button', { name: 'Show in table' }));
  expect(props.onShowColumn).toHaveBeenCalledWith('second');
  const list = screen.getByRole('list', { name: 'Workflow steps' });
  const card = within(list).getAllByRole('button', { name: 'Same name' })[1];
  fireEvent.keyDown(screen.getByRole('button', { name: 'Close details' }), { key: 'Escape' });
  expect(document.activeElement).toBe(card);
  expect(screen.queryByRole('complementary')).toBeNull();
});

test('explains hidden columns and omits settings for a viewer', () => {
  render(<WorkflowMap {...props} initialColumnId="second" isColumnVisible={() => false} onOpenSettings={vi.fn()} canOpenSettings={() => false} />);
  expect(screen.getByText((_text, element) => element?.tagName === 'P' && /hidden.*Columns/i.test(element.textContent ?? ''))).toBeTruthy();
  expect(screen.queryByRole('button', { name: 'Open settings' })).toBeNull();
  expect(screen.getByRole('button', { name: 'Show in table' }).hasAttribute('disabled')).toBe(true);
});

test('opens step details from the keyboard-accessible list', () => {
  render(<WorkflowMap {...props} />);
  const list = screen.getByRole('list', { name: 'Workflow steps' });
  const button = within(list).getByRole('button', { name: 'Work Email' });
  button.focus();
  expect(document.activeElement).toBe(button);
  fireEvent.click(button);
  expect(screen.getByRole('heading', { name: 'Used by' })).toBeTruthy();
  expect(screen.getByRole('button', { name: 'Back to table' })).toBeTruthy();
});

const groupedColumns = [
  column('source', 'Source'),
  column('waterfall', 'Waterfall result', { type: 'derived', waterfallGroupId: 'group' }),
  column('provider', 'Provider', { type: 'processor', waterfallGroupId: 'group',
    processorConfig: { input_mapping: { provider_input: '{{source}}', missing_input: '{{20000000-0000-4000-8000-000000000006}}' } } }),
  column('output', 'Output field', { type: 'out', parentColumnId: 'waterfall' }),
  column('internal', 'Internal field', { parentColumnId: 'waterfall', type: 'processor',
    processorConfig: { input_mapping: { internal_only: '{{provider}}' } } }),
  column('target', 'Destination', { type: 'processor', processorConfig: { input_mapping: { output_input: '{{output}}' } } }),
  column('sibling', 'Sibling branch', { type: 'processor', processorConfig: { input_mapping: { sibling_input: '{{source}}' } } }),
];

test('the collapsed group shows exact mappings and each hidden field diagnostic', () => {
  render(<WorkflowMap {...props} columns={groupedColumns} />);
  fireEvent.click(screen.getByRole('button', { name: 'Waterfall result' }));
  const detail = within(screen.getByRole('complementary', { name: 'Workflow details' }));
  const mappingIds = (key: string) => within(detail.getByText(key).closest('li')!)
    .getAllByRole('button').map(button => button.getAttribute('data-workflow-follow'));
  expect(mappingIds('provider_input')).toEqual(['source', 'provider']);
  expect(mappingIds('output_input')).toEqual(['output', 'target']);
  expect(detail.getAllByText('internal_only')).toHaveLength(1);
  expect(detail.getByText('missing_input')).toBeTruthy();
  const diagnostic = detail.getByText('missing_input').closest('li')!;
  const provider = within(diagnostic).getByRole('button', { name: 'Provider' });
  expect(provider.getAttribute('data-workflow-follow')).toBe('provider');
  fireEvent.click(provider);
  expect(detail.getByRole('heading', { name: 'Provider' })).toBeTruthy();
  expect(detail.getByRole('heading', { name: 'Provider for' })).toBeTruthy();
  expect(detail.getByText('Waterfall provider')).toBeTruthy();
});

test('search finds a provider by a diagnostic-only input key', () => {
  render(<WorkflowMap {...props} columns={groupedColumns} />);
  fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'MISSING_INPUT' } });
  const result = within(screen.getByRole('list', { name: 'Search results' })).getByRole('button', { name: /Provider/ });
  fireEvent.click(result);
  expect(screen.getByRole('heading', { name: 'Provider' })).toBeTruthy();
});

test('the list orders each source before its targets', () => {
  render(<WorkflowMap {...props} />);
  const ids = [...document.querySelectorAll('[data-workflow-step]')].map(element => element.getAttribute('data-workflow-step'));
  expect(ids.indexOf('email')).toBeLessThan(ids.indexOf('linkedin'));
  expect(ids.indexOf('linkedin')).toBeLessThan(ids.indexOf('profile'));
});

test('each DAG connection renders a clickable edge pill with its mapping count', () => {
  render(<WorkflowMap {...props} />);
  const edgePill = screen.getByRole('button', {
    name: 'LinkedIn Profile URL to Profile Enrichment, 3 mappings',
  });
  expect(edgePill.getAttribute('data-workflow-edge')).toBeTruthy();
  expect(edgePill.textContent).toBe('3 maps');
});

test('canvas positions downstream nodes to the right of their sources and supports zoom controls', () => {
  render(<WorkflowMap {...props} />);
  const emailItem = document.querySelector('[data-workflow-step="email"]')?.closest('li') as HTMLElement;
  const linkedinItem = document.querySelector('[data-workflow-step="linkedin"]')?.closest('li') as HTMLElement;
  const profileItem = document.querySelector('[data-workflow-step="profile"]')?.closest('li') as HTMLElement;
  expect(parseInt(emailItem.style.left, 10)).toBeLessThan(parseInt(linkedinItem.style.left, 10));
  expect(parseInt(linkedinItem.style.left, 10)).toBeLessThan(parseInt(profileItem.style.left, 10));

  const zoomReset = screen.getByRole('button', { name: 'Reset zoom' });
  expect(zoomReset.textContent).toBe('100%');
  fireEvent.click(screen.getByRole('button', { name: 'Zoom in' }));
  expect(zoomReset.textContent).toBe('115%');
  fireEvent.click(zoomReset);
  expect(zoomReset.textContent).toBe('100%');
});

test('the list orders steps by flow even when columns are listed out of order', () => {
  render(<WorkflowMap {...props} columns={[...columns].reverse()} />);
  const ids = [...document.querySelectorAll('[data-workflow-step]')].map(element => element.getAttribute('data-workflow-step'));
  expect(ids.indexOf('email')).toBeLessThan(ids.indexOf('linkedin'));
  expect(ids.indexOf('linkedin')).toBeLessThan(ids.indexOf('profile'));
});

test('focus keeps only the selected step and its connected steps in the list', () => {
  render(<WorkflowMap {...props} />);
  fireEvent.click(screen.getByRole('button', { name: 'LinkedIn Profile URL' }));
  fireEvent.click(screen.getByRole('button', { name: 'Focus' }));
  expect(document.querySelector('[data-workflow-step="independent"]')).toBeNull();
  expect(document.querySelector('[data-workflow-step="linkedin"]')).not.toBeNull();
});

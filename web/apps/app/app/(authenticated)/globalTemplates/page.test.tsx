import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import type { Template } from '@/services/types';
import GlobalTemplatesRoute from './page';

const { getTemplates, toggleFavorite } = vi.hoisted(() => ({ getTemplates: vi.fn(), toggleFavorite: vi.fn() }));
vi.mock('@/services/useTemplateApi', () => ({
  useTemplateApi: () => ({ getTemplates, toggleFavorite, isAuthReady: true }),
}));
vi.mock('@/hooks/useWorkspace', () => ({ useWorkspace: () => ({ currentWorkspace: { id: 'w1' } }) }));
vi.mock('next/dynamic', () => ({
  default: () => ({ templates, onToggleFavorite }: { templates: Template[]; onToggleFavorite: (id: string) => void }) => (
    <ul>{templates.map((template) => (
      <li key={template.id}>
        {template.templateName}
        <button onClick={() => onToggleFavorite(template.id)}>Toggle {template.templateName}</button>
      </li>
    ))}</ul>
  ),
}));

afterEach(() => {
  cleanup();
  getTemplates.mockReset();
  toggleFavorite.mockReset();
});

test('search finds a template on the next page', async () => {
  getTemplates.mockResolvedValueOnce({
    data: Array.from({ length: 100 }, (_, i) => ({ id: String(i), templateName: `Template ${i + 1}` })),
    pagination: { totalPages: 2 },
  }).mockResolvedValueOnce({
    data: [{ id: '100', templateName: 'Email validator', tags: ['Deliverability'] }],
    pagination: { totalPages: 2 },
  });
  render(<GlobalTemplatesRoute />);
  fireEvent.change(screen.getByRole('searchbox', { name: 'Search templates' }), {
    target: { value: 'Deliverability' },
  });
  expect(await screen.findByText('Email validator')).toBeTruthy();
  expect(screen.queryByText('Template 1')).toBeNull();
  expect(getTemplates).toHaveBeenLastCalledWith({ limit: 100, page: 2 });
});

test('Favourites refreshes when a delayed toggle completes after a tab switch', async () => {
  const template = { id: '1', templateName: 'Email validator' };
  const page = (data: Array<typeof template>) => ({ data, pagination: { totalPages: 1 } });
  let finishToggle!: (value: { isFavorite: boolean }) => void;
  toggleFavorite.mockReturnValue(new Promise((resolve) => { finishToggle = resolve; }));
  getTemplates.mockResolvedValueOnce(page([template]))
    .mockResolvedValueOnce(page([]))
    .mockResolvedValueOnce(page([{ ...template }]));
  render(<GlobalTemplatesRoute />);
  const toggle = await screen.findByRole('button', { name: 'Toggle Email validator' });
  fireEvent.click(toggle);
  fireEvent.click(toggle);
  expect(toggleFavorite).toHaveBeenCalledTimes(1);
  fireEvent.mouseDown(screen.getByRole('tab', { name: 'Favourites' }), { button: 0, ctrlKey: false });
  await screen.findByText('No favourite templates yet');
  await act(async () => finishToggle({ isFavorite: true }));
  await waitFor(() => expect(getTemplates).toHaveBeenCalledTimes(3));
  expect(await screen.findByText('Email validator')).toBeTruthy();
});

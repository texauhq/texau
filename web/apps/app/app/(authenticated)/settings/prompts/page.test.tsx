import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import PromptsPage from './page';

const api = vi.hoisted(() => ({
  isAuthReady: true,
  getPrompts: vi.fn(),
  getPromptById: vi.fn(),
  getAiModels: vi.fn(),
}));
const prompt = { id: 'p1', name: 'Research the company', source: 'user' };
const workspace = { id: 'workspace' };

vi.mock('@/services/workspaceTablesApi', () => ({ useWorkspaceTablesApi: () => api }));
vi.mock('@/providers/V3Provider', () => ({ useV3: () => true }));
vi.mock('@/hooks/useWorkspace', () => ({ useWorkspace: () => ({ currentWorkspace: workspace }) }));

beforeEach(() => {
  vi.stubGlobal('ResizeObserver', class {
    observe() {}
    unobserve() {}
    disconnect() {}
  });
  api.getPrompts.mockResolvedValue({ data: [prompt] });
  api.getPromptById.mockResolvedValue({ data: prompt });
  api.getAiModels.mockResolvedValue({ data: [] });
});
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
  vi.unstubAllGlobals();
});

test('Retry requests prompts again after a temporary failure', async () => {
  api.getPrompts.mockRejectedValueOnce(new Error('Offline'));
  render(<PromptsPage />);
  fireEvent.click(await screen.findByRole('button', { name: 'Retry' }));
  expect(await screen.findByText(prompt.name)).toBeTruthy();
  expect(api.getPrompts).toHaveBeenCalledTimes(2);
});

test('Escape and Close ask before discarding a changed prompt', async () => {
  render(<PromptsPage />);
  fireEvent.click(await screen.findByRole('button', { name: 'Edit prompt' }));
  const editor = await screen.findByRole('dialog', { name: 'Edit Prompt' });
  const name = await within(editor).findByRole('textbox', { name: /Display name/ }) as HTMLInputElement;
  fireEvent.change(name, { target: { value: 'Draft name' } });
  name.focus();
  fireEvent.keyDown(name, { key: 'Escape' });
  const confirmation = await screen.findByRole('alertdialog', { name: 'Discard prompt changes?' });
  fireEvent.click(within(confirmation).getByRole('button', { name: 'Keep editing' }));
  expect(name.value).toBe('Draft name');
  await waitFor(() => expect(document.activeElement).toBe(name));
  fireEvent.click(within(editor).getByRole('button', { name: 'Close' }));
  fireEvent.click(await screen.findByRole('button', { name: 'Discard changes' }));
  expect(screen.queryByRole('dialog', { name: 'Edit Prompt' })).toBeNull();
});

test('closing a loading editor prevents its response from replacing a newer draft', async () => {
  const other = { ...prompt, id: 'p2', name: 'Write an introduction' };
  let finishFirst!: (result: { data: typeof prompt }) => void;
  api.getPrompts.mockResolvedValue({ data: [prompt, other] });
  api.getPromptById.mockReturnValueOnce(new Promise((resolve) => { finishFirst = resolve; }))
    .mockResolvedValueOnce({ data: other });
  render(<PromptsPage />);
  const rows = await screen.findAllByRole('button', { name: 'Edit prompt' });
  fireEvent.click(rows[0]);
  const editor = await screen.findByRole('dialog', { name: 'Edit Prompt' });
  fireEvent.keyDown(editor, { key: 'Escape' });
  await waitFor(() => expect(screen.queryByRole('dialog', { name: 'Edit Prompt' })).toBeNull());
  fireEvent.click(rows[1]);
  const name = await screen.findByRole('textbox', { name: /Display name/ }) as HTMLInputElement;
  expect(name.value).toBe(other.name);
  await act(async () => finishFirst({ data: prompt }));
  expect(name.value).toBe(other.name);
});

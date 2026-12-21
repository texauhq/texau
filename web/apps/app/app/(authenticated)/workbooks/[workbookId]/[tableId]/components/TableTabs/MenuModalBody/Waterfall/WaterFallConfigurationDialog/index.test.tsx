import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { WaterFallConfigurationDialog } from './index';

vi.mock('next/image', () => ({ default: () => null }));
vi.mock('next/navigation', () => ({ useParams: () => ({ tableId: 'tbl_1' }) }));
vi.mock('@/hooks/useTableColumns', () => ({
  useTableColumns: () => ({ columns: [], isLoading: false }),
}));
vi.mock('./steps/WaterfallSequence', () => ({
  Sequence: ({
    onProvidersReadyChange,
  }: {
    onProvidersReadyChange: (ready: boolean) => void;
  }) => (
    <button type="button" onClick={() => onProvidersReadyChange(true)}>
      Mark Ready
    </button>
  ),
}));

afterEach(cleanup);

test('removes dead hardcoded metrics and calls onSave on completion', async () => {
  const onClose = vi.fn();
  const onSave = vi.fn().mockResolvedValue(undefined);

  render(
    <WaterFallConfigurationDialog
      isOpen
      onClose={onClose}
      onSave={onSave}
      selectedProviders={[
        {
          id: 'act_1',
          displayName: 'Provider A',
          description: 'Desc',
          actionKey: 'prov_a',
          categories: ['enrichments'],
          inputParameterSchema: [],
          outputParameterSchema: [],
        } as never,
      ]}
      estimatedCredits={10}
      setSelectedProviders={vi.fn()}
    />
  );

  // Dead knobs must not be rendered
  expect(screen.queryByText(/99% success rate/i)).toBeNull();
  expect(screen.queryByText(/2 minutes runtime/i)).toBeNull();

  // Step 1 -> mark ready -> Next
  fireEvent.click(screen.getByRole('button', { name: 'Mark Ready' }));
  fireEvent.click(screen.getByRole('button', { name: /Next/i }));
  // Step 2 -> Next
  fireEvent.click(screen.getByRole('button', { name: /Next/i }));
  // Step 3 -> Next
  fireEvent.click(screen.getByRole('button', { name: /Next/i }));
  // Step 4 -> Complete
  fireEvent.click(screen.getByRole('button', { name: /Complete/i }));

  await vi.waitFor(() => expect(onSave).toHaveBeenCalledTimes(1));
  expect(onClose).toHaveBeenCalledTimes(1);
});

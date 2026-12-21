import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { EnrichmentStrategy } from './index';

vi.mock('next/image', () => ({ default: () => null }));

afterEach(cleanup);

test('hides stop on first success and max providers controls', () => {
  const updateWaterfallConfig = vi.fn();

  render(
    <EnrichmentStrategy
      selectedProviders={[]}
      waterfallConfig={{
        waterFallActionSequences: [],
        stopOnFirstSuccess: true,
        maxProvidersToTry: 2,
        additionalSettings: { enrichmentStrategy: 'combined' },
      }}
      updateWaterfallConfig={updateWaterfallConfig}
    />,
  );

  expect(screen.queryByLabelText(/stop on first success/i)).toBeNull();
  expect(screen.queryByLabelText(/max providers/i)).toBeNull();
  expect(
    screen.queryByRole('checkbox', { name: /stop on first success|max providers/i }),
  ).toBeNull();
  expect(
    screen.queryByRole('switch', { name: /stop on first success|max providers/i }),
  ).toBeNull();
  expect(screen.queryByRole('spinbutton', { name: /max providers/i })).toBeNull();
  expect(screen.queryByRole('textbox', { name: /max providers/i })).toBeNull();

  expect(screen.getByText('Combined in one column')).toBeTruthy();
  expect(screen.getByText('Separate columns for each providers')).toBeTruthy();
});

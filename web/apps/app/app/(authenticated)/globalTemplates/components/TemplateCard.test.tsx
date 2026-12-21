// @vitest-environment jsdom
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { Template } from '@/services/types';
import { TemplateCard } from './TemplateCard';

const billing = vi.hoisted(() => ({ on: false }));

vi.mock('@/providers/CapabilitiesProvider', () => ({ useBillingEnabled: () => billing.on }));
vi.mock('next/navigation', () => ({ useRouter: () => ({ push: vi.fn() }) }));
vi.mock('next/image', () => ({ default: () => null }));
vi.mock('@/services/useTemplateApi', () => ({ useTemplateApi: () => ({ cloneTemplate: vi.fn() }) }));
vi.mock('@/utils/workspace', () => ({ getWorkspaceFromStorage: () => 'w1' }));

const template = {
  id: 't1',
  name: 'Find leads',
  description: 'Finds leads',
  usageCount: 3,
  creditCostEstimate: 12,
  metadata: { estimatedExecutionTime: '1 min' },
} as unknown as Template;

function renderCard(forceCompact: boolean) {
  render(
    <TemplateCard
      template={template}
      isFavorite={false}
      onToggleFavorite={vi.fn()}
      formatNumber={(n) => String(n)}
      forceCompact={forceCompact}
    />,
  );
}

afterEach(() => {
  cleanup();
  billing.on = false;
});

describe.each([false, true])('TemplateCard (forceCompact=%s)', (compact) => {
  it('hides the credit estimate when billing is off', () => {
    renderCard(compact);
    expect(screen.queryByText('12 credits')).toBeNull();
  });

  it('shows the credit estimate when billing is on', () => {
    billing.on = true;
    renderCard(compact);
    expect(screen.getByText('12 credits')).toBeTruthy();
  });
});

it('resolves branded and built-in actions without initials', () => {
  const integrations = ['Bing Search', { name: 'Google Docs (Composio)' }, 'TexAu Email Finder', 'Formula'];
  render(<TemplateCard template={{ ...template, isSystemTemplate: true, metadata: { ...template.metadata, integrations } } as Template}
    isFavorite={false} onToggleFavorite={vi.fn()} formatNumber={String} />);
  expect(screen.getByTitle('Bing Search').querySelector('img')?.getAttribute('src'))
    .toBe('/assets/packages/bing.svg');
  for (const name of ['Bing Search', 'Google Docs (Composio)', 'TexAu Email Finder', 'Formula']) {
    expect(screen.getByTitle(name).querySelector('img, svg')).toBeTruthy();
  }
});

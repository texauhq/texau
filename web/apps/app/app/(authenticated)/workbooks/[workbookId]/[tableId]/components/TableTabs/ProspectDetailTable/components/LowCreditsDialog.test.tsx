import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, expect, test, vi } from 'vitest';
import { LowCreditsDialog } from './LowCreditsDialog';

const state = vi.hoisted(() => ({ plan: 'trial_plan' as string | undefined, role: 'owner', loading: false }));

vi.mock('react-redux', () => ({
  useSelector: (selector: () => unknown) => selector(),
}));
vi.mock('@/billing/billingSlice', () => ({
  selectSubscription: () => (state.plan ? { plan: { key: state.plan } } : null),
  selectBillingLoading: () => ({ subscription: state.loading }),
}));
vi.mock('@/hooks/useRole', () => ({ useRole: () => ({ role: state.role }) }));
// Radix dialogs load a second React copy under vitest; a plain stub is enough here.
vi.mock('@repo/design-system/components/ui/alert-dialog', () => {
  const Pass = ({ children }: { children?: ReactNode }) => <div>{children}</div>;
  const Press = ({ children, onClick }: { children?: ReactNode; onClick?: () => void }) => (
    <button type="button" onClick={onClick}>{children}</button>
  );
  return {
    AlertDialog: ({ open, children }: { open: boolean; children?: ReactNode }) =>
      open ? <div role="alertdialog">{children}</div> : null,
    AlertDialogAction: Press,
    AlertDialogCancel: Press,
    AlertDialogContent: Pass,
    AlertDialogDescription: Pass,
    AlertDialogFooter: Pass,
    AlertDialogHeader: Pass,
    AlertDialogTitle: Pass,
  };
});

afterEach(cleanup);


test('a low balance without a loaded plan never links to billing or usage', () => {
  state.plan = undefined;
  state.loading = true;
  const run = vi.fn();
  state.role = 'owner';
  render(
    <LowCreditsDialog
      open
      onOpenChange={vi.fn()}
      lowCreditsDialogInfo={{ estimatedCost: 20, availableCredits: 5, rowCount: 20, perRowEstimate: 1 }}
      onConfirmPartialRun={run}
    />
  );
  fireEvent.click(screen.getByRole('button', { name: 'Run Anyway' }));
  expect(run).toHaveBeenCalledOnce();
  expect(screen.queryByRole('link')).toBeNull();
  expect(screen.queryByText(/Ask your workspace owner/)).toBeNull();
});

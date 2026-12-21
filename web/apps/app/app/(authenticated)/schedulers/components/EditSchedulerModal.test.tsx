import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import type { ComponentProps } from 'react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { EditSchedulerModal } from './EditSchedulerModal';

vi.mock('@/services/workspaceTablesApi', () => ({
  useWorkspaceTablesApi: () => ({ isAuthReady: false }),
}));

const workspace = vi.hoisted(() => ({ id: 'workspace-1', loadMinimum: vi.fn() }));

vi.mock('@/hooks/useActiveWorkspace', () => ({
  useActiveWorkspace: () => ({ id: workspace.id }),
}));

vi.mock('@/services/schedulersApi', () => ({
  useSchedulersApi: () => ({ getMinimumIntervalMinutes: workspace.loadMinimum, isAuthReady: true }),
}));

type Schedule = NonNullable<ComponentProps<typeof EditSchedulerModal>['scheduler']>;

const savedSchedule: Schedule = {
  id: 'schedule-1',
  name: 'Morning review',
  tableAssociated: { name: 'Invoices' },
  mode: 'interval',
  schedulingMode: 'everyDay',
  timezone: 'UTC',
  runAtHour: 9,
  runAtMinute: 30,
};

afterEach(cleanup);
beforeEach(() => {
  workspace.id = 'workspace-1';
  workspace.loadMinimum.mockReset().mockResolvedValue(30);
});

function editor(scheduler: Schedule, open = true) {
  return <EditSchedulerModal open={open} scheduler={scheduler} onSave={vi.fn()} onOpenChange={vi.fn()} />;
}

it('keeps the chooser and draft on a refresh of the same schedule', () => {
  const { rerender } = render(editor(savedSchedule));
  fireEvent.change(screen.getByLabelText('Schedule name'), { target: { value: 'Renamed draft' } });
  fireEvent.click(screen.getByRole('button', { name: 'Back to cadence options' }));

  rerender(editor({ ...savedSchedule }));
  fireEvent.click(screen.getByRole('button', { name: 'Every day' }));
  expect((screen.getByLabelText('Schedule name') as HTMLInputElement).value).toBe('Renamed draft');

  fireEvent.click(screen.getByRole('button', { name: 'Back to cadence options' }));
  const anotherSchedule = { ...savedSchedule, id: 'schedule-2', name: 'Another schedule' };
  rerender(editor(anotherSchedule));
  expect((screen.getByLabelText('Schedule name') as HTMLInputElement).value).toBe('Another schedule');

  fireEvent.click(screen.getByRole('button', { name: 'Back to cadence options' }));
  rerender(editor(anotherSchedule, false));
  rerender(editor(anotherSchedule));
  expect((screen.getByLabelText('Schedule name') as HTMLInputElement).value).toBe('Another schedule');
});

it('reports that filters are applied when the saved schedule contains only filter groups', () => {
  render(editor({
    ...savedSchedule,
    filter: {
      advancedFilter: {
        operator: 'and',
        conditions: [],
        groups: [{ operator: 'or', conditions: [{ columnId: 'status', operator: 'is', value: 'Ready' }] }],
      },
    },
  }));

  expect(screen.getByRole('button', { name: 'Row filters Filters applied' })).toBeDefined();
});

it('preserves an invalid draft interval until the user corrects its daily window', async () => {
  render(editor({
    ...savedSchedule,
    schedulingMode: 'atRegularIntervals',
    cronExpression: 'CRON_TZ=UTC 20/40 9-16 * * *',
    intervalMinutes: 40,
    startTimeEveryDay: '09:20',
    endTimeEveryDay: '17:00',
  }));

  const save = () => screen.getByRole<HTMLButtonElement>('button', { name: 'Save schedule' });
  const changeWindowStart = (value: string) =>
    fireEvent.change(screen.getByLabelText('Daily window start'), { target: { value } });
  await waitFor(() => expect(save().disabled).toBe(false));
  expect(screen.getByText('Every 40 minutes · 09:20–17:00')).toBeDefined();

  changeWindowStart('09:00');
  expect(save().disabled).toBe(true);
  fireEvent.click(screen.getByRole('button', { name: 'Back to cadence options' }));
  fireEvent.click(screen.getByRole('button', { name: 'Regular intervals' }));
  expect(save().disabled).toBe(true);
  expect(screen.getByText('Select an allowed interval')).toBeDefined();

  changeWindowStart('09:20');
  expect(save().disabled).toBe(false);
  expect(screen.getByText('Every 40 minutes · 09:20–17:00')).toBeDefined();
});

it('keeps interval selection disabled until the active workspace limit is available', async () => {
  workspace.loadMinimum.mockRejectedValueOnce(new Error('Unavailable')).mockResolvedValueOnce(15);
  const schedule = { ...savedSchedule, schedulingMode: 'atRegularIntervals', intervalMinutes: 15 } satisfies Schedule;
  const { rerender } = render(editor(schedule));
  const interval = () => screen.getByRole<HTMLButtonElement>('combobox', { name: 'Run every' });
  const save = () => screen.getByRole<HTMLButtonElement>('button', { name: 'Save schedule' });
  expect(interval().disabled).toBe(true);
  expect(save().disabled).toBe(true);

  fireEvent.click(await screen.findByRole('button', { name: 'Retry' }));
  await waitFor(() => expect(save().disabled).toBe(false));
  expect(workspace.loadMinimum).toHaveBeenLastCalledWith('workspace-1');
  expect(interval().textContent).toContain('15 minutes');

  workspace.id = 'workspace-2';
  rerender(editor(schedule));
  expect(interval().disabled).toBe(true);
  expect(save().disabled).toBe(true);
  await screen.findByText('This workspace requires at least 30 minutes between runs.');
  expect(workspace.loadMinimum).toHaveBeenLastCalledWith('workspace-2');
  expect(interval().textContent).toContain('Select an interval');
  expect(save().disabled).toBe(true);
});

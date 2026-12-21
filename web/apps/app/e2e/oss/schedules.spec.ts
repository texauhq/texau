import { expect, test, type Page } from '@playwright/test';
import {
  Bin,
  api,
  body,
  createRunnableTable,
  createWorkbook,
  openTable,
  uniqueName,
} from './helpers';

const bin = new Bin();
let workbookId = '';

test.describe.configure({ mode: 'serial' });

test.beforeAll(async ({ playwright }) => {
  const ctx = await playwright.request.newContext();
  try {
    ({ workbookId } = await createWorkbook(ctx, uniqueName('schedules')));
    bin.workbook(workbookId);
  } finally {
    await ctx.dispose();
  }
});

test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

type Job = { id: string; name: string; scheduledAt?: string; userTimezone?: string };

// A table takes one active schedule at a time (services/scheduled_job.go), and the tests below
// leave theirs in place until the end, so each one schedules a table of its own.
async function createSchedule(page: Page, name: string, userTimezone = 'UTC'): Promise<Job> {
  const http = api(page.request);
  const { tableId } = await createRunnableTable(page, workbookId, `sched-${Date.now()}`);
  const at = new Date(Date.now() + 3 * 86_400_000);
  at.setUTCHours(10, 0, 0, 0);
  const job = await body<Job>(
    await http.post(`/workspaces/${http.workspaceId}/schedules`, {
      name,
      tableInstanceId: tableId,
      mode: 'once',
      scheduledAt: at.toISOString(),
      userTimezone,
    })
  );
  bin.also((h) => h.del(`/workspaces/${h.workspaceId}/schedules/${job.id}`));
  return job;
}

async function getJob(page: Page, id: string): Promise<Job> {
  const http = api(page.request);
  return body<Job>(await http.get(`/workspaces/${http.workspaceId}/schedules/${id}`));
}

test('UI-sched-01 a schedule shows on /schedulers', async ({ page }) => {
  const name = `qa-sched-${Date.now()}`;
  await createSchedule(page, name);
  await page.goto('/schedulers');
  await expect(page.getByRole('region', { name: 'All schedules' }).getByText(name)).toBeVisible();
  await expect(page.getByRole('button', { name: `Actions for ${name}` })).toBeVisible();
});

test('UI-tbl-28 edit a schedule time', async ({ page }) => {
  const name = `qa-sched-edit-${Date.now()}`;
  const job = await createSchedule(page, name);
  await page.goto('/schedulers');
  await page.getByRole('button', { name: `Actions for ${name}` }).click();
  await page.getByRole('menuitem', { name: 'Edit' }).click();

  const time = page.getByRole('dialog').getByLabel('Run time', { exact: true });
  await expect(time).toBeVisible();
  await time.fill('15:30');
  await page.getByRole('button', { name: 'Save schedule', exact: true }).click();
  await expect(page.getByText('Schedule saved.')).toBeVisible();

  const originalDay = new Date(job.scheduledAt!).toISOString().slice(0, 10);
  await expect.poll(async () => {
    const saved = await getJob(page, job.id);
    return {
      instant: saved.scheduledAt ? new Date(saved.scheduledAt).toISOString() : null,
      timezone: saved.userTimezone,
    };
  }).toEqual({ instant: `${originalDay}T15:30:00.000Z`, timezone: 'UTC' });
});

test('[QA18] editing a one-off schedule preserves its saved timezone alias', async ({ page }) => {
  const name = uniqueName('schedule-zone');
  const job = await createSchedule(page, name, 'Asia/Calcutta');
  await page.goto('/schedulers');
  await page.getByRole('button', { name: `Actions for ${name}` }).click();
  await page.getByRole('menuitem', { name: 'Edit' }).click();
  const time = page.getByRole('dialog').getByLabel('Run time', { exact: true });
  await expect(time).toHaveValue('15:30');
  await time.fill('16:00');
  await page.getByRole('button', { name: 'Save schedule', exact: true }).click();
  await expect(page.getByText('Schedule saved.')).toBeVisible();

  const saved = await getJob(page, job.id);
  const originalDay = new Date(job.scheduledAt!).toISOString().slice(0, 10);
  expect(saved.userTimezone).toBe('Asia/Calcutta');
  expect(new Date(saved.scheduledAt!).toISOString()).toBe(`${originalDay}T10:30:00.000Z`);
});

test('UI-tbl-29 delete a schedule', async ({ page }) => {
  const name = `qa-sched-del-${Date.now()}`;
  const job = await createSchedule(page, name);
  await page.goto('/schedulers');
  await page.getByRole('button', { name: `Actions for ${name}` }).click();
  await page.getByRole('menuitem', { name: 'Delete schedule' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Delete schedule' }).click();
  await expect(page.getByText(`Deleted ${name}.`)).toBeVisible();

  const http = api(page.request);
  const gone = await http.get(`/workspaces/${http.workspaceId}/schedules/${job.id}`);
  expect(gone.status()).toBe(404);
  await expect(page.getByRole('button', { name: `Actions for ${name}` })).toHaveCount(0);
});

test('a new schedule starts with cadence and keeps the draft when going back', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const { tableId } = await createRunnableTable(page, workbookId, 'Invoices');
  await openTable(page, workbookId, tableId);
  const { workspaceId } = api(page.request);
  const subscriptionResponse = page.waitForResponse((response) =>
    response.ok() && response.url().endsWith(`/billing/subscriptions/status/${workspaceId}`));
  await page.getByRole('button', { name: 'Schedule', exact: true }).click();
  const panel = page.getByRole('region', { name: 'Schedule', exact: true });
  await expect(page.locator('[data-slot="sheet-overlay"]')).toHaveCount(0);
  const editor = panel.locator('[data-slot="schedule-editor"]');
  await expect(editor).toHaveCSS('animation-name', 'enter');
  await expect(editor).toHaveCSS('animation-duration', '0.2s');
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await expect(editor).toHaveCSS('animation-name', 'none');
  await page.emulateMedia({ reducedMotion: 'no-preference' });
  const name = panel.getByLabel('Schedule name');
  await expect(panel.getByRole('heading', { name: 'How often should this table run?' })).toBeVisible();
  await expect(name).toBeHidden();
  const { entitlements } = await (await subscriptionResponse).json();
  const minimumSeconds = entitlements.minIntervalSeconds as number;
  await panel.getByRole('button', { name: 'Regular intervals', exact: true }).click();
  const interval = panel.getByRole('combobox', { name: 'Run every' });
  await expect(interval).toBeEnabled();
  await interval.click();
  const expectedIntervals = Array.from({ length: 60 }, (_, index) => index + 1).filter((minutes) =>
    Math.min(minutes, 60 - (Math.floor(59 / minutes) * minutes)) * 60 >= minimumSeconds);
  await expect(page.getByRole('option')).toHaveText(
    expectedIntervals.map((minutes) => `${minutes} ${minutes === 1 ? 'minute' : 'minutes'}`),
  );
  await page.keyboard.press('Escape');
  await panel.getByRole('button', { name: 'Back to cadence options' }).click();
  await panel.getByRole('button', { name: 'Once', exact: true }).click();
  await expect(name).toHaveValue(/^Invoices - \d{4}-\d{2}-\d{2}$/);
  await panel.getByRole('button', { name: 'Back to cadence options' }).click();
  await panel.getByRole('button', { name: 'Every day', exact: true }).click();
  const time = panel.getByLabel('Run time');
  await time.fill('09:30');
  await expect(name).toHaveValue('Invoices - Daily at 09:30');
  await name.fill('Morning review');
  await panel.getByRole('button', { name: 'Back to cadence options' }).click();
  await expect(panel.getByRole('button', { name: 'Every day', exact: true })).toBeFocused();
  await panel.getByRole('button', { name: 'Every day', exact: true }).click();
  await expect(time).toHaveValue('09:30');
  await time.fill('10:15');
  await expect(name).toHaveValue('Morning review');
  await expect(panel.getByText('Daily at 10:15', { exact: true })).toBeVisible();

  await page.setViewportSize({ width: 390, height: 780 });
  const drawer = page.getByRole('dialog', { name: 'Schedule', exact: true });
  await expect(drawer.getByLabel('Schedule name')).toHaveValue('Morning review');
  await expect(drawer.getByLabel('Run time')).toHaveValue('10:15');
  await page.keyboard.press('Escape');
  await expect(drawer).toBeHidden();
});

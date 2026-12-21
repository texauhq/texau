import { setupClerkTestingToken } from '@clerk/testing/playwright';
import { expect, test, type Page, type Route } from '@playwright/test';

test.beforeEach(({ }, testInfo) => {
  test.skip(testInfo.project.name !== 'flag-on', 'flag-on project only');
});

function tableIdFrom(url: string): string {
  const parts = new URL(url).pathname.split('/').filter(Boolean);
  const marker = Math.max(
    parts.lastIndexOf('run'),
    parts.lastIndexOf('subscribe'),
    parts.lastIndexOf('jobs')
  );
  return marker > 0 ? parts[marker - 1] : 'e2e-table';
}

function stream(tableId: string, extra: string[]): string {
  return [
    'event: connected',
    `data: ${JSON.stringify({ clientId: 'e2e', tableId })}`,
    '',
    ...extra,
  ].join('\n');
}

function progress(finished: boolean): string {
  return JSON.stringify({
    jobId: 'e2e-run-job',
    columnId: 'col-email',
    kind: 'lookup',
    total: 10,
    done: finished ? 10 : 3,
    found: finished ? 8 : 3,
    noMatch: 0,
    failed: finished ? 1 : 0,
    notRun: finished ? 0 : 7,
    spent: 0,
    ...(finished ? { reason: 'finished' } : {}),
  });
}

const sseHeaders = {
  'Content-Type': 'text/event-stream',
  'Cache-Control': 'no-cache',
};

async function fulfillSse(route: Route, body: string): Promise<void> {
  await route.fulfill({ status: 200, headers: sseHeaders, body });
}

/**
 * Owns its own run route. The shared smoke stub finishes at once, so this spec
 * does not use it. Streams stay quiet until the run request. The next stream is
 * a live count. Every stream after that, including the reload, is finished.
 */
async function armMidRun(page: Page): Promise<void> {
  let runStarted = false;
  let liveSent = false;

  await page.route((url) => /\/tables\/[^/]+\/run-estimate\/?$/.test(url.pathname), async (route) => {
    if (route.request().method() !== 'POST') {
      await route.fallback();
      return;
    }
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ willRun: 1, skipped: 0, actions: 0, lookups: [], aiUsd: 0 }),
    });
  });

  await page.route((url) => /\/tables\/[^/]+\/run\/?$/.test(url.pathname), async (route) => {
    if (route.request().method() !== 'POST') {
      await route.fallback();
      return;
    }
    runStarted = true;
    const tableId = tableIdFrom(route.request().url());
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        message: 'stubbed',
        data: { id: 'e2e-run-job', tableInstanceId: tableId, status: 'running' },
      }),
    });
  });

  await page.route((url) => /\/tables\/[^/]+\/jobs\/active\/?$/.test(url.pathname), async (route) => {
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ columnIds: [] }),
    });
  });

  await page.route((url) => /\/tables\/[^/]+\/subscribe\/?$/.test(url.pathname), async (route) => {
    if (route.request().method() !== 'GET') {
      await route.fallback();
      return;
    }
    const tableId = tableIdFrom(route.request().url());
    if (!runStarted) {
      await fulfillSse(route, stream(tableId, []));
      return;
    }
    if (!liveSent) {
      liveSent = true;
      await fulfillSse(route, stream(tableId, ['event: job_progress', `data: ${progress(false)}`, '']));
      return;
    }
    await fulfillSse(route, stream(tableId, [
      'event: job_progress',
      `data: ${progress(true)}`,
      '',
      'event: execution_status',
      `data: ${JSON.stringify({ tableId, jobId: 'e2e-run-job', status: 'completed' })}`,
      '',
    ]));
  });
}

test('a reload during a run leaves no processing cell after the run ends', async ({ page }) => {
  test.setTimeout(150_000);
  await setupClerkTestingToken({ page });
  await armMidRun(page);
  await page.goto('/workbooks');
  await page.getByText('E2E Smoke').click();
  await expect(page.locator('.ag-root')).toBeVisible();
  await page.getByRole('button', { name: 'Run', exact: true }).click();
  await page.getByRole('button', { name: /^Run / }).click();
  await page.reload();
  await expect(page.getByRole('button', { name: 'Run', exact: true })).toBeVisible();
  await page.waitForTimeout(60_000);
  const stuck = await page.locator('.ag-cell').evaluateAll((cells) =>
    cells.filter((cell) => {
      const text = cell.textContent?.trim();
      // CellStatusBadge renders "Processing", "Queued" or "Running" (cell-status-badge.tsx).
      return text !== undefined && /^(processing|queued|running)$/i.test(text ?? '');
    }).length
  );
  expect(stuck).toBe(0);
});

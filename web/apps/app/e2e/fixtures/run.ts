import type { Page, Route } from '@playwright/test';

const RUN_PATH = /\/tables\/[^/]+\/run\/?$/;
const SSE_PATH = /\/tables\/[^/]+\/subscribe\/?$/;

function tableIdFrom(url: string): string {
  const parts = new URL(url).pathname.split('/').filter(Boolean);
  const marker = parts.lastIndexOf('run') >= 0 ? parts.lastIndexOf('run') : parts.lastIndexOf('subscribe');
  return marker > 0 ? parts[marker - 1] : 'e2e-table';
}

// Same shape as the backend run response (one entry per batch job): the app tracks the run by
// these job ids (lib/runPlan.ts runJobIds), so a missing jobId leaves the toolbar on "Running".
function runBody(tableId: string): string {
  return JSON.stringify({
    message: 'stubbed',
    data: [{ jobId: 'e2e-stub-job', tableInstanceId: tableId, status: 'completed' }],
  });
}

function sseBody(tableId: string): string {
  return [
    'event: connected',
    `data: ${JSON.stringify({ clientId: 'e2e', tableId })}`,
    '',
    'event: execution_status',
    `data: ${JSON.stringify({ tableId, jobId: 'e2e-stub-job', status: 'completed' })}`,
    '',
  ].join('\n');
}

async function fulfillRun(route: Route): Promise<void> {
  if (route.request().method() !== 'POST') {
    await route.fallback();
    return;
  }
  const tableId = tableIdFrom(route.request().url());
  await route.fulfill({
    status: 200,
    contentType: 'application/json',
    body: runBody(tableId),
  });
}

async function fulfillSse(route: Route): Promise<void> {
  if (route.request().method() !== 'GET') {
    await route.fallback();
    return;
  }
  const tableId = tableIdFrom(route.request().url());
  await route.fulfill({
    status: 200,
    headers: {
      'Content-Type': 'text/event-stream',
      'Cache-Control': 'no-cache',
    },
    body: sseBody(tableId),
  });
}

export async function stubRun(page: Page): Promise<void> {
  await page.route((url) => RUN_PATH.test(url.pathname), fulfillRun);
  await page.route((url) => SSE_PATH.test(url.pathname), fulfillSse);
}

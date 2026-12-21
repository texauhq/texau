import { expect, type Page, type Request, type Route } from '@playwright/test';

export const steps = {
  source: 'Workflow source',
  middle: 'Workflow intermediate',
  end: 'Workflow result',
  independent: 'Workflow independent source',
  independentEnd: 'Workflow independent result',
};

export function watchWorkflowScripts(page: Page) {
  let opening = false;
  const before = new WeakSet<Request>();
  const preOpenScripts: Promise<unknown>[] = [];
  const loadedBefore: string[] = [];
  const loadedAfter: string[] = [];

  page.on('request', request => {
    if (!opening && request.resourceType() === 'script') before.add(request);
  });
  page.on('response', response => {
    const request = response.request();
    if (request.resourceType() !== 'script' || !response.ok()) return;

    // Identify the workflow module by its accessible label across Next.js chunk names.
    const early = before.has(request);
    const check = response.text().catch(() => '').then(script => {
      if (script.includes('Workflow steps')) {
        (early ? loadedBefore : loadedAfter).push(response.url());
      }
    });
    if (early) preOpenScripts.push(check);
  });

  return {
    opening: () => { opening = true; },
    async verify() {
      await expect.poll(() => loadedAfter.length).toBeGreaterThan(0);
      await Promise.all(preOpenScripts);
      expect(loadedBefore).toEqual([]);
    },
  };
}

export async function checkWorkflowMap(page: Page, sourceId: string): Promise<void> {
  const grid = page.locator('.ag-root');
  const url = page.url();
  const workbookMutations: string[] = [];
  const apiPaths = ['/api/v1', process.env.NEXT_PUBLIC_API_URL, process.env.E2E_API_URL]
    .filter((base): base is string => Boolean(base))
    .map(base => new URL(base, url).pathname.replace(/\/$/, ''));
  const workbookApi = ({ pathname }: URL) => apiPaths.some(base =>
    pathname.startsWith(`${base}/`)
    && /^\/(?:workspaces\/[^/]+\/)?(?:tables|workbooks)(?:\/|$)/.test(pathname.slice(base.length)),
  );
  const guardMutations = async (route: Route) => {
    const request = route.request();
    if (!/^(POST|PUT|PATCH|DELETE)$/.test(request.method())) {
      await route.fallback();
      return;
    }
    workbookMutations.push(`${request.method()} ${new URL(request.url()).pathname}`);
    await route.abort();
  };
  await page.route(workbookApi, guardMutations);

  try {
    const views = page.getByRole('tablist', { name: 'Workbook view' });
    const opener = views.getByRole('tab', { name: 'Workflow', exact: true });
    await expect(views.getByRole('tab').first()).toHaveText('Workflow');
    await opener.click();
    await expect(opener).toHaveAttribute('aria-selected', 'true');

    const workflow = page.getByRole('region', { name: 'Workflow', exact: true });
    const list = workflow.getByRole('list', { name: 'Workflow steps' });
    const card = (name: string) => list.getByRole('button', { name, exact: true });
    const edge = (from: string, to: string) => list
      .getByRole('list', { name: `Inputs to ${to}` })
      .getByRole('button', { name: `${from} to ${to}, 1 mapping`, exact: true });
    await expect(card(steps.source)).toBeVisible();
    await expect(card(steps.independentEnd)).toBeVisible();
    await expect(grid.locator('xpath=ancestor::div[@inert]')).toHaveCount(1);

    await expect(edge(steps.source, steps.middle)).toBeVisible();
    await edge(steps.source, steps.middle).press('Enter');
    const details = workflow.getByRole('complementary', { name: 'Workflow details' });
    await expect(details.getByRole('heading', { name: `${steps.source} → ${steps.middle}` })).toBeVisible();
    await expect(details.getByRole('listitem').filter({ hasText: 'Formula' })).toBeVisible();

    await workflow.getByRole('button', { name: 'Focus', exact: true }).click();
    await expect(card(steps.end)).toBeVisible();
    await expect(card(steps.independent)).toBeHidden();
    await expect(card(steps.independentEnd)).toBeHidden();
    await workflow.getByRole('button', { name: 'Show all', exact: true }).click();
    await expect(card(steps.independentEnd)).toBeVisible();

    await page.setViewportSize({ width: 390, height: 844 });
    await expect(edge(steps.middle, steps.end)).toBeVisible();
    const search = workflow.getByRole('searchbox', { name: 'Search columns or fields' });
    await search.fill(steps.source);
    await workflow.getByRole('list', { name: 'Search results' })
      .getByRole('button', { name: steps.source, exact: true }).click();
    await expect(details.getByRole('heading', { name: steps.source, exact: true })).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await page.setViewportSize({ width: 1440, height: 900 });

    await details.getByRole('button', { name: 'Show in table' }).click();
    const sourceHeader = grid.locator(`.ag-header-cell[col-id="${sourceId}"]`);
    await expect(sourceHeader).toHaveClass(/tx-header-flash/);
    await expect(sourceHeader).toBeInViewport();
    await expect(workflow).toBeHidden();
    await expect(grid).toBeVisible();
    await expect(page).toHaveURL(url);
    expect(workbookMutations).toEqual([]);
  } finally {
    await page.unroute(workbookApi, guardMutations);
  }
}

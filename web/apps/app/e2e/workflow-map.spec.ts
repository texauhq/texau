import { setupClerkTestingToken } from '@clerk/testing/playwright';
import { expect, test } from '@playwright/test';
import type { TableColumn, WorkspaceTableResponse } from '../services/types';
import { checkWorkflowMap, steps, watchWorkflowScripts } from './fixtures/workflow-map';

test.beforeEach(({ }, testInfo) => {
  test.skip(testInfo.project.name !== 'flag-on', 'flag-on project only');
});

const sourceId = '8b742c37-46a1-4b2e-8f25-583395737910';

function fixtureColumns(tableId: string): TableColumn[] {
  const definitions = [
    { name: steps.source },
    { name: steps.middle, sourceIndex: 0 },
    { name: steps.end, sourceIndex: 1 },
    { name: steps.independent },
    { name: steps.independentEnd, sourceIndex: 3 },
  ];
  const ids = definitions.map((_, index) => `${sourceId.slice(0, -1)}${index}`);
  const timestamp = '2026-01-01T00:00:00Z';
  return definitions.map(({ name, sourceIndex }, index) => {
    const columnType = sourceIndex === undefined ? 'static' : 'derived';
    return {
      id: ids[index],
      tableInstanceId: tableId,
      type: columnType,
      name,
      displayName: name,
      columnType,
      dataType: 'text',
      columnOrder: index,
      description: null,
      isVisible: true,
      createdAt: timestamp,
      updatedAt: timestamp,
      ...(sourceIndex === undefined ? {} : {
        derivedConfig: { formula: `CONCAT("echo-", {{${ids[sourceIndex]}}})` },
      }),
    };
  });
}

test('traces a hosted workbook branch and returns to the exact grid column', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await setupClerkTestingToken({ page });
  await page.route(url => /\/tables\/[^/]+\/?$/.test(url.pathname), async route => {
    if (route.request().method() !== 'GET') {
      await route.fallback();
      return;
    }
    const response = await route.fetch();
    if (!response.ok()) {
      await route.fulfill({ response });
      return;
    }

    // Add a deterministic mapping to the real workbook without changing shared hosted data.
    const json: WorkspaceTableResponse = await response.json();
    const fixture = fixtureColumns(json.data.id);
    json.data.columns = [
      ...fixture,
      ...(json.data.columns ?? []).map((column, index) => ({
        ...column,
        columnOrder: fixture.length + (column.columnOrder ?? index),
      })),
    ];
    await route.fulfill({ response, json });
  });

  const scripts = watchWorkflowScripts(page);
  await page.goto('/workbooks');
  await page.getByText('E2E Smoke', { exact: true }).click();
  await expect(page.locator('.ag-root')).toBeVisible();
  await expect(page.locator(`.ag-header-cell[col-id="${sourceId}"]`)).toBeVisible();

  scripts.opening();
  await checkWorkflowMap(page, sourceId);
  await scripts.verify();
});

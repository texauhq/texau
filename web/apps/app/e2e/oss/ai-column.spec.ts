import { expect, test, type Page } from '@playwright/test';
import {
  Bin,
  addTextColumn,
  api,
  apiUrl,
  body,
  columnIdOf,
  createTable,
  createWorkbook,
  getColumns,
  getRows,
  openTable,
  seedColumn,
  uniqueName,
} from './helpers';

const bin = new Bin();
test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

type AiConfig = { model_id?: string; user_prompt?: string; description?: string };

async function setup(page: Page, topics: string[]) {
  const { workbookId } = await createWorkbook(page, uniqueName('ai-col'));
  bin.workbook(workbookId);
  const { tableId } = await createTable(page, workbookId, 'AI', { blank: true });
  const topic = await addTextColumn(page, tableId, 'Topic');
  const other = await addTextColumn(page, tableId, 'Other');
  await seedColumn(page, tableId, topic, topics);
  await seedColumn(page, tableId, other, topics.map((t) => `x-${t}`));
  await openTable(page, workbookId, tableId);
  return { workbookId, tableId, topic, other };
}

/** Header "Add column" -> "AI column" -> "Create new", fill the form, pick the model, save. */
async function createAiColumn(page: Page, name: string, prompt: string, ref: string, model?: RegExp) {
  await page.getByRole('button', { name: 'Add column' }).click();
  await page.getByRole('menuitem', { name: 'AI column' }).click();
  await page.getByRole('button', { name: /Create new/i }).click();
  await page.locator('#displayName').fill(name);
  await page.locator('#description').fill('Test column');
  await page.locator('#modelId').click();
  const options = page.getByRole('option');
  const option = model ? options.filter({ hasText: model }).first() : options.last();
  await expect(option).toBeVisible();
  const picked = (await option.innerText()).trim();
  await option.click();
  const editor = page.locator('[contenteditable=true]').first();
  await editor.click();
  await page.keyboard.type(`${prompt} `);
  await page.keyboard.type('/');
  await page.getByText(ref, { exact: true }).last().click();
  await page.getByRole('button', { name: 'Create Column' }).click();
  await expect(page.getByRole('columnheader', { name })).toBeVisible();
  return picked;
}

async function aiConfig(page: Page, tableId: string, name: string): Promise<AiConfig> {
  let cfg: AiConfig | undefined;
  await expect
    .poll(async () => {
      const cols = (await getColumns(page, tableId)) as any[];
      cfg = cols.find((c) => c.displayName === name)?.processorConfig?.prompt_config;
      return Boolean(cfg);
    })
    .toBe(true);
  return cfg as AiConfig;
}

test('UI-AIC-01 an AI column keeps its prompt and model after reload and points at the chosen column', async ({ page }) => {
  const { workbookId, tableId, topic, other } = await setup(page, ['cats']);
  const picked = await createAiColumn(page, 'Fact', 'One fact about', 'Other');

  const cfg = await aiConfig(page, tableId, 'Fact');
  expect(cfg.user_prompt).toContain(`{{${other}}}`);
  expect(cfg.user_prompt).not.toContain(`{{${topic}}}`);
  expect(cfg.model_id).toBeTruthy();

  await openTable(page, workbookId, tableId);
  await page.getByRole('columnheader', { name: 'Fact' }).hover();
  await page.getByRole('columnheader', { name: 'Fact' }).getByRole('button', { name: 'Column options' }).click();
  await page.getByRole('menuitem', { name: 'Edit AI column' }).click();
  await expect(page.locator('#displayName')).toHaveValue('Fact');
  await expect(page.getByText(picked.split('\n')[0], { exact: false }).first()).toBeVisible();
  await expect(page.locator('[contenteditable=true]').first()).toContainText('One fact about');
});

test('UI-AIC-02 running an AI column on one row never leaves the cell spinning or filled with a made-up answer', async ({ page }) => {
  const { workbookId, tableId } = await setup(page, ['cats', 'dogs']);
  await createAiColumn(page, 'Fact', 'One fact about', 'Topic');
  await openTable(page, workbookId, tableId);
  const columnId = await columnIdOf(page, tableId, 'Fact');
  const { rows } = await getRows(page, tableId);
  const rowId = rows[0].id;
  const row = page.locator(`.ag-center-cols-container .ag-row[row-id="${rowId}"]`);
  await row.getByRole('button', { name: 'Run Fact on this row' }).click();
  const saved = async () => (await getRows(page, tableId)).rows.find(({ id }) => id === rowId)?.[columnId];
  await expect.poll(async () => (await saved())?.status, { timeout: 60_000 }).toMatch(/^(completed|failed)$/);
  const cell = await saved();
  if (cell.status === 'completed') expect(String(cell.value ?? '').trim()).not.toBe('');
  else expect(cell.value ?? null).toBeNull();
  expect((await getRows(page, tableId)).total).toBe(2);
});

test('UI-AIC-03 an AI column fills two rows with real text', async ({ page }) => {
  test.skip(!process.env.E2E_OPENROUTER_KEY, 'needs E2E_OPENROUTER_KEY');
  const { workbookId, tableId } = await setup(page, ['cats', 'dogs']);
  await createAiColumn(page, 'Fact', 'One short fact about', 'Topic', /via OpenRouter/i);
  await openTable(page, workbookId, tableId);
  await page.getByRole('button', { name: /^Run( |$)/ }).first().click();
  await page.getByRole('dialog').getByRole('button', { name: /^Run (.+ on )?[\d,]+ rows?$/ }).click();
  const col = await columnIdOf(page, tableId, 'Fact');
  await expect
    .poll(async () => {
      const { rows } = await getRows(page, tableId);
      return rows.filter((r: any) => String(r[col]?.value ?? '').trim().length > 3).length;
    }, { timeout: 120_000 })
    .toBe(2);
});

test('[QA27] formula generation saves a result and prompt generation sends the selected model', async ({ page }) => {
  test.skip(!process.env.QA_COMPOSE_PROJECT || new URL(apiUrl).hostname !== 'localhost', 'requires the recorded local mock stack');
  const { workbookId, tableId } = await setup(page, ['example']);
  await page.getByRole('button', { name: 'Add column' }).click();
  await page.getByRole('menuitem', { name: 'Formula column', exact: true }).click();
  await page.getByPlaceholder('Enter column name').fill('Generated Sum');
  await page.locator('[contenteditable=true]').first().fill('Add two and three and return the sum as a number');
  const [formula] = await Promise.all([
    page.waitForResponse(response => response.request().method() === 'POST' && response.url().endsWith('/formulas/generate')),
    page.getByRole('button', { name: 'Generate formula', exact: true }).click(),
  ]);
  expect(formula.ok()).toBe(true);
  const [created] = await Promise.all([
    page.waitForResponse(response => response.request().method() === 'POST' && response.url().endsWith(`/tables/${tableId}/columns`)),
    page.getByRole('button', { name: 'Create Column', exact: true }).click(),
  ]);
  expect(created.ok()).toBe(true);
  const sumId = await columnIdOf(page, tableId, 'Generated Sum');
  await openTable(page, workbookId, tableId);
  await page.locator('[data-tour="run-table-btn"]').click();
  const run = page.getByRole('dialog').getByRole('button', { name: /^Run (.+ on )?1 row$/ });
  await expect(run).toBeEnabled();
  await run.click();
  await expect.poll(async () => (await getRows(page, tableId)).rows[0]?.[sumId]?.value).toBe(5);

  const models = await body<Array<{ id: string; name: string; provider: string; modelKey: string }>>(
    await api(page.request).get('/ai-models')
  );
  const model = models.find(({ provider, modelKey }) => provider === 'openrouter' && modelKey.startsWith('anthropic/'));
  expect(model).toBeTruthy();
  await page.getByRole('button', { name: 'Add column' }).click();
  await page.getByRole('menuitem', { name: 'AI column', exact: true }).click();
  await page.getByRole('button', { name: /Create new/i }).click();
  await page.locator('#description').fill('Summarize the topic in a short sentence.');
  await page.locator('#modelId').click();
  await page.getByRole('option').filter({ hasText: model!.name }).click();
  const [prompt] = await Promise.all([
    page.waitForResponse(response => response.request().method() === 'POST' && response.url().endsWith('/prompts/generate')),
    page.getByRole('button', { name: 'Generate', exact: true }).click(),
  ]);
  expect(prompt.request().postDataJSON().modelId).toBe(model!.id);
  expect(prompt.ok()).toBe(true);
  await expect(page.getByRole('button', { name: 'Regenerate', exact: true })).toBeVisible();
});

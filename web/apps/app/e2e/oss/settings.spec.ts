import { expect, test } from '@playwright/test';
import { Bin, api, apiUrl, body } from './helpers';

const bin = new Bin();

test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

test('UI-set-01 a profile name change persists after a reload', async ({ page }) => {
  await page.goto('/settings/profile');
  const lastName = page.locator('#lastName');
  await expect(lastName).toBeVisible();
  // The field fills in once the user record loads.
  await expect(lastName).not.toHaveValue('');
  const original = await lastName.inputValue();
  const changed = `${original}-${Date.now()}`;

  try {
    await lastName.fill(changed);
    await page.getByRole('button', { name: 'Save changes' }).click();
    await expect(page.getByText('Profile updated successfully!')).toBeVisible();

    await page.reload();
    await expect(page.locator('#lastName')).toHaveValue(changed);
  } finally {
    // Put the name back so later runs and the account menu keep a stable label.
    await page.goto('/settings/profile');
    const field = page.locator('#lastName');
    await expect(field).toBeVisible();
    if ((await field.inputValue()) !== original) {
      await field.fill(original);
      await page.getByRole('button', { name: 'Save changes' }).click();
      await expect(page.getByText('Profile updated successfully!')).toBeVisible();
    }
  }
});

test('UI-set-03 members: with email off, an invite shows a copyable link', async ({ page }) => {
  const config = (await (await page.request.get(`${apiUrl}/config`)).json()) as { emailEnabled?: boolean };
  test.skip(config.emailEnabled === true, 'this server sends email, so no link is shown');

  const email = `qa-invite-${Date.now()}@example.com`;
  bin.also(async (http) => {
    // Cancel the pending invite so reruns do not pile up members against the quota.
    const list = await body<Array<{ id: string; email: string }> | { invites?: Array<{ id: string; email: string }> }>(
      await http.get(`/workspaces/${http.workspaceId}/invites`)
    );
    const invites = Array.isArray(list) ? list : (list.invites ?? []);
    const mine = invites.find((invite) => invite.email === email);
    if (mine) {
      await http.post(`/workspaces/${http.workspaceId}/invites/${mine.id}/cancel`);
    }
  });

  await page.goto('/settings/members');
  await page.getByRole('button', { name: 'Invite member' }).click();
  await page.getByLabel('Email address').fill(email);
  await page.getByRole('button', { name: 'Send invite' }).click();

  // By role: the label "Invite link" also names the dialog (its title) and, as a substring,
  // the "Get invite link" button on the members list behind it.
  const link = page.getByRole('textbox', { name: 'Invite link', exact: true });
  await expect(link).toBeVisible();
  await expect(link).toHaveValue(/^https?:\/\/.+/);
  await expect(page.getByRole('button', { name: 'Copy link' })).toBeVisible();

  const invite = new URL(await link.inputValue());
  await page.goto(invite.pathname + invite.search);
  await page.getByRole('button', { name: 'Accept and open' }).click();
  await expect(page.getByText('Sign in with the account that received this invitation.')).toBeVisible();
  await expect(page.getByText(email, { exact: true })).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Switch account' })).toBeEnabled();
});

test('UI-set-08 integrations page lists providers and the key panel', async ({ page }) => {
  await page.goto('/settings/integrations');
  await expect(page.getByRole('heading', { name: 'Integrations and keys', exact: true })).toBeVisible();
  // With no keys, the header hides Add key and the empty state shows it instead, so either place counts.
  await expect(page.getByRole('button', { name: 'Add key' }).first()).toBeVisible();

  // The OAuth provider list below the key panel: a table with a status badge per provider.
  // No "setup hint" for a provider that is switched off exists in the source (the status
  // badge only says Connected or Inactive), so the spec stops at the list.
  await expect(page.getByRole('columnheader', { name: 'Integration' })).toBeVisible();
  await expect(page.getByRole('columnheader', { name: 'Status' })).toBeVisible();
});

test('Settings sections stay reachable as the layout changes width', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 812 });
  await page.goto('/settings/members');
  const nav = page.getByRole('navigation', { name: 'Settings sections' });
  await expect(nav.getByRole('button', { name: 'Settings section: Members' })).toBeVisible();

  for (const width of [320, 375, 640, 641, 768, 1280]) {
    await page.setViewportSize({ width, height: 812 });
    const trigger = nav.getByRole('button', { name: 'Settings section: Members' });
    if (width < 640) {
      await trigger.press('Enter');
      const menu = page.getByRole('menu');
      const items = menu.getByRole('menuitem');
      await expect(items.first()).toBeFocused();
      await expect(menu.getByRole('menuitem', { name: 'Members' })).toHaveAttribute('aria-current', 'page');
      for (let index = 0; index < await items.count(); index++) {
        await expect(items.nth(index)).toBeFocused();
        await expect(items.nth(index)).toBeInViewport({ ratio: 1 });
        await page.keyboard.press('ArrowDown');
      }
      await page.keyboard.press('Escape');
      await expect(trigger).toBeFocused();
    } else {
      const links = nav.getByRole('link');
      await expect(nav.getByRole('link', { name: 'Members' })).toBeInViewport({ ratio: 1 });
      await links.first().focus();
      for (let index = 0; index < await links.count(); index++) {
        await expect(links.nth(index)).toBeFocused();
        await expect(links.nth(index)).toBeInViewport({ ratio: 1 });
        await page.keyboard.press('Tab');
      }
      const noOverlap = await links.evaluateAll((elements) =>
        elements.every((element, index) => {
          if (index === 0) return true;
          const previous = document.createRange();
          previous.selectNodeContents(elements[index - 1]);
          const current = document.createRange();
          current.selectNodeContents(element);
          return previous.getBoundingClientRect().right <= current.getBoundingClientRect().left;
        })
      );
      expect(noOverlap).toBe(true);
      // Settings may keep the previous horizontal position on a resize. Refocus
      // the active page before checking the next width.
      await nav.getByRole('link', { name: 'Members' }).focus();
    }
  }
});

test('Members and provider key actions fit on phones', async ({ page }) => {
  await page.route(/\/integrations\/connections\/?(?:\?.*)?$/, (route) =>
    route.fulfill({
      json: {
        data: [{
          id: 'layout-key',
          packageId: 'layout-package',
          packageKey: 'layout-provider',
          providerName: 'VeryLongProviderNameWithoutAnySpaces',
          keyName: 'A very long name for a provider connection',
          description: '',
          authType: 'api_key',
          isActive: true,
          verificationStatus: 'verified',
          lastVerifiedAt: '2026-01-02T10:00:00Z',
          expiresAt: '',
          createdAt: '2026-01-01T10:00:00Z',
          updatedAt: '2026-01-02T10:00:00Z',
        }],
        pagination: { total: 1, page: 1, limit: 25, totalPages: 1 },
      },
    })
  );
  for (const width of [320, 375]) {
    await page.setViewportSize({ width, height: 812 });
    await page.goto('/settings/members');
    const controls = [
      page.getByRole('textbox', { name: 'Search members' }),
      page.getByRole('button', { name: 'Role', exact: true }),
      page.getByRole('button', { name: 'Status', exact: true }),
      page.getByRole('button', { name: 'Invite member', exact: true }),
    ];
    for (const control of controls) await expect(control).toBeInViewport({ ratio: 1 });
    const boxes = await Promise.all(controls.map((control) => control.boundingBox()));
    for (const [index, a] of boxes.entries()) {
      if (!a) throw new Error('Member control has no bounding box');
      for (const b of boxes.slice(index + 1)) {
        if (!b) throw new Error('Member control has no bounding box');
        expect(a.x + a.width <= b.x || b.x + b.width <= a.x ||
          a.y + a.height <= b.y || b.y + b.height <= a.y).toBe(true);
      }
    }

    await page.goto('/settings/integrations');
    const row = page.getByRole('region', { name: 'Provider keys' }).getByRole('listitem');
    await expect(row.getByRole('heading', { name: 'VeryLongProviderNameWithoutAnySpaces' })).toBeVisible();
    // This custom key has no provider row and is listed below the catalog.
    await row.scrollIntoViewIfNeeded();
    for (const name of ['Test', 'Replace', 'Remove']) {
      const action = row.getByRole('button', { name, exact: true });
      await expect(action).toBeInViewport({ ratio: 1 });
      const fits = await action.evaluate((el) => {
        const button = el.getBoundingClientRect();
        const item = el.closest('li')!.getBoundingClientRect();
        return button.left >= item.left && button.right <= item.right && button.bottom <= item.bottom;
      });
      expect(fits).toBe(true);
    }
  }
});

test('Settings sections keep the current link visible when the sidebar expands', async ({ page }) => {
  await page.setViewportSize({ width: 768, height: 812 });
  await page.goto('/settings/profile');
  await page.getByRole('button', { name: 'Collapse sidebar' }).click();
  const nav = page.getByRole('navigation', { name: 'Settings sections' });
  const setup = nav.getByRole('link', { name: 'Server setup' });
  await setup.click();
  await expect(page).toHaveURL(/\/settings\/setup$/);
  await expect(setup).toHaveAttribute('aria-current', 'page');
  await expect(setup).toBeInViewport({ ratio: 1 });
  await page.getByRole('button', { name: 'Expand sidebar' }).click();
  await expect.poll(async () => (await nav.boundingBox())?.width).toBe(480);
  await expect(setup).toBeInViewport({ ratio: 1 });
});

test('the update banner links and Dismiss fit on a narrow phone for an instance admin', async ({ page }) => {
  const user = await body<{ isPlatformAdmin?: boolean }>(await api(page.request).get('/users/me'));
  test.skip(user.isPlatformAdmin !== true, 'the update notice is only available to instance admins');
  await page.route(/\/admin\/update-status$/, (route) =>
    route.fulfill({
      json: {
        current: '0.2.0',
        latest: '0.2.3',
        updateAvailable: true,
        security: false,
        releaseUrl: 'https://github.com/example/self-host/releases/tag/v0.2.3',
        checkedAt: '2026-12-01T00:00:00Z',
        enabled: true,
      },
    })
  );
  await page.setViewportSize({ width: 320, height: 812 });
  await page.goto('/workbooks');
  const banner = page.getByRole('status').filter({ hasText: 'TexAu 0.2.3 is available.' });
  const release = banner.getByRole('link', { name: 'Release notes' });
  const upgrade = banner.getByRole('link', { name: 'How to upgrade' });
  const dismiss = banner.getByRole('button', { name: 'Dismiss' });
  for (const action of [release, upgrade, dismiss]) {
    await expect(action).toBeInViewport({ ratio: 1 });
  }
  const controlsFit = await banner.evaluate((element) => {
    const bounds = element.getBoundingClientRect();
    const boxes = Array.from(element.querySelectorAll('a, button'), (control) => control.getBoundingClientRect());
    return boxes.every((box, index) =>
      box.left >= bounds.left + 12 && box.right <= bounds.right - 12 &&
      boxes.slice(index + 1).every((next) =>
        box.right <= next.left || next.right <= box.left || box.bottom <= next.top || next.bottom <= box.top
      )
    );
  });
  expect(controlsFit).toBe(true);
  await dismiss.press('Enter');
  await expect(banner).toHaveCount(0);
});

test('UI-set-11 a workspace prompt can be deleted from the prompts page', async ({ page }) => {
  const http = api(page.request);
  const models = await body<Array<{ id: string }>>(await http.get('/ai-models'));
  test.skip(models.length === 0, 'no AI models are seeded on this server');

  // The page has no create button (it lists, edits and deletes), so the prompt is created through the API.
  const name = `qa-prompt-${Date.now()}`;
  const prompt = await body<{ id: string }>(
    await http.post(`/workspaces/${http.workspaceId}/prompts`, {
      name,
      description: 'Created by the QA suite',
      modelId: models[0].id,
      userPrompt: 'Say hello to {{name}}.',
      outputType: 'text',
      temperature: '0.5',
      maxInputCharacter: 1000,
      maxOutputTokens: 200,
    })
  );
  bin.also((h) => h.del(`/workspaces/${h.workspaceId}/prompts/${prompt.id}`));

  await page.goto('/settings/prompts');
  await page.getByRole('radio', { name: 'Workspace' }).click();
  // The list is built from TableRow cells; the row's accessible name is its cell text, which includes the prompt name.
  const row = page.getByRole('row', { name: new RegExp(name) });
  await expect(row).toBeVisible();
  await row.getByRole('button', { name: 'Delete prompt' }).click();
  await page.getByRole('alertdialog').getByRole('button', { name: 'Delete', exact: true }).click();
  await expect(page.getByRole('row', { name: new RegExp(name) })).toHaveCount(0);
});

// The API keys and Activity pages are backlog screens: they call notFound() unless the build
// sets NEXT_PUBLIC_V3_BACKLOG=1, and the settings tabs for them are hidden too. The plan
// said "redirect"; the source shows the not-found page instead.
for (const [id, route] of [
  ['UI-set-12', '/settings/api'],
  ['UI-set-13', '/settings/activities'],
] as const) {
  test(`${id} ${route} shows the not-found page in the self-host build`, async ({ page }) => {
    await page.goto(route);
    await expect(page.getByRole('heading', { name: /This page (does not exist|could not be found)/ })).toBeVisible();
  });
}

test('profile inputs and Save fit a 320 px viewport', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 640 });
  await page.goto('/settings/profile');
  for (const locator of [page.locator('#firstName'), page.locator('#lastName'), page.getByRole('button', { name: 'Save changes' })]) {
    await locator.evaluate(element => element.scrollIntoView({ block: 'center', inline: 'nearest' }));
    await expect(locator).toBeInViewport({ ratio: 1 });
  }
});

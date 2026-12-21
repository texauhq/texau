import { expect, test, vi } from 'vitest';

const grid = vi.hoisted(() => ({
  enterpriseImported: false,
  setLicenseKey: vi.fn(),
  names: [] as string[],
}));

vi.mock('ag-grid-enterprise', () => {
  grid.enterpriseImported = true;
  return {
    LicenseManager: { setLicenseKey: grid.setLicenseKey },
    CellSelectionModule: { moduleName: 'CellSelectionModule' },
    ClipboardModule: { moduleName: 'ClipboardModule' },
    ContextMenuModule: { moduleName: 'ContextMenuModule' },
    AllEnterpriseModule: { moduleName: 'AllEnterpriseModule' },
  };
});

vi.mock('ag-grid-community', () => ({
  ModuleRegistry: {
    registerModules(modules: Array<{ moduleName?: string }>) {
      grid.names = modules.map((module) => module.moduleName ?? '');
    },
  },
  AllCommunityModule: { moduleName: 'AllCommunityModule' },
}));

import { registerGridModules } from './modules';

const LicenseManager = { setLicenseKey: grid.setLicenseKey };

function registeredNames(): string[] {
  return grid.names;
}

test('a blank key stays on community and a key registers the three enterprise modules', async () => {
  expect(await registerGridModules(undefined)).toBe('community');
  expect(grid.enterpriseImported).toBe(false);
  expect(await registerGridModules('')).toBe('community');
  expect(await registerGridModules('   ')).toBe('community');
  expect(grid.enterpriseImported).toBe(false);
  expect(LicenseManager.setLicenseKey).not.toHaveBeenCalled();
  expect(await registerGridModules('key')).toBe('enterprise');
  expect(LicenseManager.setLicenseKey).toHaveBeenCalledWith('key');
  await registerGridModules(undefined);
  for (const name of ['CellSelectionModule', 'ClipboardModule', 'ContextMenuModule']) {
    expect(registeredNames()).not.toContain(name);
  }
  await registerGridModules('key');
  for (const name of ['CellSelectionModule', 'ClipboardModule', 'ContextMenuModule']) {
    expect(registeredNames()).toContain(name);
  }
});

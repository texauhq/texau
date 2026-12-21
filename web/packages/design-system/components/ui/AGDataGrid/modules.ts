import { AllCommunityModule, ModuleRegistry } from 'ag-grid-community';

export type GridEdition = 'enterprise' | 'community';

// A static import would put Enterprise in every build. Load it only for a real key.
export async function registerGridModules(
  licenseKey: string | undefined,
): Promise<GridEdition> {
  const key = licenseKey?.trim() ?? '';
  if (!key) {
    ModuleRegistry.registerModules([AllCommunityModule]);
    return 'community';
  }

  const enterprise = await import('ag-grid-enterprise');
  enterprise.LicenseManager.setLicenseKey(key);
  ModuleRegistry.registerModules([
    AllCommunityModule,
    enterprise.CellSelectionModule,
    enterprise.ClipboardModule,
    enterprise.ContextMenuModule,
  ]);
  return 'enterprise';
}

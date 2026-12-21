// Stands in for the commercial ag-grid-enterprise package in builds without
// NEXT_PUBLIC_AG_GRID_LICENSE (see apps/app/lib/gridAliases.ts), so those
// builds ship no Enterprise code. modules.ts only imports Enterprise when that
// same key is set, so nothing here runs in a correct build.

function notInThisBuild(): never {
  throw new Error(
    'AG Grid Enterprise is not in this build. Set NEXT_PUBLIC_AG_GRID_LICENSE when building to include it.'
  );
}

export const LicenseManager = { setLicenseKey: notInThisBuild };
export const CellSelectionModule = undefined;
export const ClipboardModule = undefined;
export const ContextMenuModule = undefined;

// ag-grid-enterprise is commercial. Without a licence key at build time the
// grid only ever uses Community (see AGDataGrid/modules.ts), so swap the
// package for a stub: the build then contains no Enterprise code at all, not
// even in a lazily loaded chunk. Builds with NEXT_PUBLIC_AG_GRID_LICENSE set
// (hosted) are unchanged.
const ENTERPRISE_STUB =
  './packages/design-system/components/ui/AGDataGrid/enterpriseStub.ts';

export function gridAliases(
  licenseKey: string | undefined
): Record<string, string> {
  if (licenseKey?.trim()) {
    return {};
  }
  return { 'ag-grid-enterprise': ENTERPRISE_STUB };
}

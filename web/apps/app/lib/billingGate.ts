export function billingHome(hosted: boolean): '/workbooks' | null {
  if (!hosted) {
    return '/workbooks';
  }
  return null;
}

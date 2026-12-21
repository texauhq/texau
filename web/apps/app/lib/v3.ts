import { edition } from './edition';

export const V3_COOKIE = 'tx-v3';
export const V3_FORCE_COOKIE = 'tx-v3-force';

// v3 is the default. The oss edition is always v3. Otherwise the force cookie
// wins ("1" is on, anything else off), then tx-v3 turns it off only when it is
// exactly "0". A missing cookie means on.
export function isV3(c: { flag?: string; force?: string }): boolean {
  if (edition() === 'oss') {
    return true;
  }
  if (c.force !== undefined) {
    return c.force === '1';
  }
  return c.flag !== '0';
}

import { getFlags } from '@repo/feature-flags/access';
import type { NextRequest } from 'next/server';

export const GET = async (request: NextRequest): Promise<Response> => {
  return getFlags(request);
};

'use client';

import { edition } from '@/lib/edition';
import { isV3, V3_COOKIE, V3_FORCE_COOKIE } from '@/lib/v3';
import { useFeature, useGrowthBook } from '@growthbook/growthbook-react';
import { useRouter } from 'next/navigation';
import { useEffect } from 'react';

// A year, so the next signed-out visit still has the last flag value.
const ONE_YEAR_SECONDS = 60 * 60 * 24 * 365;

function readCookie(name: string): string | undefined {
  const prefix = `${name}=`;
  for (const part of document.cookie.split(';')) {
    const trimmed = part.trim();
    if (trimmed.startsWith(prefix)) {
      return trimmed.slice(prefix.length);
    }
  }
  return undefined;
}

export function V3FlagSync() {
  // Only an explicit false turns v3 off. A missing feature (value null) keeps it on.
  const { value } = useFeature('v3-design');
  const growthbook = useGrowthBook();
  const router = useRouter();
  const ready = growthbook.ready;

  useEffect(() => {
    // oss is always v3. Write no cookie.
    if (edition() === 'oss') {
      return;
    }
    const configured = Boolean(
      process.env.NEXT_PUBLIC_GROWTHBOOK_API_HOST &&
        process.env.NEXT_PUBLIC_GROWTHBOOK_CLIENT_KEY
    );
    // useFeature is off until features load. Writing then would clobber tx-v3.
    if (configured && !ready) {
      return;
    }

    const next = value === false ? '0' : '1';
    const flag = readCookie(V3_COOKIE);
    const force = readCookie(V3_FORCE_COOKIE);
    if (flag === next) {
      return;
    }

    const before = isV3({ flag, force });
    // Flag cookie only. Playwright and staff own the force cookie.
    document.cookie = `${V3_COOKIE}=${next}; Path=/; Max-Age=${ONE_YEAR_SECONDS}; SameSite=Lax`;
    if (before !== isV3({ flag: next, force })) {
      router.refresh();
    }
  }, [value, ready, router]);

  return null;
}

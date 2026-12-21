'use client';

import posthog, { type PostHog } from 'posthog-js';
import { PostHogProvider as PostHogProviderRaw } from 'posthog-js/react';
import type { ReactNode } from 'react';
import { useEffect } from 'react';
import { keys } from '../keys';

type PostHogProviderProps = {
  readonly children: ReactNode;
};

export const PostHogProvider = (
  properties: Omit<PostHogProviderProps, 'client'>
) => {
  useEffect(() => {
    const posthogKey = keys().NEXT_PUBLIC_POSTHOG_KEY;
    if (!posthogKey) return;

    posthog.init(posthogKey, {
      api_host: '/ingest',
      ui_host: keys().NEXT_PUBLIC_POSTHOG_HOST,
      person_profiles: 'identified_only',
      capture_pageview: false,
      capture_pageleave: true,

      // Session Replay config
      disable_session_recording: false,          // explicitly ensure it's on
      session_recording: {
        maskAllInputs: true,                     // mask ALL <input> fields (recommended)
        maskInputOptions: {
          password: true,                        // always mask passwords
          email: true,                           // mask emails in inputs
          text: false,                           // allow regular text inputs to be visible
        },
        maskTextSelector: '[data-ph-mask]',      // add data-ph-mask to any sensitive DOM element
        recordCrossOriginIframes: false,
        // Network request capture (captures XHR/fetch — very useful for debugging)
        recordHeaders: false,                    // don't capture request headers (security)
        recordBody: false,                       // don't capture request/response bodies
      },
    }) as PostHog;
  }, []);

  return <PostHogProviderRaw client={posthog} {...properties} />;
};

export { usePostHog as useAnalytics } from 'posthog-js/react';

import type { CurrentCreditsResponse } from '@/billing/billingTypes';
import { baseApi } from './baseApi';

export const creditsApi = baseApi.injectEndpoints({
  endpoints: (build) => ({
    getCredits: build.query<CurrentCreditsResponse, string>({
      query: (workspaceId) => ({
        url: `/billing/credits/current/${workspaceId}`,
        service: 'billing' as const,
      }),
      providesTags: ['Credits'],
    }),
  }),
});

export const { useGetCreditsQuery } = creditsApi;

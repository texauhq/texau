import type { Pricing } from '@/lib/money';
import { baseApi } from './baseApi';

export const pricingApi = baseApi.injectEndpoints({
  endpoints: (build) => ({
    getPricing: build.query<Pricing, string>({
      query: (workspaceId) => ({
        url: `/workspaces/${workspaceId}/pricing`,
        service: 'core' as const,
      }),
      providesTags: ['Pricing'],
    }),
  }),
});

export const { useGetPricingQuery } = pricingApi;

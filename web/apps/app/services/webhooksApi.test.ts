import { renderHook } from '@testing-library/react';
import { expect, test, vi } from 'vitest';
import { useWebhooksApi } from './webhooksApi';

const apiClient = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  put: vi.fn(),
  delete: vi.fn(),
}));

vi.mock('@/hooks/useApiClient', () => ({
  useApiClient: () => ({ apiClient, isAuthReady: true }),
}));
vi.mock('@/utils/workspace', () => ({ getWorkspaceFromStorage: () => 'ws-1' }));

test('getWebhookPresets fetches GET /webhooks/presets and maps snake_case wire fields', async () => {
  apiClient.get.mockResolvedValue({
    data: {
      data: [
        {
          key: 'typeform',
          name: 'Typeform',
          description: 'Ingest Typeform form submissions.',
          auth_type: 'hmac_sha256_base64',
          signature_header: 'Typeform-Signature',
          default_columns: [
            { name: 'Event ID', type: 'text', payload_path: 'event_id' },
            { name: 'Email', type: 'email', payload_path: 'form_response.answers[0].email' },
          ],
          sample_payload: {
            event_id: '01J1TYPEFORMEVENT00001',
            event_type: 'form_response',
          },
          setup_instructions: [
            'Copy your TexAu incoming webhook URL.',
            'Paste it in Typeform Connect -> Webhooks.',
          ],
        },
      ],
    },
  });

  const { result } = renderHook(() => useWebhooksApi());
  const res = await result.current.getWebhookPresets();

  expect(apiClient.get).toHaveBeenCalledWith('/webhooks/presets');
  expect(res.data).toHaveLength(1);
  expect(res.data[0]).toEqual({
    id: 'typeform',
    name: 'Typeform',
    description: 'Ingest Typeform form submissions.',
    authType: 'hmac_sha256_base64',
    signatureHeader: 'Typeform-Signature',
    instructions: 'Copy your TexAu incoming webhook URL.\nPaste it in Typeform Connect -> Webhooks.',
    docsUrl: undefined,
    examplePayload: {
      event_id: '01J1TYPEFORMEVENT00001',
      event_type: 'form_response',
    },
    defaultColumns: [
      { name: 'Event ID', type: 'text', payloadPath: 'event_id' },
      { name: 'Email', type: 'email', payloadPath: 'form_response.answers[0].email' },
    ],
  });
});

test('getWebhookPresets safely tolerates already-camelCase preset payloads', async () => {
  apiClient.get.mockResolvedValue({
    data: {
      data: [
        {
          id: 'calendly',
          name: 'Calendly',
          authType: 'hmac_calendly',
          signatureHeader: 'Calendly-Webhook-Signature',
          instructions: 'Use signing_key.',
        },
      ],
    },
  });

  const { result } = renderHook(() => useWebhooksApi());
  const res = await result.current.getWebhookPresets();

  expect(res.data).toHaveLength(1);
  expect(res.data[0]).toMatchObject({
    id: 'calendly',
    name: 'Calendly',
    authType: 'hmac_calendly',
    signatureHeader: 'Calendly-Webhook-Signature',
    instructions: 'Use signing_key.',
  });
});

test('replayWebhookEvent posts to /workspaces/:workspaceId/webhooks/:webhookId/events/:eventId/replay', async () => {
  apiClient.post.mockResolvedValue({ data: { message: 'Event replayed' } });

  const { result } = renderHook(() => useWebhooksApi());
  const res = await result.current.replayWebhookEvent('ws-1', 'wh-9', 'evt-42');

  expect(apiClient.post).toHaveBeenCalledWith(
    '/workspaces/ws-1/webhooks/wh-9/events/evt-42/replay',
    {}
  );
  expect(res.message).toBe('Event replayed');
});

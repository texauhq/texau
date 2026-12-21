// @vitest-environment node
import { createHmac } from 'node:crypto';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { GET as chatwootHash } from './chatwoot/hash/route';
import { POST as leadPost } from './lead/route';

const { user, secret, webhookUrl } = vi.hoisted(() => ({
  user: { id: 'user_1' },
  secret: 'chatwoot-secret',
  webhookUrl: 'https://sheets.example/webhook',
}));

vi.mock('@repo/auth/server', () => ({
  currentUser: async () => user,
}));

vi.mock('@/env', () => ({
  env: {
    CHATWOOT_HMAC_SECRET: secret,
    GOOGLE_SHEETS_WEBHOOK_URL: webhookUrl,
  },
}));

const savedEdition = process.env.NEXT_PUBLIC_TEXAU_EDITION;
const fetchMock = vi.fn();

const leadBody = {
  firstName: 'Ada',
  lastName: 'Lovelace',
  email: 'ada@example.com',
  intent: 'gtm',
};

function leadRequest(): Request {
  return new Request('http://localhost/api/lead', {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify(leadBody),
  });
}

beforeEach(() => {
  delete process.env.NEXT_PUBLIC_TEXAU_EDITION;
  fetchMock.mockReset();
  fetchMock.mockResolvedValue(new Response(null, { status: 200 }));
  vi.stubGlobal('fetch', fetchMock);
});

afterEach(() => {
  if (savedEdition === undefined) {
    delete process.env.NEXT_PUBLIC_TEXAU_EDITION;
  } else {
    process.env.NEXT_PUBLIC_TEXAU_EDITION = savedEdition;
  }
  vi.unstubAllGlobals();
});

test('oss chatwoot and lead routes return 404', async () => {
  process.env.NEXT_PUBLIC_TEXAU_EDITION = 'oss';

  const chatwoot = await chatwootHash();
  expect(chatwoot.status).toBe(404);
  expect(await chatwoot.text()).toBe('Not found');

  const lead = await leadPost(leadRequest());
  expect(lead.status).toBe(404);
  expect(await lead.text()).toBe('Not found');
  expect(fetchMock).not.toHaveBeenCalled();
});

test('hosted chatwoot returns a hash and lead reaches the webhook', async () => {
  const chatwoot = await chatwootHash();
  expect(chatwoot.status).toBe(200);
  expect(await chatwoot.json()).toEqual({
    hash: createHmac('sha256', secret).update(user.id).digest('hex'),
  });

  const lead = await leadPost(leadRequest());
  expect(lead.status).toBe(200);
  expect(await lead.json()).toEqual({ ok: true });
  expect(fetchMock).toHaveBeenCalledWith(
    webhookUrl,
    expect.objectContaining({ method: 'POST' })
  );
});

// @vitest-environment node
import { afterEach, expect, test, vi } from 'vitest';

const arcjet = vi.hoisted(() => vi.fn());

vi.mock('@arcjet/next', () => ({
  default: arcjet,
  detectBot: vi.fn(),
  request: vi.fn(),
  shield: vi.fn(),
}));

afterEach(() => {
  vi.unstubAllEnvs();
  arcjet.mockClear();
});

test('secure is a no-op without ARCJET_KEY', async () => {
  delete process.env.ARCJET_KEY;
  vi.resetModules();
  const { secure } = await import('./index');
  await expect(
    secure(['CATEGORY:PREVIEW'], new Request('http://x'))
  ).resolves.toBeUndefined();
  expect(arcjet).not.toHaveBeenCalled();
});
